package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"139Pan-Manager/internal/model"
)

type ConfigService struct {
	mu     sync.RWMutex
	path   string
	config *model.Config
	leases map[string]int
}

func NewConfigService(path string) (*ConfigService, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	service := &ConfigService{path: absPath, leases: make(map[string]int)}
	data, err := os.ReadFile(absPath)
	if errors.Is(err, os.ErrNotExist) {
		return service, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var config model.Config
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode config: trailing JSON data")
	}
	if err := validateConfig(&config); err != nil {
		return nil, err
	}
	service.config = cloneConfig(config)
	return service, nil
}

func (s *ConfigService) Path() string { return s.path }

func (s *ConfigService) Initialized() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config != nil
}

func (s *ConfigService) Snapshot() (model.Config, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.config == nil {
		return model.Config{}, NewError(CodeNotInitialized, "应用尚未初始化")
	}
	return *cloneConfig(*s.config), nil
}

func (s *ConfigService) Bootstrap(config model.Config) (model.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config != nil {
		return model.Config{}, NewError(CodeAlreadyInitialized, "应用已经初始化")
	}
	config.Version = model.ConfigVersion
	config.Revision = 1
	if config.Upload.MaxConcurrentFiles == 0 {
		config.Upload.MaxConcurrentFiles = model.DefaultUploadLimit
	}
	if err := normalizeAndValidateRoots(config.LocalRoots, true); err != nil {
		return model.Config{}, err
	}
	if err := validateConfig(&config); err != nil {
		return model.Config{}, err
	}
	if err := s.persistLocked(config); err != nil {
		return model.Config{}, err
	}
	s.config = cloneConfig(config)
	return *cloneConfig(config), nil
}

func (s *ConfigService) ValidateBootstrap(config model.Config) error {
	config.Version = model.ConfigVersion
	if config.Upload.MaxConcurrentFiles == 0 {
		config.Upload.MaxConcurrentFiles = model.DefaultUploadLimit
	}
	if len(config.LocalRoots) == 0 {
		return NewError(CodeInvalid, "初始化时至少需要配置一个本地目录")
	}
	if err := normalizeAndValidateRoots(config.LocalRoots, true); err != nil {
		return err
	}
	return validateConfig(&config)
}

func (s *ConfigService) UpdateUploadLimit(revision uint64, limit int) (model.Config, error) {
	return s.mutate(revision, func(config *model.Config) error {
		if limit < model.MinimumUploadLimit || limit > model.MaximumUploadLimit {
			return NewError(CodeInvalid, "同时上传文件数必须在 1 到 8 之间")
		}
		config.Upload.MaxConcurrentFiles = limit
		return nil
	})
}

func (s *ConfigService) ReplaceCredentials(revision uint64, credentials model.Yun139Credentials) (model.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config == nil {
		return model.Config{}, NewError(CodeNotInitialized, "应用尚未初始化")
	}
	if revision != s.config.Revision {
		return model.Config{}, NewError(CodeConflict, "设置已被其他操作修改，请刷新后重试")
	}
	if s.config.Yun139 == credentials {
		return *cloneConfig(*s.config), nil
	}
	next := cloneConfig(*s.config)
	next.Yun139 = credentials
	next.Revision++
	if err := s.persistLocked(*next); err != nil {
		return model.Config{}, err
	}
	s.config = next
	return *cloneConfig(*next), nil
}

func (s *ConfigService) ReplaceCredentialsSystem(credentials model.Yun139Credentials) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config == nil {
		return NewError(CodeNotInitialized, "应用尚未初始化")
	}
	if s.config.Yun139 == credentials {
		return nil
	}
	next := cloneConfig(*s.config)
	next.Yun139 = credentials
	next.Revision++
	if err := s.persistLocked(*next); err != nil {
		return err
	}
	s.config = next
	return nil
}

func (s *ConfigService) AddRoot(revision uint64, root model.LocalRoot) (model.Config, error) {
	return s.mutate(revision, func(config *model.Config) error {
		if root.ID == "" {
			root.ID = newID()
		}
		roots := append(append([]model.LocalRoot(nil), config.LocalRoots...), root)
		if err := normalizeAndValidateRoots(roots, true); err != nil {
			return err
		}
		config.LocalRoots = roots
		return nil
	})
}

func (s *ConfigService) UpdateRoot(revision uint64, id string, updated model.LocalRoot) (model.Config, error) {
	return s.mutate(revision, func(config *model.Config) error {
		index := rootIndex(config.LocalRoots, id)
		if index < 0 {
			return NewError(CodeNotFound, "本地目录不存在")
		}
		current := config.LocalRoots[index]
		if s.leases[id] > 0 && (updated.Path != current.Path || updated.Mode != current.Mode) {
			return NewError(CodeConflict, "本地目录正在被上传任务使用")
		}
		updated.ID = current.ID
		config.LocalRoots[index] = updated
		return normalizeAndValidateRoots(config.LocalRoots, true)
	})
}

func (s *ConfigService) RemoveRoot(revision uint64, id string) (model.Config, error) {
	return s.mutate(revision, func(config *model.Config) error {
		index := rootIndex(config.LocalRoots, id)
		if index < 0 {
			return NewError(CodeNotFound, "本地目录不存在")
		}
		if s.leases[id] > 0 {
			return NewError(CodeConflict, "本地目录正在被上传任务使用")
		}
		config.LocalRoots = append(config.LocalRoots[:index], config.LocalRoots[index+1:]...)
		return nil
	})
}

func (s *ConfigService) AcquireRoots(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config == nil {
		return NewError(CodeNotInitialized, "应用尚未初始化")
	}
	for _, id := range ids {
		if rootIndex(s.config.LocalRoots, id) < 0 {
			return NewError(CodeNotFound, "本地目录不存在")
		}
	}
	for _, id := range ids {
		s.leases[id]++
	}
	return nil
}

func (s *ConfigService) ReleaseRoots(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if s.leases[id] <= 1 {
			delete(s.leases, id)
		} else {
			s.leases[id]--
		}
	}
}

func (s *ConfigService) mutate(revision uint64, operation func(*model.Config) error) (model.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config == nil {
		return model.Config{}, NewError(CodeNotInitialized, "应用尚未初始化")
	}
	if revision != s.config.Revision {
		return model.Config{}, NewError(CodeConflict, "设置已被其他操作修改，请刷新后重试")
	}
	next := cloneConfig(*s.config)
	if err := operation(next); err != nil {
		return model.Config{}, err
	}
	next.Revision++
	if err := validateConfig(next); err != nil {
		return model.Config{}, err
	}
	if err := s.persistLocked(*next); err != nil {
		return model.Config{}, err
	}
	s.config = next
	return *cloneConfig(*next), nil
}

func (s *ConfigService) persistLocked(config model.Config) error {
	directory := filepath.Dir(s.path)
	temporary, err := os.CreateTemp(directory, ".config-*.tmp")
	if err != nil {
		return WrapError(CodeUpstream, "创建配置临时文件失败", err)
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(config); err != nil {
		temporary.Close()
		return WrapError(CodeUpstream, "写入配置失败", err)
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return WrapError(CodeUpstream, "同步配置失败", err)
	}
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return WrapError(CodeUpstream, "设置配置权限失败", err)
	}
	if err := temporary.Close(); err != nil {
		return WrapError(CodeUpstream, "关闭配置临时文件失败", err)
	}
	if err := replaceFile(temporaryName, s.path); err != nil {
		return WrapError(CodeUpstream, "替换配置文件失败", err)
	}
	return nil
}

func validateConfig(config *model.Config) error {
	if config.Version != model.ConfigVersion {
		return NewError(CodeInvalid, "不支持的配置文件版本")
	}
	if config.Upload.MaxConcurrentFiles < model.MinimumUploadLimit || config.Upload.MaxConcurrentFiles > model.MaximumUploadLimit {
		return NewError(CodeInvalid, "同时上传文件数必须在 1 到 8 之间")
	}
	return normalizeAndValidateRoots(config.LocalRoots, false)
}

func normalizeAndValidateRoots(roots []model.LocalRoot, requireAccessible bool) error {
	for index := range roots {
		root := &roots[index]
		root.Name = strings.TrimSpace(root.Name)
		if root.Name == "" {
			return NewError(CodeInvalid, "本地目录名称不能为空")
		}
		if root.Mode != model.RootModeReadOnly && root.Mode != model.RootModeReadWrite {
			return NewError(CodeInvalid, "本地目录权限必须是 read-only 或 read-write")
		}
		absolute, err := filepath.Abs(strings.TrimSpace(root.Path))
		if err != nil {
			return WrapError(CodeInvalid, "本地目录路径无效", err)
		}
		root.Path = filepath.Clean(absolute)
		if requireAccessible {
			info, err := os.Stat(root.Path)
			if err != nil {
				return WrapError(CodeInvalid, "本地目录不可访问", err)
			}
			if !info.IsDir() {
				return NewError(CodeInvalid, "本地目录路径不是目录")
			}
		}
		if root.ID == "" {
			root.ID = newID()
		}
		for previous := 0; previous < index; previous++ {
			if roots[previous].ID == root.ID {
				return NewError(CodeConflict, "本地目录 ID 重复")
			}
			if pathsOverlap(roots[previous].Path, root.Path) {
				return NewError(CodeConflict, "不允许配置重复或互相嵌套的本地目录")
			}
		}
	}
	return nil
}

func pathsOverlap(left, right string) bool {
	if runtime.GOOS == "windows" {
		left, right = strings.ToLower(left), strings.ToLower(right)
	}
	if left == right {
		return true
	}
	separator := string(filepath.Separator)
	return strings.HasPrefix(left+separator, right+separator) || strings.HasPrefix(right+separator, left+separator)
}

func rootIndex(roots []model.LocalRoot, id string) int {
	for index := range roots {
		if roots[index].ID == id {
			return index
		}
	}
	return -1
}

func cloneConfig(config model.Config) *model.Config {
	clone := config
	clone.LocalRoots = append([]model.LocalRoot(nil), config.LocalRoots...)
	return &clone
}

func newID() string {
	buffer := make([]byte, 12)
	if _, err := rand.Read(buffer); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buffer)
}
