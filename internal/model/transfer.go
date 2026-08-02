package model

import "time"

const (
	TransferQueued          = "queued"
	TransferScanning        = "scanning"
	TransferHashing         = "hashing"
	TransferUploading       = "uploading"
	TransferPausing         = "pausing"
	TransferPaused          = "paused"
	TransferCompleted       = "completed"
	TransferPartiallyFailed = "partially_failed"
	TransferFailed          = "failed"
	TransferCancelled       = "cancelled"
)

type CreateUploadRequest struct {
	Sources []LocalRef `json:"sources" binding:"required,min=1"`
	Target  CloudRef   `json:"target" binding:"required"`
}

type Transfer struct {
	ID             string          `json:"id"`
	Status         string          `json:"status"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	TotalFiles     int             `json:"totalFiles"`
	CompletedFiles int             `json:"completedFiles"`
	FailedFiles    int             `json:"failedFiles"`
	TotalBytes     int64           `json:"totalBytes"`
	UploadedBytes  int64           `json:"uploadedBytes"`
	ConfirmedBytes int64           `json:"confirmedBytes"`
	Speed          int64           `json:"speed"`
	HashSpeed      int64           `json:"hashSpeed"`
	QueuedFiles    int             `json:"queuedFiles"`
	ActiveFiles    int             `json:"activeFiles"`
	QueuePosition  int             `json:"queuePosition"`
	ETASeconds     *int64          `json:"etaSeconds"`
	QueueOrder     int64           `json:"queueOrder"`
	Sources        []LocalRef      `json:"sources"`
	Target         CloudRef        `json:"target"`
	RetryOf        string          `json:"retryOf,omitempty"`
	Retryable      bool            `json:"retryable"`
	CurrentFiles   []TransferFile  `json:"currentFiles"`
	Errors         []TransferError `json:"errors"`
}

type TransferFile struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Completed int64  `json:"completed"`
	Confirmed int64  `json:"confirmed"`
	Speed     int64  `json:"speed"`
	Phase     string `json:"phase"`
	Hashed    int64  `json:"hashed"`
	HashSpeed int64  `json:"hashSpeed"`
	// Status 为文件级状态：queued/hashing/uploading/completed/failed/cancelled。
	// 旧持久化数据可能为空，前端应做兜底。
	Status string `json:"status,omitempty"`
}

type TransferError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type DeleteTransferResult struct {
	Pending bool `json:"pending"`
}

type ClearTransfersResult struct {
	Deleted int `json:"deleted"`
}

type TransferSummary struct {
	ActiveTasks    int    `json:"activeTasks"`
	QueuedTasks    int    `json:"queuedTasks"`
	PausedTasks    int    `json:"pausedTasks"`
	FailedTasks    int    `json:"failedTasks"`
	ActiveFiles    int    `json:"activeFiles"`
	QueuedFiles    int    `json:"queuedFiles"`
	Speed          int64  `json:"speed"`
	HashSpeed      int64  `json:"hashSpeed"`
	ConfirmedBytes int64  `json:"confirmedBytes"`
	TotalBytes     int64  `json:"totalBytes"`
	ETASeconds     *int64 `json:"etaSeconds"`
}

type TransferSnapshot struct {
	Items   []Transfer      `json:"items"`
	Summary TransferSummary `json:"summary"`
}

type TransferPriorityRequest struct {
	Direction string `json:"direction"`
}
