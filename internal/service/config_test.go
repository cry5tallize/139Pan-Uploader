package service

import (
	"os"
	"path/filepath"
	"testing"

	"139Pan-Manager/internal/model"
)

func TestConfigServiceBootstrapAndSystemCredentialUpdate(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(directory, "config.json")
	service, err := NewConfigService(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if service.Initialized() {
		t.Fatal("new service unexpectedly initialized")
	}
	created, err := service.Bootstrap(model.Config{
		LocalRoots: []model.LocalRoot{{Name: "Root", Path: rootPath, Mode: model.RootModeReadWrite}},
		Upload:     model.UploadSettings{MaxConcurrentFiles: 2},
		Yun139:     model.Yun139Credentials{Authorization: "old"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Revision != 1 || created.LocalRoots[0].ID == "" {
		t.Fatalf("created config = %#v", created)
	}
	if _, err := service.UpdateUploadLimit(99, 3); ErrorCodeOf(err) != CodeConflict {
		t.Fatalf("stale revision error = %v", err)
	}
	if err := service.ReplaceCredentialsSystem(model.Yun139Credentials{Authorization: "new", Account: "account"}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewConfigService(configPath)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := reloaded.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Yun139.Authorization != "new" || snapshot.Upload.MaxConcurrentFiles != 2 || len(snapshot.LocalRoots) != 1 || snapshot.Revision != 2 {
		t.Fatalf("reloaded config = %#v", snapshot)
	}
}

func TestConfigServiceRejectsOverlappingRoots(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	child := filepath.Join(directory, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	service, err := NewConfigService(filepath.Join(directory, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Bootstrap(model.Config{
		LocalRoots: []model.LocalRoot{
			{Name: "Parent", Path: directory, Mode: model.RootModeReadWrite},
			{Name: "Child", Path: child, Mode: model.RootModeReadOnly},
		},
		Upload: model.UploadSettings{MaxConcurrentFiles: 2},
	})
	if ErrorCodeOf(err) != CodeConflict {
		t.Fatalf("overlap error = %v", err)
	}
}

func TestConfigServiceRejectsTrailingJSON(t *testing.T) {
	t.Parallel()
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte(`{"version":1} {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewConfigService(configPath); err == nil {
		t.Fatal("expected trailing JSON error")
	}
}

func TestConfigServiceBootstrapRequiresLocalRoot(t *testing.T) {
	t.Parallel()
	service, err := NewConfigService(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	err = service.ValidateBootstrap(model.Config{Upload: model.UploadSettings{MaxConcurrentFiles: 2}})
	if ErrorCodeOf(err) != CodeInvalid {
		t.Fatalf("missing root error = %v", err)
	}
}
