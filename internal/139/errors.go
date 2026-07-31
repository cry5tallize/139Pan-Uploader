package yun139

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidCredentials = errors.New("yun139: invalid credentials")
	ErrUnsupported        = errors.New("yun139: unsupported operation")
	ErrNotFound           = errors.New("yun139: object not found")
	ErrClientClosed       = errors.New("yun139: client is closed")
)

type APIError struct {
	Operation  string
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("yun139: %s failed: %s (%s)", e.Operation, e.Message, e.Code)
	}
	if e.StatusCode != 0 {
		return fmt.Sprintf("yun139: %s failed: HTTP %d: %s", e.Operation, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("yun139: %s failed: %s", e.Operation, e.Message)
}
