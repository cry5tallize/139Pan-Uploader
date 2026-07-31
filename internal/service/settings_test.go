package service

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"139Pan-Manager/internal/model"
)

func TestSettingsBootstrapWithoutYun139Credentials(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	config, err := NewConfigService(filepath.Join(directory, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	local := NewLocalService(config)
	cloud := NewCloudService(config, slog.New(slog.NewTextHandler(io.Discard, nil)))
	settings := NewSettingsService(config, local, cloud)

	view, err := settings.Bootstrap(context.Background(), model.BootstrapRequest{
		LocalRoots: []model.LocalRoot{{Name: "Root", Path: rootPath, Mode: model.RootModeReadWrite}},
		Upload:     model.UploadSettings{MaxConcurrentFiles: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !config.Initialized() || view.Yun139.Configured || view.Yun139.Connected {
		t.Fatalf("settings view = %#v", view)
	}
	if err := settings.InitializeCloud(context.Background()); err != nil {
		t.Fatalf("initialize empty cloud credentials: %v", err)
	}
}

func TestSettingsBootstrapRejectsPartialYun139Credentials(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	config, err := NewConfigService(filepath.Join(directory, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	local := NewLocalService(config)
	cloud := NewCloudService(config, slog.New(slog.NewTextHandler(io.Discard, nil)))
	settings := NewSettingsService(config, local, cloud)

	_, err = settings.Bootstrap(context.Background(), model.BootstrapRequest{
		LocalRoots: []model.LocalRoot{{Name: "Root", Path: rootPath, Mode: model.RootModeReadWrite}},
		Upload:     model.UploadSettings{MaxConcurrentFiles: 2},
		Yun139:     model.Yun139Credentials{Username: "incomplete"},
	})
	if ErrorCodeOf(err) != CodeInvalid || config.Initialized() {
		t.Fatalf("partial credentials: initialized=%v err=%v", config.Initialized(), err)
	}
}
