package model

import "time"

type Share struct {
	ID           string        `json:"id"`
	URL          string        `json:"url,omitempty"`
	Token        string        `json:"-"`
	Password     string        `json:"password,omitempty"`
	Title        string        `json:"title"`
	ObjectName   string        `json:"objectName"`
	ObjectID     string        `json:"-"`
	ObjectIsDir  bool          `json:"isDir"`
	ObjectSize   int64         `json:"size"`
	HasPassword  bool          `json:"hasPassword"`
	ExpiresAt    *time.Time    `json:"expiresAt,omitempty"`
	Enabled      bool          `json:"enabled"`
	AccessCount  int64         `json:"accessCount"`
	LastAccessAt *time.Time    `json:"lastAccessAt,omitempty"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
	Objects      []ShareObject `json:"objects,omitempty"`
}

type ShareObject struct {
	ID    string `json:"-"`
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

type CreateShareObject struct {
	Object     CloudRef `json:"object" binding:"required"`
	ObjectName string   `json:"objectName"`
	ObjectSize int64    `json:"objectSize"`
}

type CreateShareRequest struct {
	Title      string              `json:"title" binding:"required"`
	Object     *CloudRef           `json:"object"`
	ObjectName string              `json:"objectName"`
	ObjectSize int64               `json:"objectSize"`
	Objects    []CreateShareObject `json:"objects" binding:"omitempty,dive"`
	Password   string              `json:"password"`
	ExpiresAt  *string             `json:"expiresAt"`
}

type UpdateShareRequest struct {
	Title     string  `json:"title" binding:"required"`
	Password  *string `json:"password"`
	ExpiresAt *string `json:"expiresAt"`
	Enabled   *bool   `json:"enabled"`
}

type ShareView struct {
	Share Share  `json:"share"`
	URL   string `json:"url,omitempty"`
}

type PublicShare struct {
	Title        string     `json:"title"`
	ObjectName   string     `json:"objectName"`
	IsDir        bool       `json:"isDir"`
	Size         int64      `json:"size"`
	HasPassword  bool       `json:"hasPassword"`
	ExpiresAt    *time.Time `json:"expiresAt,omitempty"`
	IsCollection bool       `json:"isCollection"`
	ObjectCount  int        `json:"objectCount"`
}

type PublicShareEntry struct {
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	ID        string    `json:"id"`
	Size      int64     `json:"size"`
	IsDir     bool      `json:"isDir"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
}

type PublicShareList struct {
	Share PublicShare        `json:"share"`
	Path  string             `json:"path"`
	Items []PublicShareEntry `json:"items"`
}

type ShareUnlockRequest struct {
	Password string `json:"password" binding:"required"`
}

type ShareUnlockResponse struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expiresAt"`
}
