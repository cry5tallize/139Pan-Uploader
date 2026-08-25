package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"139Pan-Manager/internal/model"
	"golang.org/x/crypto/argon2"
)

type shareCloud interface {
	ListAll(context.Context, string) ([]model.CloudEntry, error)
	DownloadURL(context.Context, model.CloudRef) (string, error)
}

type shareTicket struct {
	ShareID   string
	ExpiresAt time.Time
}

const maxShareObjects = 500

type ShareService struct {
	db      *sql.DB
	cloud   shareCloud
	key     []byte
	mu      sync.RWMutex
	tickets map[string]shareTicket
	now     func() time.Time
}

func NewShareService(database *Database, cloud shareCloud) *ShareService {
	key, _ := randomBytes(32)
	return NewShareServiceWithKey(database, cloud, key)
}

func NewShareServiceWithKey(database *Database, cloud shareCloud, key []byte) *ShareService {
	return &ShareService{db: database.SQL(), cloud: cloud, key: append([]byte(nil), key...), tickets: make(map[string]shareTicket), now: time.Now}
}

// LoadShareKey 使用独立的 0600 文件保存分享密码加密密钥，避免明文密码进入数据库。
func LoadShareKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if err == nil {
		if len(key) != 32 {
			return nil, errors.New("share key has invalid length")
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read share key: %w", err)
	}
	key, err = randomBytes(32)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".share-key-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("create share key temporary file: %w", err)
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return nil, fmt.Errorf("set share key permissions: %w", err)
	}
	if _, err := temporary.Write(key); err != nil {
		_ = temporary.Close()
		return nil, fmt.Errorf("write share key: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return nil, fmt.Errorf("sync share key: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return nil, fmt.Errorf("close share key: %w", err)
	}
	if err := replaceFile(temporaryName, path); err != nil {
		return nil, fmt.Errorf("persist share key: %w", err)
	}
	persisted, err := os.ReadFile(path)
	if err != nil || len(persisted) != len(key) {
		if err == nil {
			err = errors.New("persisted share key has invalid length")
		}
		return nil, fmt.Errorf("verify share key: %w", err)
	}
	return persisted, nil
}

func (s *ShareService) Create(request model.CreateShareRequest) (model.ShareView, error) {
	title := strings.TrimSpace(request.Title)
	if title == "" {
		return model.ShareView{}, NewError(CodeInvalid, "分享标题不能为空")
	}
	objects, err := normalizeShareObjects(request, title)
	if err != nil {
		return model.ShareView{}, err
	}
	expiresAt, err := parseShareTime(request.ExpiresAt)
	if err != nil {
		return model.ShareView{}, err
	}
	first := objects[0]
	plainToken, tokenHash, err := randomSecret(32)
	if err != nil {
		return model.ShareView{}, err
	}
	passwordHash, err := hashSharePassword(request.Password)
	if err != nil {
		return model.ShareView{}, err
	}
	passwordCiphertext, err := encryptSharePassword(request.Password, s.key)
	if err != nil {
		return model.ShareView{}, err
	}
	now := s.now().UTC()
	id, _, err := randomSecret(16)
	if err != nil {
		return model.ShareView{}, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.ShareView{}, WrapError(CodeUpstream, "保存分享失败", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`INSERT INTO shares
		(id, token_hash, title, object_id, object_name, object_is_dir, object_size,
		 password_hash, password_ciphertext, expires_at, enabled, created_at, updated_at, token)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`, id, tokenHash, title, first.ID,
		first.Name, first.IsDir, first.Size, nullableBytes(passwordHash), passwordCiphertext, nullableTime(expiresAt),
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), plainToken)
	if err != nil {
		return model.ShareView{}, WrapError(CodeUpstream, "保存分享失败", err)
	}
	for position, object := range objects {
		if _, err := tx.Exec(`INSERT INTO share_items
			(share_id, position, object_id, object_name, object_is_dir, object_size)
			VALUES (?, ?, ?, ?, ?, ?)`, id, position, object.ID, object.Name, object.IsDir, object.Size); err != nil {
			return model.ShareView{}, WrapError(CodeUpstream, "保存分享对象失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return model.ShareView{}, WrapError(CodeUpstream, "保存分享失败", err)
	}
	share, err := s.getByID(id)
	if err != nil {
		return model.ShareView{}, err
	}
	return model.ShareView{Share: share, URL: "/s/" + plainToken}, nil
}

func (s *ShareService) List() ([]model.Share, error) {
	rows, err := s.db.Query(`SELECT id, token, title, object_name, object_id, object_is_dir, object_size,
		password_hash, expires_at, enabled, access_count, last_access_at, created_at, updated_at
		FROM shares ORDER BY created_at DESC`)
	if err != nil {
		return nil, WrapError(CodeUpstream, "读取分享列表失败", err)
	}
	defer rows.Close()
	result := make([]model.Share, 0)
	for rows.Next() {
		share, err := scanShare(rows)
		if err != nil {
			return nil, err
		}
		share.URL = ""
		if share.Token != "" {
			share.URL = "/s/" + share.Token
		}
		result = append(result, share)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range result {
		if err := s.populateObjects(&result[index]); err != nil {
			return nil, err
		}
		if err := s.populatePassword(&result[index]); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *ShareService) Update(id string, request model.UpdateShareRequest) (model.Share, error) {
	if strings.TrimSpace(request.Title) == "" {
		return model.Share{}, NewError(CodeInvalid, "分享标题不能为空")
	}
	current, err := s.getByID(id)
	if err != nil {
		return model.Share{}, err
	}
	expiresAt, err := parseShareTime(request.ExpiresAt)
	if err != nil {
		return model.Share{}, err
	}
	if request.ExpiresAt == nil {
		expiresAt = current.ExpiresAt
	}
	var passwordValue any
	if request.Password == nil {
		var stored []byte
		if err := s.db.QueryRow("SELECT password_hash FROM shares WHERE id = ?", id).Scan(&stored); err != nil {
			return model.Share{}, WrapError(CodeUpstream, "读取分享密码失败", err)
		}
		passwordValue = nullableBytes(stored)
	} else {
		passwordHash, hashErr := hashSharePassword(*request.Password)
		if hashErr != nil {
			return model.Share{}, hashErr
		}
		passwordValue = nullableBytes(passwordHash)
	}
	passwordCiphertext := any(nil)
	if request.Password == nil {
		var storedCiphertext []byte
		if err := s.db.QueryRow("SELECT password_ciphertext FROM shares WHERE id = ?", id).Scan(&storedCiphertext); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return model.Share{}, err
		}
		passwordCiphertext = nullableBytes(storedCiphertext)
	} else {
		ciphertext, cipherErr := encryptSharePassword(*request.Password, s.key)
		if cipherErr != nil {
			return model.Share{}, cipherErr
		}
		passwordCiphertext = ciphertext
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.Exec(`UPDATE shares SET title = ?, password_hash = ?, password_ciphertext = ?, expires_at = ?,
		enabled = COALESCE(?, enabled), updated_at = ? WHERE id = ?`, request.Title,
		passwordValue, passwordCiphertext, nullableTime(expiresAt), nullableBool(request.Enabled), now, id)
	if err != nil {
		return model.Share{}, WrapError(CodeUpstream, "更新分享失败", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return model.Share{}, NewError(CodeNotFound, "分享不存在")
	}
	return s.getByID(id)
}

func (s *ShareService) Delete(id string) error {
	result, err := s.db.Exec("DELETE FROM shares WHERE id = ?", id)
	if err != nil {
		return WrapError(CodeUpstream, "删除分享失败", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return NewError(CodeNotFound, "分享不存在")
	}
	return nil
}

func (s *ShareService) RotateToken(id string) (model.ShareView, error) {
	plainToken, tokenHash, err := randomSecret(32)
	if err != nil {
		return model.ShareView{}, err
	}
	result, err := s.db.Exec("UPDATE shares SET token_hash = ?, token = ?, updated_at = ? WHERE id = ?", tokenHash, plainToken, s.now().UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return model.ShareView{}, WrapError(CodeUpstream, "更新分享链接失败", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return model.ShareView{}, NewError(CodeNotFound, "分享不存在")
	}
	share, err := s.getByID(id)
	return model.ShareView{Share: share, URL: "/s/" + plainToken}, err
}

func (s *ShareService) Resolve(token string) (model.Share, error) {
	hash := sha256.Sum256([]byte(token))
	share, err := s.getByToken(hash[:])
	if err != nil || !share.Enabled || (share.ExpiresAt != nil && !share.ExpiresAt.After(s.now())) {
		return model.Share{}, NewError(CodeNotFound, "分享不存在或已失效")
	}
	return share, nil
}

func (s *ShareService) Unlock(token, password string) (model.ShareUnlockResponse, error) {
	share, err := s.Resolve(token)
	if err != nil {
		return model.ShareUnlockResponse{}, err
	}
	if !share.HasPassword {
		return model.ShareUnlockResponse{}, NewError(CodeInvalid, "该分享不需要密码")
	}
	var stored []byte
	if err := s.db.QueryRow("SELECT password_hash FROM shares WHERE id = ?", share.ID).Scan(&stored); err != nil {
		return model.ShareUnlockResponse{}, NewError(CodeForbidden, "分享密码错误")
	}
	if !verifySharePassword(password, stored) {
		return model.ShareUnlockResponse{}, NewError(CodeForbidden, "分享密码错误")
	}
	ticket, _, err := randomSecret(32)
	if err != nil {
		return model.ShareUnlockResponse{}, err
	}
	expiresAt := s.now().Add(2 * time.Hour)
	s.mu.Lock()
	s.tickets[ticket] = shareTicket{ShareID: share.ID, ExpiresAt: expiresAt}
	s.mu.Unlock()
	return model.ShareUnlockResponse{Ticket: ticket, ExpiresAt: expiresAt}, nil
}

func (s *ShareService) Authorize(token, ticket string) (model.Share, error) {
	share, err := s.Resolve(token)
	if err != nil {
		return model.Share{}, err
	}
	if !share.HasPassword {
		return share, nil
	}
	s.mu.RLock()
	stored, ok := s.tickets[ticket]
	s.mu.RUnlock()
	if !ok || stored.ShareID != share.ID || !stored.ExpiresAt.After(s.now()) {
		return model.Share{}, NewError(CodeForbidden, "需要先解锁分享")
	}
	return share, nil
}

func (s *ShareService) MarkAccessed(id string) {
	_, _ = s.db.Exec("UPDATE shares SET access_count = access_count + 1, last_access_at = ? WHERE id = ?", s.now().UTC().Format(time.RFC3339Nano), id)
}

func (s *ShareService) PublicInfo(token string) (model.PublicShare, error) {
	share, err := s.Resolve(token)
	if err != nil {
		return model.PublicShare{}, err
	}
	return publicShare(share), nil
}

func (s *ShareService) ListPublicEntries(token, ticket, requestedPath string) (model.PublicShareList, error) {
	share, err := s.Authorize(token, ticket)
	if err != nil {
		return model.PublicShareList{}, err
	}
	cleaned, err := sharePath(requestedPath)
	if err != nil {
		return model.PublicShareList{}, err
	}
	if len(share.Objects) > 1 {
		if cleaned == "" {
			items := make([]model.PublicShareEntry, 0, len(share.Objects))
			for _, object := range share.Objects {
				items = append(items, model.PublicShareEntry{ID: object.ID, Name: object.Name, Path: object.Name, Size: object.Size, IsDir: object.IsDir})
			}
			return model.PublicShareList{Share: publicShare(share), Items: items}, nil
		}
		resolved, resolveErr := s.resolvePath(share, cleaned)
		if resolveErr != nil {
			return model.PublicShareList{}, resolveErr
		}
		if !resolved.IsDir {
			return model.PublicShareList{}, NewError(CodeNotFound, "分享目录不存在")
		}
		return s.listPublicDirectory(share, cleaned, resolved.ID)
	}
	if !share.ObjectIsDir {
		if cleaned != "" {
			return model.PublicShareList{}, NewError(CodeNotFound, "分享对象不存在")
		}
		return model.PublicShareList{
			Share: publicShare(share),
			Items: []model.PublicShareEntry{{ID: share.ObjectID, Name: share.ObjectName, Size: share.ObjectSize, Path: share.ObjectName}},
		}, nil
	}
	parentID := share.ObjectID
	if cleaned != "" {
		resolved, resolveErr := s.resolvePath(share, cleaned)
		if resolveErr != nil {
			return model.PublicShareList{}, resolveErr
		}
		if !resolved.IsDir {
			return model.PublicShareList{}, NewError(CodeNotFound, "分享目录不存在")
		}
		parentID = resolved.ID
	}
	return s.listPublicDirectory(share, cleaned, parentID)
}

func (s *ShareService) listPublicDirectory(share model.Share, cleaned, parentID string) (model.PublicShareList, error) {
	items, err := s.cloud.ListAll(context.Background(), parentID)
	if err != nil {
		return model.PublicShareList{}, err
	}
	result := model.PublicShareList{Share: publicShare(share), Path: cleaned, Items: make([]model.PublicShareEntry, 0, len(items))}
	for _, item := range items {
		result.Items = append(result.Items, model.PublicShareEntry{ID: item.ID, Name: item.Name, Path: joinSharePath(cleaned, item.Name), Size: item.Size, IsDir: item.IsDir, UpdatedAt: item.UpdatedAt})
	}
	return result, nil
}

func (s *ShareService) PublicDownload(token, ticket, requestedPath string) (string, model.Share, error) {
	share, err := s.Authorize(token, ticket)
	if err != nil {
		return "", model.Share{}, err
	}
	cleaned, err := sharePath(requestedPath)
	if err != nil {
		return "", model.Share{}, err
	}
	resolved, err := s.resolvePath(share, cleaned)
	if err != nil {
		return "", model.Share{}, err
	}
	if resolved.IsDir {
		return "", model.Share{}, NewError(CodeInvalid, "目录不能下载")
	}
	url, err := s.cloud.DownloadURL(context.Background(), model.CloudRef{ID: resolved.ID, IsDir: false})
	if err != nil {
		return "", model.Share{}, err
	}
	s.MarkAccessed(share.ID)
	return url, share, nil
}

func (s *ShareService) resolvePath(share model.Share, requestedPath string) (model.CloudEntry, error) {
	if len(share.Objects) > 1 {
		segments := strings.Split(requestedPath, "/")
		if requestedPath == "" || len(segments) == 0 {
			return model.CloudEntry{}, NewError(CodeNotFound, "分享对象不存在")
		}
		var current model.CloudEntry
		found := false
		for _, object := range share.Objects {
			if object.Name == segments[0] {
				current = model.CloudEntry{ID: object.ID, Name: object.Name, Size: object.Size, IsDir: object.IsDir}
				found = true
				break
			}
		}
		if !found {
			return model.CloudEntry{}, NewError(CodeNotFound, "分享对象不存在")
		}
		return s.resolveObjectSegments(current, segments[1:])
	}
	if requestedPath == "" {
		return model.CloudEntry{ID: share.ObjectID, Name: share.ObjectName, Size: share.ObjectSize, IsDir: share.ObjectIsDir}, nil
	}
	current := model.CloudEntry{ID: share.ObjectID, Name: share.ObjectName, Size: share.ObjectSize, IsDir: share.ObjectIsDir}
	return s.resolveObjectSegments(current, strings.Split(requestedPath, "/"))
}

func (s *ShareService) resolveObjectSegments(current model.CloudEntry, segments []string) (model.CloudEntry, error) {
	for _, segment := range segments {
		if !current.IsDir {
			return model.CloudEntry{}, NewError(CodeNotFound, "分享对象不存在")
		}
		items, err := s.cloud.ListAll(context.Background(), current.ID)
		if err != nil {
			return model.CloudEntry{}, err
		}
		found := false
		for _, item := range items {
			if item.Name == segment {
				current, found = item, true
				break
			}
		}
		if !found {
			return model.CloudEntry{}, NewError(CodeNotFound, "分享对象不存在")
		}
	}
	return current, nil
}

func publicShare(share model.Share) model.PublicShare {
	return model.PublicShare{Title: share.Title, ObjectName: share.ObjectName, IsDir: share.ObjectIsDir, Size: share.ObjectSize, HasPassword: share.HasPassword, ExpiresAt: share.ExpiresAt, IsCollection: len(share.Objects) > 1, ObjectCount: len(share.Objects)}
}

func sharePath(value string) (string, error) {
	value = strings.Trim(value, "/")
	if value == "" {
		return "", nil
	}
	if strings.Contains(value, `\`) {
		return "", NewError(CodeInvalid, "分享路径无效")
	}
	for _, segment := range strings.Split(value, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", NewError(CodeInvalid, "分享路径无效")
		}
	}
	cleaned := path.Clean("/" + value)
	if cleaned == "/" || strings.HasPrefix(cleaned, "/../") || cleaned == "/.." {
		return "", NewError(CodeInvalid, "分享路径无效")
	}
	return strings.TrimPrefix(cleaned, "/"), nil
}

func joinSharePath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

func (s *ShareService) getByID(id string) (model.Share, error) {
	row := s.db.QueryRow(`SELECT id, token, title, object_name, object_id, object_is_dir, object_size,
		password_hash, expires_at, enabled, access_count, last_access_at, created_at, updated_at
		FROM shares WHERE id = ?`, id)
	share, err := scanShare(row)
	if err != nil {
		return model.Share{}, err
	}
	if err := s.populatePassword(&share); err != nil {
		return model.Share{}, err
	}
	if err := s.populateObjects(&share); err != nil {
		return model.Share{}, err
	}
	return share, nil
}

func (s *ShareService) getByToken(hash []byte) (model.Share, error) {
	row := s.db.QueryRow(`SELECT id, token, title, object_name, object_id, object_is_dir, object_size,
		password_hash, expires_at, enabled, access_count, last_access_at, created_at, updated_at
		FROM shares WHERE token_hash = ?`, hash)
	share, err := scanShare(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Share{}, NewError(CodeNotFound, "分享不存在")
	}
	if err != nil {
		return model.Share{}, err
	}
	if err := s.populateObjects(&share); err != nil {
		return model.Share{}, err
	}
	return share, nil
}

func (s *ShareService) populateObjects(share *model.Share) error {
	rows, err := s.db.Query(`SELECT object_id, object_name, object_is_dir, object_size
		FROM share_items WHERE share_id = ? ORDER BY position`, share.ID)
	if err != nil {
		return WrapError(CodeUpstream, "读取分享对象失败", err)
	}
	defer rows.Close()
	share.Objects = make([]model.ShareObject, 0)
	for rows.Next() {
		var object model.ShareObject
		if err := rows.Scan(&object.ID, &object.Name, &object.IsDir, &object.Size); err != nil {
			return WrapError(CodeUpstream, "读取分享对象失败", err)
		}
		share.Objects = append(share.Objects, object)
	}
	return rows.Err()
}

func normalizeShareObjects(request model.CreateShareRequest, title string) ([]model.ShareObject, error) {
	inputs := request.Objects
	if len(inputs) == 0 && request.Object != nil && strings.TrimSpace(request.Object.ID) != "" {
		inputs = []model.CreateShareObject{{Object: *request.Object, ObjectName: request.ObjectName, ObjectSize: request.ObjectSize}}
	}
	if len(inputs) == 0 {
		return nil, NewError(CodeInvalid, "分享对象不能为空")
	}
	if len(inputs) > maxShareObjects {
		return nil, NewError(CodeInvalid, "单个分享最多包含 500 个对象")
	}
	objects := make([]model.ShareObject, 0, len(inputs))
	ids := make(map[string]struct{}, len(inputs))
	names := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		id := strings.TrimSpace(input.Object.ID)
		if id == "" {
			return nil, NewError(CodeInvalid, "分享对象不能为空")
		}
		name := strings.TrimSpace(input.ObjectName)
		if name == "" && len(inputs) == 1 {
			name = title
		}
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\\`) {
			return nil, NewError(CodeInvalid, "分享对象名称无效")
		}
		if input.ObjectSize < 0 {
			return nil, NewError(CodeInvalid, "分享对象大小无效")
		}
		if _, exists := ids[id]; exists {
			return nil, NewError(CodeInvalid, "分享对象不能重复")
		}
		if _, exists := names[name]; exists {
			return nil, NewError(CodeInvalid, "分享对象名称不能重复")
		}
		ids[id], names[name] = struct{}{}, struct{}{}
		objects = append(objects, model.ShareObject{ID: id, Name: name, IsDir: input.Object.IsDir, Size: input.ObjectSize})
	}
	return objects, nil
}

func (s *ShareService) populatePassword(share *model.Share) error {
	var ciphertext []byte
	if err := s.db.QueryRow("SELECT password_ciphertext FROM shares WHERE id = ?", share.ID).Scan(&ciphertext); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return WrapError(CodeUpstream, "读取分享密码失败", err)
	}
	if len(ciphertext) == 0 {
		return nil
	}
	password, err := decryptSharePassword(ciphertext, s.key)
	if err != nil {
		return WrapError(CodeUpstream, "解密分享密码失败", err)
	}
	share.Password = password
	return nil
}

type rowScanner interface{ Scan(...any) error }

func scanShare(row rowScanner) (model.Share, error) {
	var share model.Share
	var passwordHash []byte
	var expiresAt, lastAccessAt, createdAt, updatedAt sql.NullString
	if err := row.Scan(&share.ID, &share.Token, &share.Title, &share.ObjectName, &share.ObjectID, &share.ObjectIsDir,
		&share.ObjectSize, &passwordHash, &expiresAt, &share.Enabled, &share.AccessCount,
		&lastAccessAt, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Share{}, NewError(CodeNotFound, "分享不存在")
		}
		return model.Share{}, WrapError(CodeUpstream, "读取分享失败", err)
	}
	share.HasPassword = len(passwordHash) > 0
	var err error
	share.ExpiresAt, err = parseNullableTime(expiresAt)
	if err != nil {
		return model.Share{}, err
	}
	share.LastAccessAt, err = parseNullableTime(lastAccessAt)
	if err != nil {
		return model.Share{}, err
	}
	share.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt.String)
	if err != nil {
		return model.Share{}, err
	}
	share.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt.String)
	return share, err
}

func randomSecret(size int) (string, []byte, error) {
	secret := make([]byte, size)
	if _, err := rand.Read(secret); err != nil {
		return "", nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(secret)
	hash := sha256.Sum256([]byte(encoded))
	return encoded, hash[:], nil
}

func randomBytes(size int) ([]byte, error) {
	value := make([]byte, size)
	_, err := rand.Read(value)
	return value, err
}

func encryptSharePassword(password string, key []byte) ([]byte, error) {
	if password == "" {
		return nil, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce, err := randomBytes(gcm.NonceSize())
	if err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, []byte(password), nil)...), nil
}

func decryptSharePassword(value, key []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(value) < gcm.NonceSize() {
		return "", errors.New("encrypted share password is truncated")
	}
	plain, err := gcm.Open(nil, value[:gcm.NonceSize()], value[gcm.NonceSize():], nil)
	return string(plain), err
}

func hashSharePassword(password string) ([]byte, error) {
	if strings.TrimSpace(password) == "" {
		return nil, nil
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	hash := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return append(salt, hash...), nil
}

func verifySharePassword(password string, stored []byte) bool {
	if len(stored) != 48 {
		return false
	}
	expected := argon2.IDKey([]byte(password), stored[:16], 1, 64*1024, 4, 32)
	return hmac.Equal(expected, stored[16:])
}

func parseShareTime(value *string) (*time.Time, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return nil, NewError(CodeInvalid, "过期时间格式必须是 RFC3339")
	}
	if !parsed.After(time.Now()) {
		return nil, NewError(CodeInvalid, "过期时间必须晚于当前时间")
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func parseNullableTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid || value.String == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value.String)
	return &parsed, err
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}
func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC().Format(time.RFC3339Nano)
}
func nullableBool(value *bool) any {
	if value == nil {
		return nil
	}
	if *value {
		return 1
	}
	return 0
}

var _ shareCloud = (*CloudService)(nil)
