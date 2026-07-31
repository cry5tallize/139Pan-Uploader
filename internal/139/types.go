package yun139

import (
	"io"
	"time"
)

type Space string

const (
	PersonalNew Space = "personal_new"
	Personal    Space = "personal"
	Family      Space = "family"
	Group       Space = "group"
	Share       Space = "share"
)

type Credentials struct {
	Authorization string
	Account       string
	Username      string
	Password      string
	MailCookies   string
	UserDomainID  string
}

type Hosts struct {
	Personal string
	Family   string
	Group    string
}

type Endpoints struct {
	Legacy  string
	User    string
	Adapter string
	Share   string
}

type Item struct {
	ID           string
	Name         string
	Size         int64
	IsDir        bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Path         string
	ThumbnailURL string
	Digest       string
}

type ListRequest struct {
	Space        Space
	CloudID      string
	ParentID     string
	ParentPath   string
	ProviderRoot string
	LargeThumb   bool
	PageSize     int
	PageCursor   string
	PageNumber   int
	StartNumber  int
}

type ListResult struct {
	Items          []Item
	Path           string
	NextPageCursor string
	NextPageNumber int
	NextStart      int
	Complete       bool
}

type ObjectRef struct {
	ID    string
	Path  string
	IsDir bool
}

type MutationRequest struct {
	Space   Space
	CloudID string
	Source  ObjectRef
	Target  ObjectRef
	Name    string
}

type LinkRequest struct {
	Space    Space
	CloudID  string
	Object   ObjectRef
	LinkID   string
	Password string
	Preview  bool
}

type ShareRef struct {
	LinkID   string
	Password string
	NodeID   string
}

type ShareItem struct {
	Item
	Ref ShareRef
}

type MergedShareItem struct {
	Item
	Refs []ShareRef
}

type Quota struct {
	TotalBytes int64
	UsedBytes  int64
}

type UploadSource interface {
	io.ReaderAt
	Size() int64
}

type UploadRequest struct {
	Space        Space
	CloudID      string
	RootID       string
	Parent       ObjectRef
	Name         string
	SHA256       string
	PartSize     int64
	URLBatchSize int
	UseOldStream bool
	ReportSize   bool
	Source       UploadSource
	Progress     func(completed, total int64)
	Sending      func(completed, total int64)
	Transferred  func(bytes int64)
}

type UploadResult struct {
	FileID       string
	UploadID     string
	FileName     string
	Exist        bool
	RapidUpload  bool
	BytesWritten int64
}
