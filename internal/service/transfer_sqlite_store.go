package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"139Pan-Manager/internal/model"
)

const transferJSONImportMigration = "transfers_json_import_v1"

type sqliteTransferStore struct {
	database   *Database
	legacyPath string
}

func newSQLiteTransferStore(database *Database, legacyPath string) (*sqliteTransferStore, error) {
	if database == nil || database.SQL() == nil {
		return nil, errors.New("sqlite transfer store requires a database")
	}
	store := &sqliteTransferStore{database: database, legacyPath: legacyPath}
	if err := store.importLegacy(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *sqliteTransferStore) load() ([]model.Transfer, error) {
	rows, err := s.database.SQL().Query(`SELECT id, status, created_at, updated_at,
		queue_order, retry_of, total_files, completed_files, failed_files, total_bytes,
		uploaded_bytes, confirmed_bytes, sources_json, target_json, current_files_json,
		errors_json FROM transfers ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query sqlite transfers: %w", err)
	}
	defer rows.Close()

	items := make([]model.Transfer, 0)
	for rows.Next() {
		var transfer model.Transfer
		var createdAt, updatedAt string
		var sourcesJSON, targetJSON, currentFilesJSON, errorsJSON string
		if err := rows.Scan(&transfer.ID, &transfer.Status, &createdAt, &updatedAt,
			&transfer.QueueOrder, &transfer.RetryOf, &transfer.TotalFiles, &transfer.CompletedFiles,
			&transfer.FailedFiles, &transfer.TotalBytes, &transfer.UploadedBytes, &transfer.ConfirmedBytes,
			&sourcesJSON, &targetJSON, &currentFilesJSON, &errorsJSON); err != nil {
			return nil, fmt.Errorf("scan sqlite transfer: %w", err)
		}
		transfer.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse transfer created time: %w", err)
		}
		transfer.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
		if err != nil {
			return nil, fmt.Errorf("parse transfer updated time: %w", err)
		}
		for name, value := range map[string]string{
			"sources": sourcesJSON, "target": targetJSON, "current files": currentFilesJSON, "errors": errorsJSON,
		} {
			if value == "" {
				return nil, fmt.Errorf("sqlite transfer %s JSON is empty", name)
			}
		}
		if err := json.Unmarshal([]byte(sourcesJSON), &transfer.Sources); err != nil {
			return nil, fmt.Errorf("decode transfer sources: %w", err)
		}
		if err := json.Unmarshal([]byte(targetJSON), &transfer.Target); err != nil {
			return nil, fmt.Errorf("decode transfer target: %w", err)
		}
		if err := json.Unmarshal([]byte(currentFilesJSON), &transfer.CurrentFiles); err != nil {
			return nil, fmt.Errorf("decode transfer current files: %w", err)
		}
		if err := json.Unmarshal([]byte(errorsJSON), &transfer.Errors); err != nil {
			return nil, fmt.Errorf("decode transfer errors: %w", err)
		}
		items = append(items, transfer)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sqlite transfers: %w", err)
	}
	return items, nil
}

func (s *sqliteTransferStore) save(items []model.Transfer) error {
	tx, err := s.database.SQL().Begin()
	if err != nil {
		return fmt.Errorf("begin transfer save: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("DELETE FROM transfers"); err != nil {
		return fmt.Errorf("clear sqlite transfers: %w", err)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	for _, transfer := range items {
		if err := insertTransfer(tx, transfer); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transfer save: %w", err)
	}
	return nil
}

func insertTransfer(execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}, transfer model.Transfer) error {
	sources, err := json.Marshal(transfer.Sources)
	if err != nil {
		return fmt.Errorf("encode transfer sources: %w", err)
	}
	target, err := json.Marshal(transfer.Target)
	if err != nil {
		return fmt.Errorf("encode transfer target: %w", err)
	}
	currentFiles, err := json.Marshal(transfer.CurrentFiles)
	if err != nil {
		return fmt.Errorf("encode transfer current files: %w", err)
	}
	errorsJSON, err := json.Marshal(transfer.Errors)
	if err != nil {
		return fmt.Errorf("encode transfer errors: %w", err)
	}
	_, err = execer.Exec(`INSERT INTO transfers(
		id, status, created_at, updated_at, queue_order, retry_of, total_files,
		completed_files, failed_files, total_bytes, uploaded_bytes, confirmed_bytes,
		sources_json, target_json, current_files_json, errors_json)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		transfer.ID, transfer.Status, transfer.CreatedAt.UTC().Format(time.RFC3339Nano),
		transfer.UpdatedAt.UTC().Format(time.RFC3339Nano), transfer.QueueOrder, transfer.RetryOf,
		transfer.TotalFiles, transfer.CompletedFiles, transfer.FailedFiles, transfer.TotalBytes,
		transfer.UploadedBytes, transfer.ConfirmedBytes, string(sources), string(target),
		string(currentFiles), string(errorsJSON))
	if err != nil {
		return fmt.Errorf("insert sqlite transfer: %w", err)
	}
	return nil
}

func (s *sqliteTransferStore) importLegacy() error {
	if strings.TrimSpace(s.legacyPath) == "" {
		return nil
	}
	var marker string
	err := s.database.SQL().QueryRow("SELECT name FROM storage_migrations WHERE name = ?", transferJSONImportMigration).Scan(&marker)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check transfer JSON migration: %w", err)
	}
	data, err := os.ReadFile(s.legacyPath)
	if errors.Is(err, os.ErrNotExist) {
		return s.markImported(0)
	}
	if err != nil {
		return fmt.Errorf("read legacy transfer store: %w", err)
	}
	legacy, err := decodeTransferStore(data)
	if err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(legacy))
	for index := range legacy {
		if strings.TrimSpace(legacy[index].ID) == "" {
			return errors.New("legacy transfer store contains an empty task ID")
		}
		if _, exists := seen[legacy[index].ID]; exists {
			return fmt.Errorf("legacy transfer store contains duplicate task ID %q", legacy[index].ID)
		}
		seen[legacy[index].ID] = struct{}{}
		normalizePersistedTransfer(&legacy[index])
	}
	backupPath := s.legacyPath + ".pre-sqlite.bak"
	if err := copyFile(s.legacyPath, backupPath); err != nil {
		return fmt.Errorf("back up legacy transfer store: %w", err)
	}
	tx, err := s.database.SQL().Begin()
	if err != nil {
		return fmt.Errorf("begin transfer JSON migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, transfer := range legacy {
		if err := insertTransfer(tx, transfer); err != nil {
			return fmt.Errorf("import transfer %s: %w", transfer.ID, err)
		}
	}
	if _, err := tx.Exec("INSERT INTO storage_migrations(name, applied_at, source_path) VALUES(?, ?, ?)",
		transferJSONImportMigration, time.Now().UTC().Format(time.RFC3339Nano), s.legacyPath); err != nil {
		return fmt.Errorf("record transfer JSON migration: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transfer JSON migration: %w", err)
	}
	migratedPath := s.legacyPath + ".migrated"
	if err := os.Rename(s.legacyPath, migratedPath); err != nil {
		return fmt.Errorf("rename migrated transfer store: %w", err)
	}
	return nil
}

func copyFile(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	outputName := output.Name()
	succeeded := false
	defer func() {
		_ = output.Close()
		if !succeeded {
			_ = os.Remove(outputName)
		}
	}()
	if _, err := io.Copy(output, input); err != nil {
		return err
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	succeeded = true
	return nil
}

func (s *sqliteTransferStore) markImported(count int) error {
	_, err := s.database.SQL().Exec("INSERT INTO storage_migrations(name, applied_at, source_path) VALUES(?, ?, ?)",
		transferJSONImportMigration, time.Now().UTC().Format(time.RFC3339Nano), fmt.Sprintf("missing (%d)", count))
	if err != nil {
		return fmt.Errorf("record empty transfer JSON migration: %w", err)
	}
	return nil
}

func decodeTransferStore(data []byte) ([]model.Transfer, error) {
	stored := transferStoreFile{}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&stored); err != nil {
		return nil, fmt.Errorf("decode legacy transfer store: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode legacy transfer store: trailing JSON data")
	}
	if stored.Version != transferStoreVersion {
		return nil, fmt.Errorf("unsupported transfer store version %d", stored.Version)
	}
	return stored.Items, nil
}

func normalizePersistedTransfer(transfer *model.Transfer) {
	transfer.Speed = 0
	transfer.HashSpeed = 0
	transfer.Retryable = len(transfer.Sources) > 0 && transfer.Target.ID != "" && terminalTransfer(transfer.Status)
	if transfer.Errors == nil {
		transfer.Errors = []model.TransferError{}
	}
	if !terminalTransfer(transfer.Status) {
		transfer.Status = model.TransferCancelled
		transfer.UpdatedAt = time.Now()
		transfer.Errors = append(transfer.Errors, model.TransferError{Message: "应用退出，未完成任务已取消"})
		transfer.CurrentFiles = []model.TransferFile{}
	} else if transfer.CurrentFiles == nil {
		transfer.CurrentFiles = []model.TransferFile{}
	}
}
