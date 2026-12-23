package routes

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"lory/internal/api"
	"lory/internal/config"
	"lory/internal/middleware"
	"lory/internal/model"
	"lory/internal/utils"
)

type UserHandler struct {
	db  *pgxpool.Pool
	cfg *config.Config
}

func NewUserHandler(db *pgxpool.Pool, cfg *config.Config) *UserHandler {
	return &UserHandler{db: db, cfg: cfg}
}

// POST /api/user/register
func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req model.RegisterReq

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong JSON format")
		return
	}

	if req.Name == "" || req.Email == "" || req.Password == "" {
		api.Error(w, http.StatusBadRequest, "fill all missing fields")
		return
	}

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		api.Error(w, http.StatusInternalServerError, "server hashing error")
		return
	}

	var user model.User
	//TODO: email verification (smtp)
	createUserQuery := `
		INSERT INTO Users(name, email, password_hash, created_at, last_online, is_verified)
		VALUES ($1, $2, $3, NOW(), NOW(), $4)
		RETURNING usrID, name, email, created_at;
	`
	err = h.db.QueryRow(r.Context(), createUserQuery, req.Name, req.Email, string(hashedBytes), true).Scan( // NOT safe
		&user.ID, &user.Name, &user.Email, &user.CreatedAt,
	)

	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			api.Error(w, http.StatusBadRequest, "this email is already used")
			return
		}

		log.Printf("REGISTER DB ERROR: %v", err)

		api.Error(w, http.StatusInternalServerError, "database registration error")
		return
	}

	api.JSON(w, http.StatusCreated, map[string]interface{}{
		"message": "User registered!",
		"user":    user,
	})
}

// POST /api/user/login
func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req model.LoginReq

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong JSON format")
		return
	}

	if req.Email == "" || req.Password == "" {
		api.Error(w, http.StatusBadRequest, "fill all missing fields")
		return
	}

	checkUserPasswordQuery := `
		SELECT usrID, password_hash 
		FROM Users 
		WHERE email = $1;
	`
	var lp model.LoginPasswordCheck
	err := h.db.QueryRow(r.Context(), checkUserPasswordQuery, req.Email).Scan(
		&lp.UserID, &lp.PasswordHash,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			api.Error(w, http.StatusBadRequest, "user with this email does not exist")
			return
		}

		log.Printf("LOGIN DB ERROR: %v", err)

		api.Error(w, http.StatusInternalServerError, "database login error")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(lp.PasswordHash), []byte(req.Password)); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong password")
		return
	}

	sessionToken, err := utils.GenerateSessionToken()
	if err != nil {
		api.Error(w, http.StatusInternalServerError, "failed to generate session token")
		return
	}
	expiresAt := time.Now().Add(16 * 24 * time.Hour)

	var sessionID int
	loginUserQuery := `
		INSERT INTO User_Sessions (usrID, session_token, expires_at)
		VALUES ($1, $2, $3)
		RETURNING usr_sesSID; 
	`
	err = h.db.QueryRow(r.Context(), loginUserQuery, lp.UserID, sessionToken, expiresAt).Scan(&sessionID)
	if err != nil {
		api.Error(w, http.StatusInternalServerError, "failed to store session")
		return
	}

	claims := jwt.MapClaims{
		"sessionToken": sessionToken,
		"exp":          expiresAt.Unix(),
	}
	tokenObj := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := tokenObj.SignedString([]byte(h.cfg.JWTSecret))
	if err != nil {
		api.Error(w, http.StatusInternalServerError, "failed to generate JWT")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_payload",
		Value:    tokenString,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	api.JSON(w, http.StatusAccepted, map[string]interface{}{
		"message": "logged in",
	})
}

// GET /api/user/<id>/info/<type>
func (h *UserHandler) GetUserInfo(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	userId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid user id format")
		return
	}
	typeParam := r.PathValue("type")

	var u = model.User{
		ID: userId,
	}
	var getUserInfoQuery string
	var lArtRev model.ArticleRevision
	switch typeParam {
	case "name":
		{
			getUserInfoQuery = `
				SELECT name
				FROM Users
				WHERE usrID=$1;
			`
			err = h.db.QueryRow(r.Context(), getUserInfoQuery, u.ID).Scan(
				&u.Name,
			)
			break
		}
	case "desc":
		{
			getUserInfoQuery = `
				SELECT description
				FROM Users
				WHERE usrID = $1;
			`
			err = h.db.QueryRow(r.Context(), getUserInfoQuery, u.ID).Scan(
				&u.Description,
			)
			break
		}
	case "more":
		{
			getUserInfoQuery = `
				SELECT name, email, description, created_at, last_online
				FROM Users
				WHERE usrID = $1;
			`
			err = h.db.QueryRow(r.Context(), getUserInfoQuery, u.ID).Scan(
				&u.Name, &u.Email, &u.Description, &u.CreatedAt, &u.LastOnline,
			)
			break
		}
	case "last-article-contribution":
		{
			var contentHashBytes []byte
			getUsersLastArticleContributionQuery := `
				SELECT artRID, artID, usrID, content_hash, created_at
				FROM Article_Revisions
				WHERE usrID = $1
				ORDER BY created_at DESC
				LIMIT 1;
			`
			err = h.db.QueryRow(r.Context(), getUsersLastArticleContributionQuery, u.ID).Scan(
				&lArtRev.ID, &lArtRev.ArticleID, &lArtRev.UserID, &contentHashBytes, &lArtRev.CreatedAt,
			)
			lArtRev.ContentHash = hex.EncodeToString(contentHashBytes)

			api.JSON(w, http.StatusOK, map[string]interface{}{
				"art_rev": lArtRev,
			})

			return
		}
	default:
		{
			api.Error(w, http.StatusBadRequest, "wrong user info type request")
			return
		}
	}

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			api.Error(w, http.StatusNotFound, "a user with this id does not exist")
			return
		}

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			log.Printf("DB PG Error: code %s, message %s", pgErr.Code, pgErr.Message)
		}

		log.Printf("SELECT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"user": u,
	})

	return
}

// GET /logout
// logs out user
func (h *UserHandler) Logout(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.GetUser(r.Context())
	if !ok || user.SessionToken == "" {
		api.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	logoutUserQuery := `
		DELETE FROM User_Sessions
		WHERE usrID = $1 AND session_token = $2;
	`

	tag, err := h.db.Exec(r.Context(), logoutUserQuery, user.ID, user.SessionToken)
	if err != nil {
		log.Printf("LOGOUT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "logout error")
		return
	}

	if tag.RowsAffected() == 0 {
		api.Error(w, http.StatusBadRequest, "user with this id or session does not exist")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_payload",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	api.JSON(w, http.StatusAccepted, map[string]interface{}{
		"message": "logged out",
	})
}
