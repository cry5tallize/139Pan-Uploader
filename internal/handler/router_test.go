package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"139Pan-Manager/internal/model"
	"139Pan-Manager/internal/service"
	"github.com/gin-gonic/gin/binding"
)

func TestCreateShareRequestValidationAcceptsMultiObjectPayload(t *testing.T) {
	request := model.CreateShareRequest{
		Title: "资料",
		Objects: []model.CreateShareObject{{
			Object: model.CloudRef{ID: "file"}, ObjectName: "file.txt", ObjectSize: 12,
		}},
	}
	if err := binding.Validator.ValidateStruct(request); err != nil {
		t.Fatalf("multi-object request validation failed: %v", err)
	}
	request.Objects[0].Object.ID = ""
	if err := binding.Validator.ValidateStruct(request); err == nil {
		t.Fatal("expected nested object ID validation error")
	}
}

func TestRouterBootstrapGateAndStrictJSON(t *testing.T) {
	t.Parallel()
	config, err := service.NewConfigService(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	local := service.NewLocalService(config)
	cloud := service.NewCloudService(config, logger)
	settings := service.NewSettingsService(config, local, cloud)
	transfers := service.NewTransferService(config, local, cloud, model.DefaultUploadLimit)
	t.Cleanup(transfers.Close)
	router := NewRouter(Dependencies{Config: config, Settings: settings, Local: local, Cloud: cloud, Transfers: transfers, Logger: logger})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/status", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"initialized":false`) {
		t.Fatalf("bootstrap status: code=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:13005/health", nil)
	request.Header.Set("Origin", "http://127.0.0.1:13005")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("same-origin request: code=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:13005/health", nil)
	request.Header.Set("Origin", "http://example.com")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin request: code=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("settings gate: code=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/v1/bootstrap", bytes.NewBufferString(`{"unknown":true}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("strict JSON: code=%d body=%s", response.Code, response.Body.String())
	}

	rootPath := t.TempDir()
	payload, err := json.Marshal(map[string]any{
		"localRoots": []map[string]any{{"name": "Root", "path": rootPath, "mode": model.RootModeReadWrite}},
		"upload":     map[string]any{"maxConcurrentFiles": 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/v1/bootstrap", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"configured":false`) {
		t.Fatalf("local-only bootstrap: code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestSettingsResponseDoesNotExposeCredentials(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	config, err := service.NewConfigService(filepath.Join(directory, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.Bootstrap(model.Config{
		LocalRoots: []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadOnly}},
		Upload:     model.UploadSettings{MaxConcurrentFiles: 2},
		Yun139: model.Yun139Credentials{
			Authorization: "secret-authorization", Password: "secret-password", MailCookies: "secret-cookie", Account: "account",
		},
	}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	local := service.NewLocalService(config)
	cloud := service.NewCloudService(config, logger)
	settings := service.NewSettingsService(config, local, cloud)
	transfers := service.NewTransferService(config, local, cloud, model.DefaultUploadLimit)
	t.Cleanup(transfers.Close)
	router := NewRouter(Dependencies{Config: config, Settings: settings, Local: local, Cloud: cloud, Transfers: transfers, Logger: logger})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("settings: code=%d body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, secret := range []string{"secret-authorization", "secret-password", "secret-cookie"} {
		if strings.Contains(body, secret) {
			t.Fatalf("settings leaked %q: %s", secret, body)
		}
	}

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/api/v1/transfers", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"deleted":0`) {
		t.Fatalf("clear transfers: code=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/api/v1/transfers/missing", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("delete missing transfer: code=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/transfers/missing/pause", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("pause missing transfer: code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestLocalContentSupportsRangeAndHead(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootPath, "video.mp4"), []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	config, err := service.NewConfigService(filepath.Join(directory, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.Bootstrap(model.Config{
		LocalRoots: []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadOnly}},
		Upload:     model.UploadSettings{MaxConcurrentFiles: 1},
	}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	local := service.NewLocalService(config)
	cloud := service.NewCloudService(config, logger)
	settings := service.NewSettingsService(config, local, cloud)
	transfers := service.NewTransferService(config, local, cloud, 1)
	t.Cleanup(transfers.Close)
	router := NewRouter(Dependencies{Config: config, Settings: settings, Local: local, Cloud: cloud, Transfers: transfers, Logger: logger})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/local/content?rootId=root&path=video.mp4", nil)
	request.Header.Set("Range", "bytes=2-5")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusPartialContent || response.Body.String() != "2345" {
		t.Fatalf("range: code=%d body=%q", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Range"); got != "bytes 2-5/10" {
		t.Fatalf("content range = %q", got)
	}

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodHead, "/api/v1/local/content?rootId=root&path=video.mp4", nil))
	if response.Code != http.StatusOK || response.Body.Len() != 0 || response.Header().Get("Content-Length") != "10" {
		t.Fatalf("head: code=%d length=%q body=%q", response.Code, response.Header().Get("Content-Length"), response.Body.String())
	}
}
