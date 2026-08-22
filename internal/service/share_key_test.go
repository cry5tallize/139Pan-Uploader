package service

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadShareKeyPersistsAndReusesKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "share.key")
	first, err := LoadShareKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 {
		t.Fatalf("key length = %d", len(first))
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("share key was not persisted: %v", err)
	}
	second, err := LoadShareKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("reloaded share key differs")
	}
}
