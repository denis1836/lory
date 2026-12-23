package model

import (
	"time"
)

type Asset struct {
	ID            uint64    `json:"ast_id"`
	ProjectID     uint64    `json:"project_id"`
	ArticleID     uint64    `json:"art_id,omitempty"`
	CreatorUserID uint64    `json:"user_id"`
	Hash          string    `json:"hash"`
	AssetType     string    `json:"asset_type"`
	Comment       string    `json:"comment"`
	CreatedAt     time.Time `json:"created_at"`
}

type AssetUploadInput struct {
	ProjectID uint64 `json:"project_id"`
	AssetType string `json:"asset_type"`
	Comment   string `json:"comment"`
}

type StoredAssetFile struct {
	Hash     string
	FileName string
	Subdir   string
	URL      string
}
