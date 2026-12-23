package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lory/internal/api"
	"lory/internal/config"
)

type contextKey string

const userContextKey contextKey = "user_context_key"

type UserContext struct {
	ID           uint64
	SessionToken string
}

func Authenticate(db *pgxpool.Pool, cfg *config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			cookie, err := r.Cookie("session_payload")
			if err != nil {
				if errors.Is(err, http.ErrNoCookie) {
					api.Error(w, http.StatusUnauthorized, "No session. Log in.")
					return
				}
				api.Error(w, http.StatusBadRequest, "Error reading cookie")
				return
			}

			tokenString := cookie.Value

			secret := cfg.JWTSecret

			token, err := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
				return []byte(secret), nil
			})

			if err != nil || !token.Valid {
				if errors.Is(err, jwt.ErrTokenExpired) {
					api.Error(w, http.StatusUnauthorized, "Session expired.")
					return
				}
				api.Error(w, http.StatusUnauthorized, "Invalid token.")
				return
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				api.Error(w, http.StatusUnauthorized, "Invalid token structure")
				return
			}

			sessionToken, ok := claims["sessionToken"].(string)
			if !ok {
				api.Error(w, http.StatusUnauthorized, "Missing sessionToken")
				return
			}

			var user UserContext
			query := `
				SELECT us.usrID
				FROM User_Sessions us
				JOIN Users u ON us.usrID = u.usrID
				WHERE us.session_token = $1 AND us.expires_at > NOW();
			`
			err = db.QueryRow(r.Context(), query, sessionToken).Scan(
				&user.ID,
			)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					api.Error(w, http.StatusUnauthorized, "Session expired or invalid.")
					return
				}
				log.Printf("Auth DB error: %v", err)
				api.Error(w, http.StatusInternalServerError, "Server error")
				return
			}

			user.SessionToken = sessionToken

			ctx := context.WithValue(r.Context(), userContextKey, &user)
			r = r.WithContext(ctx)

			next.ServeHTTP(w, r)
		})
	}
}

func RequireAuth(mw func(http.Handler) http.Handler, next func(http.ResponseWriter, *http.Request)) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		mw(http.HandlerFunc(next)).ServeHTTP(w, r)
	}
}

func WithUser(ctx context.Context, u UserContext) context.Context {
	return context.WithValue(ctx, userContextKey, &u)
}

func GetUser(ctx context.Context) (UserContext, bool) {
	u, ok := ctx.Value(userContextKey).(*UserContext)
	if !ok || u == nil {
		return UserContext{}, false
	}
	return *u, true
}
