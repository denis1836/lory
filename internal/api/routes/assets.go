package routes

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"lory/internal/api"
	"lory/internal/config"
	"lory/internal/middleware"
	"lory/internal/model"
)

const (
	maxUploadSize int64  = 25 << 20 // 25 MB
	uploadBaseDir string = "web-ui/media/uploads/assets"
)

type StoredAssetFile struct {
	Hash     string
	FileName string
	Subdir   string
	URL      string
	FullPath string
}

var allowedAssetExtensions = map[string]map[string]struct{}{
	"photo": {
		".jpg":  {},
		".jpeg": {},
		".png":  {},
		".webp": {},
		".gif":  {},
		".svg":  {},
	},
	"video": {
		".mp4":  {},
		".webm": {},
		".mov":  {},
	},
	"sketch": {
		".png":  {},
		".jpg":  {},
		".jpeg": {},
		".svg":  {},
		".webp": {},
	},
}

type AssetsHandler struct {
	db  *pgxpool.Pool
	cfg *config.Config
}

func NewAssetHandler(db *pgxpool.Pool, cfg *config.Config) *AssetsHandler {
	return &AssetsHandler{db: db, cfg: cfg}
}

var allowedAssetSubdirs = map[string]string{
	"photo":  "photo",
	"video":  "video",
	"sketch": "sketch",
}

// POST /api/assets/new
func (h *AssetsHandler) NewAsset(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.GetUser(r.Context())
	if !ok {
		api.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		api.Error(w, http.StatusBadRequest, "file too large or invalid multipart form")
		return
	}

	input, err := parseAssetUploadInput(r)
	if err != nil {
		api.Error(w, http.StatusBadRequest, "wrong asset input: "+err.Error())
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		api.Error(w, http.StatusBadRequest, "missing file")
		return
	}
	defer file.Close()

	stored, err := storeAssetFile(uploadBaseDir, input.AssetType, file, header)
	if err != nil {
		log.Printf("STORE ASSET ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "storage error")
		return
	}

	asset := model.Asset{
		ProjectID:     input.ProjectID,
		CreatorUserID: user.ID,
		Hash:          stored.Hash,
		AssetType:     input.AssetType,
		Comment:       input.Comment,
	}

	query := `
		INSERT INTO Assets (prjID, usrID, hash, asset_type, comment)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING astID, created_at;
	`
	err = h.db.QueryRow(
		r.Context(),
		query,
		asset.ProjectID,
		asset.CreatorUserID,
		asset.Hash,
		asset.AssetType,
		asset.Comment,
	).Scan(&asset.ID, &asset.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			api.Error(w, http.StatusConflict, "asset with this hash already exists")
			return
		}
		log.Printf("INSERT DB ERROR: %v", err)
		api.Error(w, http.StatusInternalServerError, "database error")
		return
	}

	api.JSON(w, http.StatusCreated, map[string]any{
		"message": "asset added",
		"asset":   asset,
		"url":     stored.URL,
	})
}

func parseAssetUploadInput(r *http.Request) (model.AssetUploadInput, error) {
	projectID, err := strconv.ParseUint(r.FormValue("project_id"), 10, 64)
	if err != nil || projectID == 0 {
		return model.AssetUploadInput{}, errors.New("invalid project_id")
	}

	assetType := strings.TrimSpace(r.FormValue("asset_type"))
	if _, ok := allowedAssetSubdirs[assetType]; !ok {
		return model.AssetUploadInput{}, errors.New("wrong asset type")
	}

	return model.AssetUploadInput{
		ProjectID: projectID,
		AssetType: assetType,
		Comment:   r.FormValue("comment"),
	}, nil
}

func storeAssetFile(
	baseDir string,
	assetType string,
	file multipart.File,
	header *multipart.FileHeader,
) (StoredAssetFile, error) {
	subdir, ok := allowedAssetSubdirs[assetType]
	if !ok {
		return StoredAssetFile{}, fmt.Errorf("unsupported asset type: %s", assetType)
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedExts, hasExtRules := allowedAssetExtensions[assetType]
	if hasExtRules {
		if _, allowed := allowedExts[ext]; !allowed {
			return StoredAssetFile{}, fmt.Errorf("unsupported extension %q for %s", ext, assetType)
		}
	}

	targetDir := filepath.Join(baseDir, subdir)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return StoredAssetFile{}, fmt.Errorf("mkdir %s: %w", targetDir, err)
	}

	tmpFile, err := os.CreateTemp(targetDir, "upload-*.tmp")
	if err != nil {
		return StoredAssetFile{}, fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}

	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmpFile, hasher), file); err != nil {
		cleanupTmp()
		return StoredAssetFile{}, fmt.Errorf("copy upload: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return StoredAssetFile{}, fmt.Errorf("close temp file: %w", err)
	}

	hashHex := hex.EncodeToString(hasher.Sum(nil))
	fileName := hashHex + ext
	finalPath := filepath.Join(targetDir, fileName)

	if _, err := os.Stat(finalPath); err == nil {
		_ = os.Remove(tmpPath)
	} else if os.IsNotExist(err) {
		if err := os.Rename(tmpPath, finalPath); err != nil {
			_ = os.Remove(tmpPath)
			return StoredAssetFile{}, fmt.Errorf("rename upload: %w", err)
		}
	} else {
		_ = os.Remove(tmpPath)
		return StoredAssetFile{}, fmt.Errorf("stat target: %w", err)
	}

	return StoredAssetFile{
		Hash:     hashHex,
		FileName: fileName,
		Subdir:   subdir,
		URL:      fmt.Sprintf("/media/uploads/assets/%s/%s", subdir, fileName),
		FullPath: finalPath,
	}, nil
}
