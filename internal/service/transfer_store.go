package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"139Pan-Manager/internal/model"
)

const transferStoreVersion = 1

type transferStoreFile struct {
	Version int              `json:"version"`
	Items   []model.Transfer `json:"items"`
}

type transferStore struct {
	path string
}

func newTransferStore(path string) (*transferStore, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve transfer store path: %w", err)
	}
	return &transferStore{path: absPath}, nil
}

func (s *transferStore) load() ([]model.Transfer, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read transfer store: %w", err)
	}
	var stored transferStoreFile
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&stored); err != nil {
		return nil, fmt.Errorf("decode transfer store: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode transfer store: trailing JSON data")
	}
	if stored.Version != transferStoreVersion {
		return nil, fmt.Errorf("unsupported transfer store version %d", stored.Version)
	}
	return stored.Items, nil
}

func (s *transferStore) save(items []model.Transfer) error {
	temporary, err := os.CreateTemp(filepath.Dir(s.path), ".transfers-*.tmp")
	if err != nil {
		return fmt.Errorf("create transfer store temporary file: %w", err)
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(transferStoreFile{Version: transferStoreVersion, Items: items}); err != nil {
		temporary.Close()
		return fmt.Errorf("write transfer store: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return fmt.Errorf("sync transfer store: %w", err)
	}
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return fmt.Errorf("set transfer store permissions: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close transfer store temporary file: %w", err)
	}
	if err := replaceFile(temporaryName, s.path); err != nil {
		return fmt.Errorf("replace transfer store: %w", err)
	}
	return nil
}
