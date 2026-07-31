package yun139

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
)

type Options struct {
	RestyClient          *resty.Client
	Logger               *slog.Logger
	Credentials          Credentials
	Hosts                Hosts
	Endpoints            Endpoints
	Now                  func() time.Time
	Random               io.Reader
	AutoRefreshInterval  time.Duration
	DisableAutoRefresh   bool
	OnCredentialsChanged func(Credentials)
	OnRefreshError       func(error)
}

type Client struct {
	resty     *resty.Client
	ownsResty bool
	logger    *slog.Logger
	now       func() time.Time
	random    io.Reader

	mu                 sync.RWMutex
	authMu             sync.Mutex
	randomMu           sync.Mutex
	callbackMu         sync.Mutex
	credentials        Credentials
	credentialRevision uint64
	hosts              Hosts
	endpoints          Endpoints

	lifecycleMu          sync.Mutex
	refreshCancel        context.CancelFunc
	refreshWG            sync.WaitGroup
	autoRefreshInterval  time.Duration
	disableAutoRefresh   bool
	closed               bool
	onCredentialsChanged func(Credentials)
	onRefreshError       func(error)
}

func New(options Options) (*Client, error) {
	restyClient := options.RestyClient
	ownsResty := restyClient == nil
	if restyClient == nil {
		restyClient = newHighPerformanceRestyClient()
	} else {
		restyClient = resty.NewWithClient(restyClient.GetClient()).
			SetContentLength(true).
			SetHeader("User-Agent", "yun139/1.0")
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	random := options.Random
	if random == nil {
		random = cryptorand.Reader
	}
	endpoints := options.Endpoints
	if endpoints.Legacy == "" {
		endpoints.Legacy = "https://yun.139.com"
	}
	if endpoints.User == "" {
		endpoints.User = "https://user-njs.yun.139.com"
	}
	if endpoints.Adapter == "" {
		endpoints.Adapter = "https://group.yun.139.com/hcy/mutual/adapter"
	}
	if endpoints.Share == "" {
		endpoints.Share = "https://share-kd-njs.yun.139.com/yun-share"
	}
	refreshInterval := options.AutoRefreshInterval
	if refreshInterval <= 0 {
		refreshInterval = 12 * time.Hour
	}
	return &Client{
		resty:                restyClient,
		ownsResty:            ownsResty,
		logger:               logger.With("组件", "yun139"),
		now:                  now,
		random:               random,
		credentials:          options.Credentials,
		hosts:                options.Hosts,
		endpoints:            endpoints,
		autoRefreshInterval:  refreshInterval,
		disableAutoRefresh:   options.DisableAutoRefresh,
		onCredentialsChanged: options.OnCredentialsChanged,
		onRefreshError:       options.OnRefreshError,
	}, nil
}

func newHighPerformanceRestyClient() *resty.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          512,
		MaxIdleConnsPerHost:   128,
		MaxConnsPerHost:       0,
		IdleConnTimeout:       120 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: time.Second,
		ReadBufferSize:        64 << 10,
		WriteBufferSize:       64 << 10,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true,
			ClientSessionCache: tls.NewLRUClientSessionCache(128),
		},
	}
	return resty.NewWithClient(&http.Client{Transport: transport}).
		SetContentLength(true).
		SetHeader("User-Agent", "yun139/1.0")
}

func (c *Client) debug(message string, args ...any) {
	c.logger.Debug(message, args...)
}

func (c *Client) info(message string, args ...any) {
	c.logger.Info(message, args...)
}

func (c *Client) warn(message string, args ...any) {
	c.logger.Warn(message, args...)
}

func (c *Client) error(message string, args ...any) {
	c.logger.Error(message, args...)
}

func (c *Client) readRandom(buffer []byte) error {
	c.randomMu.Lock()
	defer c.randomMu.Unlock()
	_, err := io.ReadFull(c.random, buffer)
	return err
}

func (c *Client) Credentials() Credentials {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.credentials
}

func (c *Client) Hosts() Hosts {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.hosts
}

func (c *Client) setCredentials(credentials Credentials) {
	c.mu.Lock()
	changed := c.credentials != credentials
	c.credentials = credentials
	if changed {
		c.credentialRevision++
	}
	revision := c.credentialRevision
	c.mu.Unlock()
	if changed && c.onCredentialsChanged != nil {
		go c.notifyCredentialsChanged(revision, credentials)
	}
}

func (c *Client) updateAuthorizationMetadata(expectedAuthorization, authorization, account string) Credentials {
	c.mu.Lock()
	if c.credentials.Authorization != expectedAuthorization {
		credentials := c.credentials
		c.mu.Unlock()
		return credentials
	}
	changed := c.credentials.Authorization != authorization || c.credentials.Account != account
	c.credentials.Authorization = authorization
	c.credentials.Account = account
	if changed {
		c.credentialRevision++
	}
	revision := c.credentialRevision
	credentials := c.credentials
	c.mu.Unlock()
	if changed && c.onCredentialsChanged != nil {
		go c.notifyCredentialsChanged(revision, credentials)
	}
	return credentials
}

func (c *Client) notifyCredentialsChanged(revision uint64, credentials Credentials) {
	c.callbackMu.Lock()
	defer c.callbackMu.Unlock()
	c.mu.RLock()
	currentRevision := c.credentialRevision
	c.mu.RUnlock()
	if revision == currentRevision {
		c.onCredentialsChanged(credentials)
	}
}

func (c *Client) setHosts(hosts Hosts) {
	c.mu.Lock()
	c.hosts = hosts
	c.mu.Unlock()
}

func (c *Client) account() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.credentials.Account
}

func (c *Client) authorization() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.credentials.Authorization
}

func (c *Client) StartAutoRefresh() error {
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	if c.closed {
		return ErrClientClosed
	}
	if c.disableAutoRefresh || c.refreshCancel != nil {
		c.debug("自动刷新任务无需重复启动", "已禁用", c.disableAutoRefresh)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.refreshCancel = cancel
	c.refreshWG.Add(1)
	go c.autoRefreshLoop(ctx)
	c.info("自动刷新任务已启动", "检查间隔", c.autoRefreshInterval)
	return nil
}

func (c *Client) autoRefreshLoop(ctx context.Context) {
	defer c.refreshWG.Done()
	ticker := time.NewTicker(c.autoRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			c.info("自动刷新任务已停止")
			return
		case <-ticker.C:
			c.debug("开始定时检查令牌")
			if err := c.refreshInBackground(ctx); err != nil && ctx.Err() == nil && c.onRefreshError != nil {
				c.error("定时刷新令牌失败", "错误", err)
				go c.onRefreshError(err)
			}
		}
	}
}

func (c *Client) refreshInBackground(ctx context.Context) error {
	if _, err := c.Refresh(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !canPasswordLogin(c.Credentials()) {
			return err
		}
		c.warn("令牌刷新失败，尝试密码登录", "错误", err)
		_, loginErr := c.Login(ctx)
		if loginErr != nil {
			return fmt.Errorf("yun139: automatic refresh failed: %v; password login failed: %w", err, loginErr)
		}
	}
	return nil
}

func (c *Client) StopAutoRefresh() {
	c.lifecycleMu.Lock()
	cancel := c.refreshCancel
	c.refreshCancel = nil
	if cancel != nil {
		c.info("正在停止自动刷新任务")
		cancel()
		c.refreshWG.Wait()
	}
	c.lifecycleMu.Unlock()
}

func (c *Client) Close() error {
	c.lifecycleMu.Lock()
	if c.closed {
		c.lifecycleMu.Unlock()
		return nil
	}
	c.closed = true
	cancel := c.refreshCancel
	c.refreshCancel = nil
	if cancel != nil {
		c.info("正在关闭客户端自动刷新任务")
		cancel()
		c.refreshWG.Wait()
	}
	if c.ownsResty {
		c.resty.GetClient().CloseIdleConnections()
	}
	c.lifecycleMu.Unlock()
	return nil
}
