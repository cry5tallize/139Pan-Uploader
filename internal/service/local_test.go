package service

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"139Pan-Manager/internal/model"
)

func TestLocalServiceOperationsAndSandbox(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	writablePath := filepath.Join(directory, "writable")
	readOnlyPath := filepath.Join(directory, "readonly")
	if err := os.Mkdir(writablePath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(readOnlyPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(writablePath, "source.txt"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{
		{ID: "write", Name: "Writable", Path: writablePath, Mode: model.RootModeReadWrite},
		{ID: "read", Name: "Readonly", Path: readOnlyPath, Mode: model.RootModeReadOnly},
	})
	local := NewLocalService(config)
	source, err := local.OpenContent(model.LocalRef{RootID: "write", Path: "source.txt"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(source)
	if closeErr := source.Close(); err == nil {
		err = closeErr
	}
	if err != nil || string(data) != "content" {
		t.Fatalf("content data=%q err=%v", data, err)
	}
	if _, err := local.OpenContent(model.LocalRef{RootID: "write"}); ErrorCodeOf(err) != CodeInvalid {
		t.Fatalf("directory content error = %v", err)
	}

	if err := local.CreateFolder(model.LocalCreateFolderRequest{Parent: model.LocalRef{RootID: "write"}, Name: "folder"}); err != nil {
		t.Fatal(err)
	}
	if err := local.Rename(model.LocalRenameRequest{Source: model.LocalRef{RootID: "write", Path: "source.txt"}, Name: "renamed.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := local.Copy(context.Background(), model.LocalTransferRequest{Source: model.LocalRef{RootID: "write", Path: "renamed.txt"}, Target: model.LocalRef{RootID: "write", Path: "folder"}}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(writablePath, "folder", "renamed.txt")); err != nil || string(data) != "content" {
		t.Fatalf("copied file data=%q err=%v", data, err)
	}
	if err := local.Move(context.Background(), model.LocalTransferRequest{Source: model.LocalRef{RootID: "write", Path: "renamed.txt"}, Target: model.LocalRef{RootID: "write", Path: "folder"}}); ErrorCodeOf(err) != CodeConflict {
		t.Fatalf("expected conflict, got %v", err)
	}
	if err := local.CreateFolder(model.LocalCreateFolderRequest{Parent: model.LocalRef{RootID: "read"}, Name: "blocked"}); ErrorCodeOf(err) != CodeForbidden {
		t.Fatalf("read-only error = %v", err)
	}
	if _, err := local.List("write", "../outside", 0, 100, "name", "asc"); ErrorCodeOf(err) != CodeInvalid {
		t.Fatalf("traversal error = %v", err)
	}
	result, err := local.List("write", "folder", 0, 100, "name", "asc")
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || result.Items[0].Name != "renamed.txt" {
		t.Fatalf("list result = %#v", result)
	}
	if err := local.Delete(model.LocalDeleteRequest{Items: []model.LocalRef{{RootID: "write", Path: "folder/renamed.txt"}}}); err != nil {
		t.Fatal(err)
	}
}

func TestLocalServiceRejectsEscapingSymlink(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	outsidePath := filepath.Join(directory, "outside")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outsidePath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsidePath, filepath.Join(rootPath, "escape")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadWrite}})
	local := NewLocalService(config)
	if _, err := local.List("root", "escape", 0, 100, "name", "asc"); err == nil {
		t.Fatal("expected escaping symlink to be rejected")
	}
}

func newLocalTestConfig(t *testing.T, directory string, roots []model.LocalRoot) *ConfigService {
	t.Helper()
	config, err := NewConfigService(filepath.Join(directory, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.Bootstrap(model.Config{LocalRoots: roots, Upload: model.UploadSettings{MaxConcurrentFiles: 2}}); err != nil {
		t.Fatal(err)
	}
	return config
}
