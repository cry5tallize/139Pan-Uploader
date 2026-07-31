package handler

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"139Pan-Manager/internal/service"

	"github.com/gin-gonic/gin"
)

const maxJSONBody = 1 << 20

func decodeJSON(c *gin.Context, target any) error {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return service.NewError(service.CodeInvalid, "Content-Type 必须是 application/json")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBody)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return service.WrapError(service.CodeInvalid, "JSON 请求无效", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return service.NewError(service.CodeInvalid, "JSON 请求只能包含一个对象")
	}
	return nil
}

func writeError(c *gin.Context, err error) {
	code := service.ErrorCodeOf(err)
	status := http.StatusBadGateway
	switch code {
	case service.CodeInvalid:
		status = http.StatusBadRequest
	case service.CodeNotFound:
		status = http.StatusNotFound
	case service.CodeForbidden:
		status = http.StatusForbidden
	case service.CodeConflict, service.CodeAlreadyInitialized:
		status = http.StatusConflict
	case service.CodeNotInitialized, service.CodeCloudUnavailable:
		status = http.StatusServiceUnavailable
	case service.CodeInvalidCredentials:
		status = http.StatusUnauthorized
	}
	message := "请求失败"
	var serviceErr *service.Error
	if errors.As(err, &serviceErr) {
		message = serviceErr.Message
	}
	c.JSON(status, errorResponse(string(code), message))
}

func errorResponse(code, message string) gin.H {
	return gin.H{"error": gin.H{"code": code, "message": message, "details": nil}}
}

func queryInt(c *gin.Context, name string, fallback int) (int, error) {
	value := strings.TrimSpace(c.Query(name))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, service.NewError(service.CodeInvalid, name+" 必须是整数")
	}
	return parsed, nil
}

func queryUint64(c *gin.Context, name string) (uint64, error) {
	value := strings.TrimSpace(c.Query(name))
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil || parsed == 0 {
		return 0, service.NewError(service.CodeInvalid, name+" 必须是正整数")
	}
	return parsed, nil
}
