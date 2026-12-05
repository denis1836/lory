package routes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"lory/internal/api"
	"lory/internal/config"
	"lory/internal/middleware"
	"lory/internal/model"
)

type ArticleHandler struct {
	db  *pgxpool.Pool
	cfg *config.Config
}

func NewArticleHandler(db *pgxpool.Pool, cfg *config.Config) *ArticleHandler {
	return &ArticleHandler{db: db, cfg: cfg}
}

// POST /api/article/create
func (h *ArticleHandler) Create(w http.ResponseWriter, r *http.Request) {
	var art model.Article
	var user, ok = middleware.GetUser(r.Context())
	if !ok {
		api.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&art); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong JSON format")
		return
	}

	if art.Title == "" || art.ProjectID == 0 {
		api.Error(w, http.StatusBadRequest, "missing fields")
		return
	}

	if art.Content == "" {
		art.Content = "Article content"
	}
	if art.Slug == "" {
		art.Slug = strings.ToLower(art.Title)
	}

	createArticleQuery := `
		INSERT INTO Articles(prjID, slug, title, content, created_by)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING artID, created_at, updated_at;
	`
	err := h.db.QueryRow(r.Context(), createArticleQuery, art.ProjectID, art.Slug, art.Title, art.Content, user.ID).Scan(
		&art.ID, &art.CreatedAt, &art.UpdatedAt,
	)

	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "articles_project_slug_uniq" {
				api.Error(w, http.StatusBadRequest, "an article with this slug already exists")
			} else if pgErr.ConstraintName == "articles_project_title_uniq" {
				api.Error(w, http.StatusBadRequest, "an article with this title already exists")
			} else {
				api.Error(w, http.StatusBadRequest, "duplicate key value violation")
			}
			return
		}

		log.Printf("INSERT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	hashBytes := sha256.Sum256([]byte(art.Title + art.Content))

	var artRev model.ArticleRevision
	insertFirstRevisionQuery := `
		INSERT INTO Article_Revisions(artID, usrID, rev_num, title, content, content_hash, message)
		VALUES($1, $2, $3, $4, $5, $6, $7)
		RETURNING artRID, created_at;
	`
	defMsg := "Create \"" + art.Title + "\""
	err = h.db.QueryRow(r.Context(), insertFirstRevisionQuery, art.ID, user.ID, 1, art.Title, art.Content, hashBytes[:], defMsg).Scan(
		&artRev.ID, &artRev.CreatedAt,
	)
	if err != nil {
		log.Printf("INSERT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	artRev.ArticleID = art.ID
	artRev.UserID = uint64(user.ID)
	artRev.RevisionNumber = 1
	artRev.Title = art.Title
	artRev.Content = art.Content
	artRev.ContentHash = hex.EncodeToString(hashBytes[:])
	artRev.Message = defMsg

	api.JSON(w, http.StatusCreated, map[string]interface{}{
		"message": "article created",
		"article": art,
		"art_rev": artRev,
	})

	return
}

// GET /api/article/<id>
// shows the current state of the article (latest rev)
func (h *ArticleHandler) GetArticleById(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	articleID, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid article id format")
		return
	}

	var art model.Article
	art.ID = uint64(articleID)

	getArticleQuery := `
		SELECT slug, title, content, created_by, created_at, updated_at
		FROM Articles
		WHERE artID = $1 AND deleted_at IS NULL;
	`

	err = h.db.QueryRow(r.Context(), getArticleQuery, art.ID).Scan(
		&art.Slug, &art.Title, &art.Content, &art.CreatedBy, &art.CreatedAt, &art.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			api.Error(w, http.StatusNotFound, "article not found")
			return
		}

		log.Printf("SELECT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"article": art,
	})
}

// GET /api/article/<id>/history
// gets a list off revs based on the given arguments
func (h *ArticleHandler) GetArticleRevisionsHistory(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	articleID, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid article id format")
		return
	}

	var artRevs []model.ArticleRevision

	getArticleRevisionsHistoryQuery := `
		SELECT artRID, usrID, rev_num, title, content, content_hash, message, created_at
		FROM Article_Revisions
		WHERE artID = $1
		ORDER BY created_at DESC;
	`

	rows, err := h.db.Query(r.Context(), getArticleRevisionsHistoryQuery, articleID)
	if err != nil {
		log.Printf("DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	for rows.Next() {
		var ar model.ArticleRevision
		var contentHashBytes []byte
		err := rows.Scan(
			&ar.ID, &ar.UserID, &ar.RevisionNumber, &ar.Title, &ar.Content, &contentHashBytes, &ar.Message, &ar.CreatedAt,
		)
		ar.ContentHash = hex.EncodeToString(contentHashBytes)

		if err != nil {
			log.Printf("SCAN ERROR: %v", err)
			api.Error(w, http.StatusInternalServerError, "scanning error")
			return
		}
		artRevs = append(artRevs, ar)
	}

	if err := rows.Err(); err != nil {
		log.Printf("ROWS ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "rows error")
		return
	}

	if artRevs == nil {
		artRevs = []model.ArticleRevision{}
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"article_revisions": artRevs,
	})

	return

}

// GET /api/article/<id>/<hash>
// get article by specific rev
func (h *ArticleHandler) GetArticleByIdAndHash(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	articleID, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid article id format")
		return
	}

	hashParam := r.PathValue("hash")
	if utf8.RuneCountInString(hashParam) != 64 {
		api.Error(w, http.StatusBadRequest, "wrong hash length (expected 64 chars)")
		return
	}

	hashBytes, err := hex.DecodeString(hashParam)
	if err != nil || len(hashBytes) != 32 {
		api.Error(w, http.StatusBadRequest, "invalid hash format")
		return
	}

	var artRev model.ArticleRevision
	var contentHashBytes []byte

	getArticleRevByHash := `
        SELECT artID, usrID, rev_num, title, content, content_hash, message, created_at
        FROM Article_Revisions ar
        WHERE ar.artID = $1 AND ar.content_hash = $2;
    `
	err = h.db.QueryRow(r.Context(), getArticleRevByHash, articleID, hashBytes).Scan(
		&artRev.ArticleID,
		&artRev.UserID,
		&artRev.RevisionNumber,
		&artRev.Title,
		&artRev.Content,
		&contentHashBytes,
		&artRev.Message,
		&artRev.CreatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			api.Error(w, http.StatusNotFound, "an article revision with this hash doesn't exist")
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

	artRev.ContentHash = hex.EncodeToString(contentHashBytes)

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"art_rev": artRev,
	})
}

// POST /api/article/edit/<id>
// edit article based on the latest rev
func (h *ArticleHandler) EditArticleById(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	articleID, err := strconv.ParseUint(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid article id format")
		return
	}

	var inArtR model.ArticleRevision
	var user, ok = middleware.GetUser(r.Context())
	if !ok {
		api.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&inArtR); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong JSON format")
		return
	}

	if inArtR.Title == "" || inArtR.ArticleID == 0 {
		api.Error(w, http.StatusBadRequest, "missing fields")
		return
	}

	lar := model.ArticleRevision{ID: articleID}
	getLatestArticleRevisionQuery := `
		SELECT artRID, artID, usrID, rev_num, title, content, content_hash, message, created_at
		FROM Article_Revisions
		WHERE artID = $1
		ORDER BY created_at DESC
		LIMIT 1;
	`
	var contentHashBytes []byte
	err = h.db.QueryRow(r.Context(), getLatestArticleRevisionQuery, articleID).Scan(
		&lar.ID,
		&lar.ArticleID,
		&lar.UserID,
		&lar.RevisionNumber,
		&lar.Title,
		&lar.Content,
		&contentHashBytes,
		&lar.Message,
		&lar.CreatedAt,
	)
	lar.ContentHash = hex.EncodeToString(contentHashBytes)
	if err != nil {
		log.Printf("SCAN ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "scanning error")
		return
	}

	nArtHash := sha256.Sum256([]byte(inArtR.Title + inArtR.Content + strconv.FormatUint(user.ID, 10) + time.Now().String()))

	nArtRev := model.ArticleRevision{
		ArticleID:      lar.ArticleID,
		UserID:         user.ID,
		RevisionNumber: lar.RevisionNumber + 1,
		Title:          inArtR.Title,
		Content:        inArtR.Content,
		Message:        inArtR.Message,
	}
	insertNewArticleRevisionQuery := `
		INSERT INTO Article_Revisions(artID, usrID, rev_num, title, content, content_hash, message)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING artRID, created_at;
	`
	err = h.db.QueryRow(r.Context(), insertNewArticleRevisionQuery,
		nArtRev.ArticleID,
		nArtRev.UserID,
		nArtRev.RevisionNumber,
		nArtRev.Title,
		nArtRev.Content,
		nArtHash[:],
		nArtRev.Message,
	).Scan(
		&nArtRev.ID,
		&nArtRev.CreatedAt,
	)

	if err != nil {
		log.Printf("INSERT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	var art model.Article
	updateArticleQuery := `
		UPDATE Articles
		SET title = $1, content = $2, updated_at = NOW()
		WHERE artID = $3
		RETURNING artID, created_at, updated_at;
	`
	err = h.db.QueryRow(r.Context(), updateArticleQuery,
		nArtRev.Title,
		nArtRev.Content,
		nArtRev.ArticleID,
	).Scan(
		&art.ID, &art.CreatedAt, &art.UpdatedAt,
	)

	if err != nil {
		log.Printf("UPDATE DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}


	api.JSON(w, http.StatusCreated, map[string]interface{}{
		"message": "article edited",
		"article": art,
		"art_rev": nArtRev,
	})

	return
}

// POST /api/article/edit/<id>/info
// info to display in ui while editing
// do we even need this???
func (h *ArticleHandler) GetArticleEditInfo(w http.ResponseWriter, r *http.Request) {
	return
}

// GET /api/article/<id>/contributors
// users who contributed to the article and their stats
func (h *ArticleHandler) GetArticleContributors(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	articleID, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid article id format")
		return
	}

	var contributors []model.ArticleContributor

	getArticleContributorsInfoQuery := `
        SELECT 
            u.usrID, 
            u.name, 
            COUNT(ar.artRID) AS contributions
        FROM Users u
        JOIN Article_Revisions ar ON u.usrID = ar.usrID
        WHERE ar.artID = $1
        GROUP BY u.usrID, u.name;
    `
	rows, err := h.db.Query(r.Context(), getArticleContributorsInfoQuery, articleID)
	if err != nil {
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	for rows.Next() {
		var c model.ArticleContributor
		err := rows.Scan(
			&c.ID, &c.Name, &c.Contributions,
		)
		if err != nil {
			log.Printf("SCAN ERROR: %v", err)
			api.Error(w, http.StatusInternalServerError, "scanning error")
			return
		}
		contributors = append(contributors, c)
	}

	if err := rows.Err(); err != nil {
		log.Printf("ROWS ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "rows error")
		return
	}

	if contributors == nil {
		contributors = []model.ArticleContributor{}
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"contributors": contributors,
	})
}

// GET /api/article/<id>/<hash>/diff
// shows the diff with the previous rev
func (h *ArticleHandler) GetArticleRevDiff(w http.ResponseWriter, r *http.Request) {
	return
}

// GET /api/articles/list/all
// lists all articles

// TODO: more filtering options, filtering by project etc.
func (h *ArticleHandler) GetAllArticlesList(w http.ResponseWriter, r *http.Request) {
	var articles []model.Article

	getArticlesListQuery := `
		SELECT prjID, artID, title, LEFT(content, 200) AS content, created_by, created_at, updated_at
		FROM Articles
		WHERE deleted_at IS NULL;
	`

	rows, err := h.db.Query(r.Context(), getArticlesListQuery)
	if err != nil {
		log.Printf("DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	for rows.Next() {
		var a model.Article
		err := rows.Scan(
			&a.ProjectID, &a.ID, &a.Title, &a.Content, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt,
		)
		if err != nil {
			log.Printf("SCAN ERROR: %v", err)
			api.Error(w, http.StatusInternalServerError, "scanning error")
			return
		}
		articles = append(articles, a)
	}

	if err := rows.Err(); err != nil {
		log.Printf("ROWS ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "rows error")
		return
	}

	if articles == nil {
		articles = []model.Article{}
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"articles": articles,
	})

	return
}
