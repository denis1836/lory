package routes

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"lory/internal/api"
	"lory/internal/config"
	"lory/internal/middleware"
)

func InitRoutes(db *pgxpool.Pool, cfg *config.Config) *api.Router {
	r := api.NewRouter()

	//MIDDLEWARE
	authMiddleware := middleware.Authenticate(db, cfg)

	//HANDLERS
	userHandler := NewUserHandler(db, cfg)
	projectHandler := NewProjectHandler(db, cfg)
	articleHandler := NewArticleHandler(db, cfg)
	tagHandler := NewTagsHandler(db, cfg)
	assetHandler := NewAssetHandler(db, cfg)

	//HTML
	r.Static("web-ui")

	//GET
	r.Get("/api/health", HealthHandler(db))

	r.Get("/logout", userHandler.Logout, authMiddleware)

	r.Get("/api/user/{id}/info/{type}", userHandler.GetUserInfo)

	r.Get("/api/projects/all", projectHandler.GetAll, authMiddleware)
	r.Get("/api/project/{id}/info/{type}", projectHandler.GetProjectInfo, authMiddleware)

	r.Get("/api/article/{id}", articleHandler.GetArticleById, authMiddleware)
	r.Get("/api/article/{id}/{hash}", articleHandler.GetArticleByIdAndHash, authMiddleware)
	r.Get("/api/article/{id}/history", articleHandler.GetArticleRevisionsHistory, authMiddleware)
	r.Get("/api/article/{id}/contributors", articleHandler.GetArticleContributors, authMiddleware)

	r.Get("/api/articles/list/all", articleHandler.GetAllArticlesList, authMiddleware)

	//POST
	r.Post("/api/user/register", userHandler.Register)
	r.Post("/api/user/login", userHandler.Login)

	r.Post("/api/project/create", projectHandler.Create, authMiddleware)

	r.Post("/api/tag/create", tagHandler.Create, authMiddleware)

	r.Post("/api/article/create", articleHandler.Create, authMiddleware)
	r.Post("/api/article/edit/{id}", articleHandler.EditArticleById, authMiddleware)

	r.Post("/api/assets/new", assetHandler.NewAsset, authMiddleware)

	//PATCH
	r.Patch("/api/project/edit/{id}", projectHandler.EditProject, authMiddleware)

	//QUERY
	r.Query("/api/assets/list", assetHandler.GetAssetList, authMiddleware)

	return r
}
