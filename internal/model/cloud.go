package model

import "time"

type CloudRef struct {
	ID    string `json:"id" binding:"required"`
	IsDir bool   `json:"isDir"`
}

type CloudEntry struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Size         int64     `json:"size"`
	IsDir        bool      `json:"isDir"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	ThumbnailURL string    `json:"thumbnailUrl,omitempty"`
}

type CloudList struct {
	Items      []CloudEntry `json:"items"`
	NextCursor string       `json:"nextCursor,omitempty"`
	Complete   bool         `json:"complete"`
}

type CloudCreateFolderRequest struct {
	Parent CloudRef `json:"parent" binding:"required"`
	Name   string   `json:"name" binding:"required"`
}

type CloudRenameRequest struct {
	Source CloudRef `json:"source" binding:"required"`
	Name   string   `json:"name" binding:"required"`
}

type CloudTransferRequest struct {
	Source CloudRef `json:"source" binding:"required"`
	Target CloudRef `json:"target" binding:"required"`
}

type CloudDeleteRequest struct {
	Items []CloudRef `json:"items" binding:"required,min=1"`
}

type Quota struct {
	TotalBytes int64 `json:"totalBytes"`
	UsedBytes  int64 `json:"usedBytes"`
}
