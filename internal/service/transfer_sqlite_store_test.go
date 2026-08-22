package service

import (
	"path/filepath"
	"testing"
)

func TestSQLiteTransferStoreSkipsMissingLegacyFile(t *testing.T) {
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	missingPath := filepath.Join(t.TempDir(), "transfers.json")
	if _, err := newSQLiteTransferStore(database, missingPath); err != nil {
		t.Fatalf("missing legacy file should be skipped: %v", err)
	}

	var count int
	if err := database.SQL().QueryRow(
		"SELECT COUNT(*) FROM storage_migrations WHERE name = ?",
		transferJSONImportMigration,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("missing legacy file created %d migration markers", count)
	}
}
