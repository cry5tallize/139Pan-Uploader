package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"139Pan-Manager/internal/model"
)

type shareTestCloud struct {
	entries map[string][]model.CloudEntry
}

func (c *shareTestCloud) ListAll(_ context.Context, parentID string) ([]model.CloudEntry, error) {
	return append([]model.CloudEntry(nil), c.entries[parentID]...), nil
}

func (c *shareTestCloud) DownloadURL(_ context.Context, reference model.CloudRef) (string, error) {
	return "https://download.invalid/" + reference.ID, nil
}

func TestShareServiceCreatesAndUnlocksShare(t *testing.T) {
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	cloud := &shareTestCloud{entries: map[string][]model.CloudEntry{
		"root":   {{ID: "file", Name: "note.txt", Size: 12}},
		"folder": {{ID: "child", Name: "child.txt", Size: 5}},
	}}
	service := NewShareService(database, cloud)
	created, err := service.Create(model.CreateShareRequest{Title: "资料", Object: &model.CloudRef{ID: "folder", IsDir: true}, ObjectName: "资料文件夹", ObjectSize: 2048, Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if created.URL == "" || !created.Share.HasPassword {
		t.Fatalf("created share = %#v", created)
	}
	if created.Share.ObjectName != "资料文件夹" || created.Share.ObjectSize != 2048 {
		t.Fatalf("share metadata = %#v", created.Share)
	}
	items, err := service.List()
	if err != nil || len(items) != 1 || items[0].URL != created.URL {
		t.Fatalf("stored share URL = %#v, err = %v", items, err)
	}
	if strings.Contains(created.URL, "secret") {
		t.Fatal("share URL contains password")
	}
	if _, err := service.ListPublicEntries(strings.TrimPrefix(created.URL, "/s/"), "", ""); err == nil {
		t.Fatal("expected locked share")
	}
	unlock, err := service.Unlock(strings.TrimPrefix(created.URL, "/s/"), "secret")
	if err != nil {
		t.Fatal(err)
	}
	list, err := service.ListPublicEntries(strings.TrimPrefix(created.URL, "/s/"), unlock.Ticket, "")
	if err != nil || len(list.Items) != 1 || list.Items[0].Name != "child.txt" {
		t.Fatalf("list = %#v, err = %v", list, err)
	}
}

func TestShareServiceRejectsTraversalAndExpiredShare(t *testing.T) {
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	service := NewShareService(database, &shareTestCloud{entries: map[string][]model.CloudEntry{}})
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	created, err := service.Create(model.CreateShareRequest{Title: "资料", Object: &model.CloudRef{ID: "folder", IsDir: true}, ExpiresAt: &future})
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(created.URL, "/s/")
	if _, err := service.ListPublicEntries(token, "", "../outside"); err == nil {
		t.Fatal("expected traversal error")
	}
	_, err = service.db.Exec("UPDATE shares SET expires_at = ? WHERE id = ?", time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), created.Share.ID)
	if _, err := service.Resolve(token); err == nil {
		t.Fatal("expected expired share error")
	}
}

func TestShareServiceUpdatesExpirationAndPassword(t *testing.T) {
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	service := NewShareService(database, &shareTestCloud{entries: map[string][]model.CloudEntry{}})
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	created, err := service.Create(model.CreateShareRequest{
		Title: "资料", Object: &model.CloudRef{ID: "file"}, Password: "secret", ExpiresAt: &future,
	})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := service.Update(created.Share.ID, model.UpdateShareRequest{Title: "资料"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Password != "secret" || updated.ExpiresAt == nil {
		t.Fatalf("unchanged credentials = %#v", updated)
	}

	empty := ""
	updated, err = service.Update(created.Share.ID, model.UpdateShareRequest{
		Title: "资料", Password: &empty, ExpiresAt: &empty,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.HasPassword || updated.Password != "" || updated.ExpiresAt != nil {
		t.Fatalf("cleared credentials = %#v", updated)
	}
}

func TestShareServiceCreatesMultiObjectShare(t *testing.T) {
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	service := NewShareService(database, &shareTestCloud{entries: map[string][]model.CloudEntry{
		"folder": {{ID: "child", Name: "child.txt", Size: 5}},
	}})
	created, err := service.Create(model.CreateShareRequest{
		Title: "项目资料",
		Objects: []model.CreateShareObject{
			{Object: model.CloudRef{ID: "file"}, ObjectName: "note.txt", ObjectSize: 12},
			{Object: model.CloudRef{ID: "folder", IsDir: true}, ObjectName: "docs"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Share.Objects) != 2 {
		t.Fatalf("objects = %#v", created.Share.Objects)
	}
	token := strings.TrimPrefix(created.URL, "/s/")
	info, err := service.PublicInfo(token)
	if err != nil || !info.IsCollection || info.ObjectCount != 2 {
		t.Fatalf("public info = %#v, err = %v", info, err)
	}
	root, err := service.ListPublicEntries(token, "", "")
	if err != nil || len(root.Items) != 2 || root.Items[0].Path != "note.txt" || root.Items[1].Path != "docs" {
		t.Fatalf("root = %#v, err = %v", root, err)
	}
	directory, err := service.ListPublicEntries(token, "", "docs")
	if err != nil || len(directory.Items) != 1 || directory.Items[0].Path != "docs/child.txt" {
		t.Fatalf("directory = %#v, err = %v", directory, err)
	}
	url, _, err := service.PublicDownload(token, "", "note.txt")
	if err != nil || url != "https://download.invalid/file" {
		t.Fatalf("download URL = %q, err = %v", url, err)
	}
	if _, _, err := service.PublicDownload(token, "", "outside.txt"); err == nil {
		t.Fatal("expected unshared object error")
	}
	for _, invalidPath := range []string{"../outside", "docs/../note.txt", "docs/./child.txt", "docs//child.txt", `docs\child.txt`, "note.txt/child"} {
		if _, _, err := service.PublicDownload(token, "", invalidPath); err == nil {
			t.Errorf("expected invalid path error for %q", invalidPath)
		}
	}
	if err := service.Delete(created.Share.ID); err != nil {
		t.Fatal(err)
	}
	var itemCount int
	if err := database.SQL().QueryRow("SELECT COUNT(*) FROM share_items WHERE share_id = ?", created.Share.ID).Scan(&itemCount); err != nil || itemCount != 0 {
		t.Fatalf("remaining share items = %d, err = %v", itemCount, err)
	}
}

func TestShareServiceRejectsAmbiguousMultiObjectShare(t *testing.T) {
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	service := NewShareService(database, &shareTestCloud{entries: map[string][]model.CloudEntry{}})
	_, err = service.Create(model.CreateShareRequest{
		Title: "资料",
		Objects: []model.CreateShareObject{
			{Object: model.CloudRef{ID: "one"}, ObjectName: "same.txt"},
			{Object: model.CloudRef{ID: "two"}, ObjectName: "same.txt"},
		},
	})
	if err == nil {
		t.Fatal("expected duplicate object name error")
	}
	tooMany := make([]model.CreateShareObject, maxShareObjects+1)
	for index := range tooMany {
		tooMany[index] = model.CreateShareObject{Object: model.CloudRef{ID: fmt.Sprintf("object-%d", index)}, ObjectName: fmt.Sprintf("object-%d", index)}
	}
	if _, err := service.Create(model.CreateShareRequest{Title: "资料", Objects: tooMany}); err == nil {
		t.Fatal("expected share object limit error")
	}
}
