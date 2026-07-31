package service

import (
	"errors"
)

type ErrorCode string

const (
	CodeInvalid            ErrorCode = "INVALID_REQUEST"
	CodeNotFound           ErrorCode = "NOT_FOUND"
	CodeForbidden          ErrorCode = "FORBIDDEN"
	CodeConflict           ErrorCode = "CONFLICT"
	CodeNotInitialized     ErrorCode = "NOT_INITIALIZED"
	CodeAlreadyInitialized ErrorCode = "ALREADY_INITIALIZED"
	CodeCloudUnavailable   ErrorCode = "CLOUD_UNAVAILABLE"
	CodeInvalidCredentials ErrorCode = "INVALID_CREDENTIALS"
	CodeUpstream           ErrorCode = "UPSTREAM_ERROR"
)

type Error struct {
	Code    ErrorCode
	Message string
	Err     error
}

func (e *Error) Error() string {
	return e.Message
}

func (e *Error) Unwrap() error { return e.Err }

func NewError(code ErrorCode, message string) error {
	return &Error{Code: code, Message: message}
}

func WrapError(code ErrorCode, message string, err error) error {
	return &Error{Code: code, Message: message, Err: err}
}

func ErrorCodeOf(err error) ErrorCode {
	var serviceErr *Error
	if errors.As(err, &serviceErr) {
		return serviceErr.Code
	}
	return CodeUpstream
}
