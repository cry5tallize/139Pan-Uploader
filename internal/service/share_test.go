package service

import (
	"context"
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
	created, err := service.Create(model.CreateShareRequest{Title: "资料", Object: model.CloudRef{ID: "folder", IsDir: true}, ObjectName: "资料文件夹", ObjectSize: 2048, Password: "secret"})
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
	created, err := service.Create(model.CreateShareRequest{Title: "资料", Object: model.CloudRef{ID: "folder", IsDir: true}, ExpiresAt: &future})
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
