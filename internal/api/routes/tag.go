package routes

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"lory/internal/api"
	"lory/internal/config"
	"lory/internal/model"
)

type TagsHandler struct {
	db  *pgxpool.Pool
	cfg *config.Config
}

func NewTagsHandler(db *pgxpool.Pool, cfg *config.Config) *TagsHandler {
	return &TagsHandler{db: db, cfg: cfg}
}

// POST /api/tag/create
// creates a tag
func (h *TagsHandler) Create(w http.ResponseWriter, r *http.Request) {
	var tag model.Tag

	if err := json.NewDecoder(r.Body).Decode(&tag); err != nil {
		api.Error(w, http.StatusBadRequest, "wront JSON format")
		return
	}

	if tag.Name == "" {
		api.Error(w, http.StatusBadRequest, "missing fields")
		return
	}
	if tag.Color == "" {
		tag.Color = "#000000"
	}

	createTagQuery := `
		INSERT INTO Tag(prjID, name, description, color)
		VALUES($1, $2, $3, $4)
		RETURNING tgID, created_at;
	`
	err := h.db.QueryRow(r.Context(), createTagQuery, tag.ProjectID, tag.Name, tag.Description, tag.Color).Scan(
		&tag.ID, &tag.CreatedAt)

	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == " tags_name_lower_uniq" {
				api.Error(w, http.StatusBadRequest, "a tag with this slug already exists")
			} else {
				api.Error(w, http.StatusBadRequest, "duplicate key value violation")
			}
			return
		}

		log.Printf("INSERT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	api.JSON(w, http.StatusCreated, map[string]interface{}{
		"message": "tag created",
		"tag":     tag,
	})

	return
}

// POST /api/tag/add/to/article
func (h *TagsHandler) AddTagToArticle(w http.ResponseWriter, r *http.Request) {
	var tta model.TagToArticle
	if err := json.NewDecoder(r.Body).Decode(&tta); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong JSON format")
		return
	}

	if tta.TagID == 0 || tta.ArticleID == 0 {
		api.Error(w, http.StatusBadRequest, "missing fields")
		return
	}

	addTagToArticleQuery := `
		INSERT INTO Article_Tags(artID, tgID)
		VALUES($1, $2);
	`

	err := h.db.QueryRow(r.Context(), addTagToArticleQuery, tta.ArticleID, tta.TagID).Scan()
	if err != nil {
		var pgErr *pgconn.PgError
		
		if errors.As(err, &pgErr) {
            switch pgErr.Code {
            case "23503":
                api.Error(w, http.StatusBadRequest, "referenced article or tag does not exist")
                return
            case "23505":
                api.Error(w, http.StatusConflict, "tag is already added to this article")
                return
            }
		}

		log.Printf("INSERT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	api.JSON(w, http.StatusCreated, map[string]interface{}{
		"message": "tag added to article",
	})

	return
}
// GET /api/tag/get/all
func (h *TagsHandler) GetArticlesByTags(w http.ResponseWriter, r *http.Request) {
	var tag model.Tag
	if err := json.NewDecoder(r.Body).Decode(&tag); err != nil {
		api.Error(w, http.StatusBadRequest, "wron JSON format")
		return
	}
	var arts []model.Article
	
	getArticlesByTagsQuery := `
		SELECT artID, Title 
		FROM Article_Tags
		WHERE tgID = $1;
	`

	rows, err := h.db.Query(r.Context(), getArticlesByTagsQuery, tag.ID)
	if err != nil {
		log.Printf("SELECT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	for rows.Next() {
		var a model.Article
		err := rows.Scan(
			&a.ID,
			&a.Title,
		)
		if err != nil {
			log.Printf("SCAN ERROR: %v", err)
			api.Error(w, http.StatusInternalServerError, "scanning error")
			return
		}
		arts = append(arts, a)
	}

	if err := rows.Err(); err != nil {
		log.Printf("ROWS ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "rows error")
		return
	}

	if arts == nil {
		arts = []model.Article{}
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"articles": arts,
	})
}

