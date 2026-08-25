package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const latestDatabaseVersion = 4

// Database 是应用内唯一的 SQLite 连接入口。
// SQLite 在本项目中是单进程数据库，因此写连接池固定为一个连接，
// 避免上传进度和分享访问在 Windows 文件锁上互相干扰。
type Database struct {
	db   *sql.DB
	path string
}

func OpenDatabase(path string) (*Database, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	dsn := databaseDSN(absPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	instance := &Database{db: db, path: absPath}
	if err := instance.configure(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := instance.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return instance, nil
}

func databaseDSN(path string) string {
	slashPath := filepath.ToSlash(path)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	uri := url.URL{Scheme: "file", Path: slashPath}
	query := uri.Query()
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", "synchronous(NORMAL)")
	query.Add("_busy_timeout", "5000")
	uri.RawQuery = query.Encode()
	return uri.String()
}

func (d *Database) Path() string { return d.path }

func (d *Database) SQL() *sql.DB { return d.db }

func (d *Database) Close() error {
	if d == nil || d.db == nil {
		return nil
	}
	return d.db.Close()
}

func (d *Database) configure(ctx context.Context) error {
	for _, statement := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := d.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure sqlite database: %w", err)
		}
	}
	return nil
}

func (d *Database) migrate(ctx context.Context) error {
	if _, err := d.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`); err != nil {
		return fmt.Errorf("create schema migrations table: %w", err)
	}

	var current int
	if err := d.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if current > latestDatabaseVersion {
		return fmt.Errorf("unsupported sqlite database version %d", current)
	}

	for version := current + 1; version <= latestDatabaseVersion; version++ {
		if err := d.applyMigration(ctx, version); err != nil {
			return err
		}
	}
	return nil
}

func (d *Database) applyMigration(ctx context.Context, version int) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin sqlite migration %d: %w", version, err)
	}
	defer func() { _ = tx.Rollback() }()

	statements, ok := databaseMigrations[version]
	if !ok {
		return fmt.Errorf("missing sqlite migration %d", version)
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply sqlite migration %d: %w", version, err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)",
		version, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("record sqlite migration %d: %w", version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sqlite migration %d: %w", version, err)
	}
	return nil
}

var databaseMigrations = map[int][]string{
	1: {
		`CREATE TABLE storage_migrations (
			name TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL,
			source_path TEXT NOT NULL
		)`,
		`CREATE TABLE transfers (
			id TEXT PRIMARY KEY,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			queue_order INTEGER NOT NULL DEFAULT 0,
			retry_of TEXT NOT NULL DEFAULT '',
			total_files INTEGER NOT NULL DEFAULT 0,
			completed_files INTEGER NOT NULL DEFAULT 0,
			failed_files INTEGER NOT NULL DEFAULT 0,
			total_bytes INTEGER NOT NULL DEFAULT 0,
			uploaded_bytes INTEGER NOT NULL DEFAULT 0,
			confirmed_bytes INTEGER NOT NULL DEFAULT 0,
			sources_json TEXT NOT NULL,
			target_json TEXT NOT NULL,
			current_files_json TEXT NOT NULL,
			errors_json TEXT NOT NULL
		)`,
		`CREATE INDEX transfers_status_created_idx ON transfers(status, created_at DESC)`,
		`CREATE INDEX transfers_queue_order_idx ON transfers(queue_order)`,
		`CREATE TABLE shares (
			id TEXT PRIMARY KEY,
			token_hash BLOB NOT NULL UNIQUE,
			title TEXT NOT NULL,
			object_id TEXT NOT NULL,
			object_name TEXT NOT NULL,
			object_is_dir INTEGER NOT NULL CHECK (object_is_dir IN (0, 1)),
			object_size INTEGER NOT NULL DEFAULT 0,
			password_hash BLOB,
			expires_at TEXT,
			enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
			access_count INTEGER NOT NULL DEFAULT 0,
			last_access_at TEXT,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX shares_enabled_expires_idx ON shares(enabled, expires_at)`,
		`CREATE INDEX shares_created_idx ON shares(created_at DESC)`,
	},
	2: {
		`ALTER TABLE shares ADD COLUMN token TEXT NOT NULL DEFAULT ''`,
	},
	3: {
		`ALTER TABLE shares ADD COLUMN password_ciphertext BLOB`,
	},
	4: {
		`CREATE TABLE share_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			share_id TEXT NOT NULL REFERENCES shares(id) ON DELETE CASCADE,
			position INTEGER NOT NULL,
			object_id TEXT NOT NULL,
			object_name TEXT NOT NULL,
			object_is_dir INTEGER NOT NULL CHECK (object_is_dir IN (0, 1)),
			object_size INTEGER NOT NULL DEFAULT 0 CHECK (object_size >= 0),
			UNIQUE (share_id, position),
			UNIQUE (share_id, object_id),
			UNIQUE (share_id, object_name)
		)`,
		`CREATE INDEX share_items_share_position_idx ON share_items(share_id, position)`,
		`INSERT INTO share_items (share_id, position, object_id, object_name, object_is_dir, object_size)
			SELECT id, 0, object_id, object_name, object_is_dir, MAX(object_size, 0) FROM shares`,
	},
}

func schemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var version int
	if err := db.QueryRowContext(ctx, "SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	return version, nil
}
