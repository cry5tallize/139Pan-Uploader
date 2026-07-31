package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	yun139 "139Pan-Manager/internal/139"
	"139Pan-Manager/internal/model"

	"github.com/go-resty/resty/v2"
)

type CloudService struct {
	mu          sync.RWMutex
	configureMu sync.Mutex
	folderMu    sync.Mutex
	config      *ConfigService
	logger      *slog.Logger
	client      *yun139.Client
	generation  uint64
	connected   bool
	lastError   string
}

func NewCloudService(config *ConfigService, logger *slog.Logger) *CloudService {
	return &CloudService{config: config, logger: logger.With("组件", "cloud-service")}
}

func (s *CloudService) Configure(ctx context.Context, credentials model.Yun139Credentials, commit func(model.Yun139Credentials) error) error {
	s.configureMu.Lock()
	defer s.configureMu.Unlock()
	s.mu.RLock()
	generation := s.generation + 1
	s.mu.RUnlock()

	candidate, err := yun139.New(yun139.Options{
		RestyClient: strictRestyClient(),
		Logger:      s.logger,
		Credentials: toYunCredentials(credentials),
		OnCredentialsChanged: func(updated yun139.Credentials) {
			s.persistCallback(generation, updated)
		},
		OnRefreshError: func(refreshErr error) {
			s.refreshErrorCallback(generation, refreshErr)
		},
	})
	if err != nil {
		return mapCloudError(err)
	}
	initialized, err := candidate.Initialize(ctx)
	if err != nil {
		_ = candidate.Close()
		return mapCloudError(err)
	}
	updated := fromYunCredentials(initialized)
	s.mu.Lock()
	if err := commit(updated); err != nil {
		s.mu.Unlock()
		_ = candidate.Close()
		return err
	}
	old := s.client
	s.generation = generation
	s.client = candidate
	s.connected = true
	s.lastError = ""
	s.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return nil
}

func (s *CloudService) Status() model.Yun139Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	status := model.Yun139Status{Connected: s.connected, LastError: s.lastError}
	if s.client != nil {
		credentials := s.client.Credentials()
		status.Account = credentials.Account
		status.AuthorizationConfigured = credentials.Authorization != ""
		status.PasswordLoginConfigured = credentials.Username != "" && credentials.Password != "" && credentials.MailCookies != ""
		status.Configured = status.AuthorizationConfigured || status.PasswordLoginConfigured
	}
	return status
}

func (s *CloudService) Refresh(ctx context.Context) error {
	s.mu.RLock()
	if s.client == nil {
		s.mu.RUnlock()
		return NewError(CodeCloudUnavailable, "139 个人网盘尚未连接")
	}
	client := s.client
	generation := s.generation
	credentials, err := client.Refresh(ctx)
	if err != nil {
		s.mu.RUnlock()
		return mapCloudError(err)
	}
	if err := s.config.ReplaceCredentialsSystem(fromYunCredentials(credentials)); err != nil {
		s.mu.RUnlock()
		return err
	}
	s.mu.RUnlock()
	s.mu.Lock()
	if s.client == client && s.generation == generation {
		s.connected = true
		s.lastError = ""
	}
	s.mu.Unlock()
	return nil
}

func (s *CloudService) List(ctx context.Context, parentID, cursor string, pageSize int) (model.CloudList, error) {
	if strings.TrimSpace(parentID) == "" {
		parentID = "/"
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	if pageSize > 500 {
		pageSize = 500
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.client == nil {
		return model.CloudList{}, NewError(CodeCloudUnavailable, "139 个人网盘尚未连接")
	}
	result, err := s.client.List(ctx, yun139.ListRequest{Space: yun139.PersonalNew, ParentID: parentID, PageCursor: cursor, PageSize: pageSize})
	if err != nil {
		return model.CloudList{}, mapCloudError(err)
	}
	items := make([]model.CloudEntry, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, cloudEntry(item))
	}
	return model.CloudList{Items: items, NextCursor: result.NextPageCursor, Complete: result.Complete}, nil
}

func (s *CloudService) ListAll(ctx context.Context, parentID string) ([]model.CloudEntry, error) {
	if parentID == "" {
		parentID = "/"
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.client == nil {
		return nil, NewError(CodeCloudUnavailable, "139 个人网盘尚未连接")
	}
	items, err := s.client.ListAll(ctx, yun139.ListRequest{Space: yun139.PersonalNew, ParentID: parentID, PageSize: 200})
	if err != nil {
		return nil, mapCloudError(err)
	}
	result := make([]model.CloudEntry, 0, len(items))
	for _, item := range items {
		result = append(result, cloudEntry(item))
	}
	return result, nil
}

func (s *CloudService) CreateFolder(ctx context.Context, request model.CloudCreateFolderRequest) error {
	if err := validateCloudID(request.Parent.ID); err != nil {
		return err
	}
	name, err := cloudName(request.Name)
	if err != nil {
		return err
	}
	return s.withClient(func(client *yun139.Client) error {
		return client.CreateFolder(ctx, yun139.MutationRequest{Space: yun139.PersonalNew, Target: yun139.ObjectRef{ID: request.Parent.ID, IsDir: true}, Name: name})
	})
}

func (s *CloudService) Rename(ctx context.Context, request model.CloudRenameRequest) error {
	if err := validateCloudID(request.Source.ID); err != nil {
		return err
	}
	name, err := cloudName(request.Name)
	if err != nil {
		return err
	}
	return s.withClient(func(client *yun139.Client) error {
		return client.Rename(ctx, yun139.MutationRequest{Space: yun139.PersonalNew, Source: yun139.ObjectRef{ID: request.Source.ID, IsDir: request.Source.IsDir}, Name: name})
	})
}

func (s *CloudService) Move(ctx context.Context, request model.CloudTransferRequest) error {
	return s.cloudTransfer(ctx, request, false)
}

func (s *CloudService) Copy(ctx context.Context, request model.CloudTransferRequest) error {
	return s.cloudTransfer(ctx, request, true)
}

func (s *CloudService) Trash(ctx context.Context, request model.CloudDeleteRequest) error {
	return s.withClient(func(client *yun139.Client) error {
		for _, item := range request.Items {
			if err := validateCloudID(item.ID); err != nil {
				return err
			}
			if err := client.Trash(ctx, yun139.MutationRequest{Space: yun139.PersonalNew, Source: yun139.ObjectRef{ID: item.ID, IsDir: item.IsDir}}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *CloudService) Quota(ctx context.Context) (model.Quota, error) {
	var quota yun139.Quota
	err := s.withClient(func(client *yun139.Client) error {
		var err error
		quota, err = client.Quota(ctx)
		return err
	})
	if err != nil {
		return model.Quota{}, err
	}
	return model.Quota{TotalBytes: quota.TotalBytes, UsedBytes: quota.UsedBytes}, nil
}

func (s *CloudService) DownloadURL(ctx context.Context, reference model.CloudRef) (string, error) {
	if err := validateCloudID(reference.ID); err != nil {
		return "", err
	}
	var result string
	err := s.withClient(func(client *yun139.Client) error {
		var err error
		result, err = client.DownloadURL(ctx, yun139.LinkRequest{Space: yun139.PersonalNew, Object: yun139.ObjectRef{ID: reference.ID, IsDir: reference.IsDir}})
		return err
	})
	return result, err
}

func (s *CloudService) Upload(ctx context.Context, parentID, name, sha256 string, source yun139.UploadSource, progress func(int64, int64), sending func(int64, int64), transferred func(int64)) (yun139.UploadResult, error) {
	if err := validateCloudID(parentID); err != nil {
		return yun139.UploadResult{}, err
	}
	validatedName, err := cloudName(name)
	if err != nil {
		return yun139.UploadResult{}, err
	}
	var result yun139.UploadResult
	err = s.withClient(func(client *yun139.Client) error {
		var uploadErr error
		result, uploadErr = client.Upload(ctx, yun139.UploadRequest{
			Space: yun139.PersonalNew, Parent: yun139.ObjectRef{ID: parentID, IsDir: true}, Name: validatedName,
			SHA256: sha256, Source: source, Progress: progress, Sending: sending, Transferred: transferred,
		})
		return uploadErr
	})
	return result, err
}

func (s *CloudService) EnsureFolder(ctx context.Context, parentID, name string) (string, error) {
	s.folderMu.Lock()
	defer s.folderMu.Unlock()
	items, err := s.ListAll(ctx, parentID)
	if err != nil {
		return "", err
	}
	for _, item := range items {
		if item.Name == name {
			if !item.IsDir {
				return "", NewError(CodeConflict, "云端存在同名文件，无法创建目录")
			}
			return item.ID, nil
		}
	}
	if err := s.CreateFolder(ctx, model.CloudCreateFolderRequest{Parent: model.CloudRef{ID: parentID, IsDir: true}, Name: name}); err != nil {
		return "", err
	}
	items, err = s.ListAll(ctx, parentID)
	if err != nil {
		return "", err
	}
	for _, item := range items {
		if item.Name == name && item.IsDir {
			return item.ID, nil
		}
	}
	return "", NewError(CodeUpstream, "创建云端目录后未能解析目录 ID")
}

func (s *CloudService) Close() error {
	s.mu.Lock()
	client := s.client
	s.client = nil
	s.connected = false
	s.generation++
	s.mu.Unlock()
	if client == nil {
		return nil
	}
	if err := client.Close(); err != nil {
		return err
	}
	return s.config.ReplaceCredentialsSystem(fromYunCredentials(client.Credentials()))
}

func (s *CloudService) withClient(operation func(*yun139.Client) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.client == nil {
		return NewError(CodeCloudUnavailable, "139 个人网盘尚未连接")
	}
	if err := operation(s.client); err != nil {
		return mapCloudError(err)
	}
	return nil
}

func (s *CloudService) cloudTransfer(ctx context.Context, request model.CloudTransferRequest, copyObject bool) error {
	if err := validateCloudID(request.Source.ID); err != nil {
		return err
	}
	if err := validateCloudID(request.Target.ID); err != nil {
		return err
	}
	return s.withClient(func(client *yun139.Client) error {
		mutation := yun139.MutationRequest{
			Space:  yun139.PersonalNew,
			Source: yun139.ObjectRef{ID: request.Source.ID, IsDir: request.Source.IsDir},
			Target: yun139.ObjectRef{ID: request.Target.ID, IsDir: true},
		}
		if copyObject {
			return client.Copy(ctx, mutation)
		}
		return client.Move(ctx, mutation)
	})
}

func (s *CloudService) persistCallback(generation uint64, credentials yun139.Credentials) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	current := generation == s.generation && s.client != nil
	if !current {
		return
	}
	if err := s.config.ReplaceCredentialsSystem(fromYunCredentials(credentials)); err != nil {
		s.logger.Error("持久化自动刷新凭据失败", "错误", err)
	}
}

func (s *CloudService) refreshErrorCallback(generation uint64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation || s.client == nil {
		return
	}
	s.connected = false
	s.lastError = "Token 自动刷新失败"
	fields := []any{"错误类型", fmt.Sprintf("%T", err)}
	var apiError *yun139.APIError
	if errors.As(err, &apiError) {
		fields = append(fields, "状态码", apiError.StatusCode, "业务码", apiError.Code)
	}
	s.logger.Error("Token 自动刷新最终失败", fields...)
}

func strictRestyClient() *resty.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment, DialContext: dialer.DialContext, ForceAttemptHTTP2: true,
		MaxIdleConns: 512, MaxIdleConnsPerHost: 128, IdleConnTimeout: 120 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: time.Second, ReadBufferSize: 64 << 10, WriteBufferSize: 64 << 10,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, ClientSessionCache: tls.NewLRUClientSessionCache(128)},
	}
	return resty.NewWithClient(&http.Client{Transport: transport}).SetContentLength(true)
}

func validateCloudID(id string) error {
	if strings.TrimSpace(id) == "" {
		return NewError(CodeInvalid, "云端对象 ID 不能为空")
	}
	return nil
}

func cloudName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, `/\\`) || name == "." || name == ".." {
		return "", NewError(CodeInvalid, "云端文件名称无效")
	}
	return name, nil
}

func cloudEntry(item yun139.Item) model.CloudEntry {
	return model.CloudEntry{ID: item.ID, Name: item.Name, Size: item.Size, IsDir: item.IsDir, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt, ThumbnailURL: item.ThumbnailURL}
}

func toYunCredentials(credentials model.Yun139Credentials) yun139.Credentials {
	return yun139.Credentials{
		Authorization: credentials.Authorization, Account: credentials.Account, Username: credentials.Username,
		Password: credentials.Password, MailCookies: credentials.MailCookies, UserDomainID: credentials.UserDomainID,
	}
}

func fromYunCredentials(credentials yun139.Credentials) model.Yun139Credentials {
	return model.Yun139Credentials{
		Authorization: credentials.Authorization, Account: credentials.Account, Username: credentials.Username,
		Password: credentials.Password, MailCookies: credentials.MailCookies, UserDomainID: credentials.UserDomainID,
	}
}

func mapCloudError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, yun139.ErrInvalidCredentials) {
		return WrapError(CodeInvalidCredentials, "139 鉴权无效或已过期", err)
	}
	if errors.Is(err, yun139.ErrNotFound) {
		return WrapError(CodeNotFound, "云端对象不存在", err)
	}
	var apiError *yun139.APIError
	if errors.As(err, &apiError) {
		return &Error{Code: CodeUpstream, Message: fmt.Sprintf("139 服务请求失败（HTTP %d，业务码 %s）", apiError.StatusCode, apiError.Code), Err: err}
	}
	return WrapError(CodeUpstream, "139 服务请求失败", err)
}
