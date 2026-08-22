package service

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenDatabaseMigratesAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "app.db")
	database, err := OpenDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := schemaVersion(context.Background(), database.SQL()); err != nil || got != latestDatabaseVersion {
		t.Fatalf("schema version = %d, err = %v", got, err)
	}
	var foreignKeys int
	if err := database.SQL().QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d", foreignKeys)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	database, err = OpenDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if got, err := schemaVersion(context.Background(), database.SQL()); err != nil || got != latestDatabaseVersion {
		t.Fatalf("reopened schema version = %d, err = %v", got, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseRejectsUnknownFutureVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	database, err := OpenDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL().Exec("INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)", latestDatabaseVersion+1, "now"); err != nil {
		t.Fatal(err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDatabase(path); err == nil {
		t.Fatal("expected future version error")
	}
}

func TestDatabaseSchemaEnforcesShareConstraints(t *testing.T) {
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	_, err = database.SQL().Exec(`INSERT INTO shares
		(id, token_hash, title, object_id, object_name, object_is_dir, created_at, updated_at)
		VALUES ('id', X'01', 'title', 'object', 'name', 2, 'now', 'now')`)
	if err == nil {
		t.Fatal("expected object_is_dir check constraint error")
	}

	var count int
	if err := database.SQL().QueryRow("SELECT COUNT(*) FROM shares").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("shares count = %d", count)
	}
}

func TestDatabaseDriverIsModernSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	database, err := OpenDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	if _, err := sql.Open("sqlite", database.Path()); err != nil {
		t.Fatal(err)
	}
}
