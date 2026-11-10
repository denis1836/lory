package model

import "time"

type Tag struct {
	ID          uint64    `json:"id"`
	ProjectID   uint64    `json:"project_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Color       string    `json:"color"`
	IsGlobal    bool      `json:"global"`
	CreatedAt   time.Time `json:"created_at"`
}

type TagToArticle struct {
	TagID     uint64 `json:"tag_id"`
	ArticleID uint64 `json:"article_id"`
}
