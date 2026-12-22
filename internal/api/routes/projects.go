package routes

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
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

// GET /api/project/<id>/info/<type>
// fetches the requested info of the project
func (h *ProjectHandler) GetProjectInfo(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	projectId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid project id format")
		return
	}
	typeParam := r.PathValue("type")
	var p = model.Project{
		ID: projectId,
	}
	var getProjectInfoQuery string

	switch typeParam {
	case "name":
		{
			getProjectInfoQuery = `
				SELECT name
				FROM Projects
				WHERE prjID = $1;
			`
			err = h.db.QueryRow(r.Context(), getProjectInfoQuery, p.ID).Scan(
				&p.Name,
			)
			break
		}
	case "desc":
		{
			getProjectInfoQuery = `
				SELECT description
				FROM Projects
				WHERE prjID = $1;
			`

			err = h.db.QueryRow(r.Context(), getProjectInfoQuery, p.ID).Scan(
				&p.Description,
			)
			break
		}
	case "more":
		{
			getProjectInfoQuery = `
				SELECT name, usrID, description, created_at
				FROM Projects
				WHERE prjID = $1;
			`
			err = h.db.QueryRow(r.Context(), getProjectInfoQuery, p.ID).Scan(
				&p.Name, &p.OwnerUserID, &p.Description, &p.CreatedAt,
			)
			break
		}
	default:
		{
			api.Error(w, http.StatusBadRequest, "wrong project info type request")
			return
		}
	}

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			api.Error(w, http.StatusNotFound, "a project with this id does not exist")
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
		"project": p,
	})

	return
}

// PATCH /api/project/<id>/edit
// updates the data of a project
func (h *ProjectHandler) EditProject(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	projectId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid project id format")
		return
	}
	if err != nil {
		api.Error(w, http.StatusBadRequest, "invalid project id format")
		return
	}

	var p = model.Project{
		ID: projectId,
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		api.Error(w, http.StatusBadRequest, "wrong JSON format")
		return
	}

	if p.Name == "" || p.ID == 0 {
		api.Error(w, http.StatusBadRequest, "missing fields")
		return
	}

	editProjectQuery := `
		UPDATE Projects SET
			name = $1,
			description = $2
		WHERE prjID = $3
		RETURNING prjID;
	`

	err = h.db.QueryRow(r.Context(), editProjectQuery, p.Name, p.Description, p.ID).Scan(&p.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			api.Error(w, http.StatusNotFound, "a project with this id doesn't exist")
			return
		}

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			log.Printf("DB PG Error: code %s, message %s", pgErr.Code, pgErr.Message)
		}

		log.Printf("UPDATE DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	api.JSON(w, http.StatusOK, map[string]interface{}{
		"message": "project edited",
	})
}
