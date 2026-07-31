package model

import "time"

type LocalRef struct {
	RootID string `json:"rootId" binding:"required"`
	Path   string `json:"path"`
}

type LocalEntry struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	IsDir      bool      `json:"isDir"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
	Writable   bool      `json:"writable"`
}

type LocalList struct {
	Items      []LocalEntry `json:"items"`
	Total      int          `json:"total"`
	NextOffset int          `json:"nextOffset,omitempty"`
}

type DirectoryEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Readable bool   `json:"readable"`
	Writable bool   `json:"writable"`
}

type LocalCreateFolderRequest struct {
	Parent LocalRef `json:"parent" binding:"required"`
	Name   string   `json:"name" binding:"required"`
}

type LocalRenameRequest struct {
	Source LocalRef `json:"source" binding:"required"`
	Name   string   `json:"name" binding:"required"`
}

type LocalTransferRequest struct {
	Source LocalRef `json:"source" binding:"required"`
	Target LocalRef `json:"target" binding:"required"`
}

type LocalDeleteRequest struct {
	Items []LocalRef `json:"items" binding:"required,min=1"`
}
