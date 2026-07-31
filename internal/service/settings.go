package service

import (
	"context"

	"139Pan-Manager/internal/model"
)

type SettingsService struct {
	config        *ConfigService
	local         *LocalService
	cloud         *CloudService
	onUploadLimit func(int)
}

func NewSettingsService(config *ConfigService, local *LocalService, cloud *CloudService) *SettingsService {
	return &SettingsService{config: config, local: local, cloud: cloud}
}

func (s *SettingsService) SetUploadLimitListener(listener func(int)) {
	s.onUploadLimit = listener
}

func (s *SettingsService) InitializeCloud(ctx context.Context) error {
	config, err := s.config.Snapshot()
	if err != nil {
		return err
	}
	if !config.Yun139.Configured() {
		return nil
	}
	return s.cloud.Configure(ctx, config.Yun139, func(credentials model.Yun139Credentials) error {
		_, err := s.config.ReplaceCredentials(config.Revision, credentials)
		return err
	})
}

func (s *SettingsService) Bootstrap(ctx context.Context, request model.BootstrapRequest) (model.SettingsView, error) {
	config := model.Config{
		Version: model.ConfigVersion, LocalRoots: request.LocalRoots, Upload: request.Upload, Yun139: request.Yun139,
	}
	if config.Upload.MaxConcurrentFiles == 0 {
		config.Upload.MaxConcurrentFiles = model.DefaultUploadLimit
	}
	if err := s.config.ValidateBootstrap(config); err != nil {
		return model.SettingsView{}, err
	}
	if request.Yun139.Configured() {
		err := s.cloud.Configure(ctx, request.Yun139, func(credentials model.Yun139Credentials) error {
			config.Yun139 = credentials
			_, err := s.config.Bootstrap(config)
			return err
		})
		if err != nil {
			return model.SettingsView{}, err
		}
	} else if !request.Yun139.Empty() {
		return model.SettingsView{}, NewError(CodeInvalid, "139 鉴权信息不完整，请填写完整或留空后跳过")
	} else if _, err := s.config.Bootstrap(config); err != nil {
		return model.SettingsView{}, err
	}
	if s.onUploadLimit != nil {
		s.onUploadLimit(config.Upload.MaxConcurrentFiles)
	}
	return s.View()
}

func (s *SettingsService) View() (model.SettingsView, error) {
	config, err := s.config.Snapshot()
	if err != nil {
		return model.SettingsView{}, err
	}
	roots, err := s.local.Roots()
	if err != nil {
		return model.SettingsView{}, err
	}
	status := s.cloud.Status()
	status.Account = config.Yun139.Account
	status.AuthorizationConfigured = config.Yun139.AuthorizationConfigured()
	status.PasswordLoginConfigured = config.Yun139.PasswordLoginConfigured()
	status.Configured = config.Yun139.Configured()
	return model.SettingsView{Version: config.Version, Revision: config.Revision, LocalRoots: roots, Upload: config.Upload, Yun139: status}, nil
}

func (s *SettingsService) UpdateUpload(request model.UpdateUploadSettingsRequest) (model.SettingsView, error) {
	config, err := s.config.UpdateUploadLimit(request.Revision, request.MaxConcurrentFiles)
	if err != nil {
		return model.SettingsView{}, err
	}
	if s.onUploadLimit != nil {
		s.onUploadLimit(config.Upload.MaxConcurrentFiles)
	}
	return s.View()
}

func (s *SettingsService) UpdateYun139(ctx context.Context, request model.UpdateYun139Request) (model.SettingsView, error) {
	err := s.cloud.Configure(ctx, request.Yun139, func(credentials model.Yun139Credentials) error {
		_, err := s.config.ReplaceCredentials(request.Revision, credentials)
		return err
	})
	if err != nil {
		return model.SettingsView{}, err
	}
	return s.View()
}

func (s *SettingsService) AddRoot(request model.CreateLocalRootRequest) (model.SettingsView, error) {
	if _, err := s.config.AddRoot(request.Revision, request.Root); err != nil {
		return model.SettingsView{}, err
	}
	return s.View()
}

func (s *SettingsService) UpdateRoot(id string, request model.UpdateLocalRootRequest) (model.SettingsView, error) {
	if _, err := s.config.UpdateRoot(request.Revision, id, request.Root); err != nil {
		return model.SettingsView{}, err
	}
	return s.View()
}

func (s *SettingsService) RemoveRoot(id string, revision uint64) (model.SettingsView, error) {
	if _, err := s.config.RemoveRoot(revision, id); err != nil {
		return model.SettingsView{}, err
	}
	return s.View()
}

func (s *SettingsService) ConfigPath() string { return s.config.Path() }
