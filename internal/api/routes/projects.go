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
	"lory/internal/middleware"
	"lory/internal/model"
)

type ProjectHandler struct {
	db  *pgxpool.Pool
	cfg *config.Config
}

func NewProjectHandler(db *pgxpool.Pool, cfg *config.Config) *ProjectHandler {
	return &ProjectHandler{db: db, cfg: cfg}
}

// POST /api/project/create
// creates a new project
func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	var prj model.Project
	var user, ok = middleware.GetUser(r.Context())
	if !ok {
		api.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&prj); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong JSON format")
		return
	}

	if prj.Name == "" {
		api.Error(w, http.StatusBadRequest, "missing fields")
		return
	}

	createProjectQuery := `
		INSERT INTO Projects(usrID, name, description)
		VALUES($1, $2, $3)
		RETURNING prjID, created_at;
	`
	err := h.db.QueryRow(r.Context(), createProjectQuery, user.ID, prj.Name, prj.Description).Scan(
		&prj.ID, &prj.CreatedAt,
	)

	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			api.Error(w, http.StatusBadRequest, "a project with name already exists")
		}

		log.Printf("INSERT DB ERROR: %v", err)

		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	api.JSON(w, http.StatusCreated, map[string]interface{}{
		"message": "project created",
		"project": prj,
	})

	return
}

// GET /api/projects/all
// lists all projects
func (h *ProjectHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	var prjs []model.Project

	getAllProjectsListQuery := `
		SELECT prjID, usrId, name, description, created_at
		FROM Projects;
	`

	rows, err := h.db.Query(r.Context(), getAllProjectsListQuery)
	if err != nil {
		log.Printf("DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	for rows.Next() {
		var p model.Project
		err := rows.Scan(
			&p.ID, &p.OwnerUserID, &p.Name, &p.Description, &p.CreatedAt,
		)
		if err != nil {
			log.Printf("SCAN ERROR: %v", err)
			api.Error(w, http.StatusInternalServerError, "scanning error")
			return
		}
		prjs = append(prjs, p)
	}

	if err := rows.Err(); err != nil {
		log.Printf("ROWS ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "rows error")
		return
	}

	if prjs == nil {
		prjs = []model.Project{}
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"projects": prjs,
	})

	return
}
