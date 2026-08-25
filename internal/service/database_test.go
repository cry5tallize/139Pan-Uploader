package service

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"139Pan-Manager/internal/model"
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

func TestDatabaseMigrationBackfillsShareItems(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := sql.Open("sqlite", databaseDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for version := 1; version <= 3; version++ {
		for _, statement := range databaseMigrations[version] {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("migration %d: %v", version, err)
			}
		}
		if _, err := db.Exec("INSERT INTO schema_migrations(version, applied_at) VALUES (?, 'now')", version); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO shares
		(id, token_hash, title, object_id, object_name, object_is_dir, object_size, created_at, updated_at, token)
		VALUES ('share', X'01', '资料', 'folder', '文档', 1, -42,
		'2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 'token')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	database, err := OpenDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var objectID, objectName string
	var isDir bool
	var size int64
	if err := database.SQL().QueryRow(`SELECT object_id, object_name, object_is_dir, object_size
		FROM share_items WHERE share_id = 'share'`).Scan(&objectID, &objectName, &isDir, &size); err != nil {
		t.Fatal(err)
	}
	if objectID != "folder" || objectName != "文档" || !isDir || size != 0 {
		t.Fatalf("backfilled item = %q, %q, %v, %d", objectID, objectName, isDir, size)
	}
	service := NewShareService(database, &shareTestCloud{entries: map[string][]model.CloudEntry{}})
	shares, err := service.List()
	if err != nil || len(shares) != 1 || len(shares[0].Objects) != 1 || shares[0].Objects[0].ID != "folder" {
		t.Fatalf("migrated shares = %#v, err = %v", shares, err)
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

	_, err = database.SQL().Exec(`INSERT INTO share_items
		(share_id, position, object_id, object_name, object_is_dir, object_size)
		VALUES ('missing', 0, 'object', 'name', 0, 0)`)
	if err == nil {
		t.Fatal("expected share_items foreign key constraint error")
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
