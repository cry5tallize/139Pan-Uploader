package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"139Pan-Manager/internal/handler"
	"139Pan-Manager/internal/model"
	"139Pan-Manager/internal/service"

	"gopkg.in/natefinch/lumberjack.v2"
)

func main() {
	logger, logWriter, err := newLogger(filepath.Join("logs", "app.log"), os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化日志失败: %v\n", err)
		os.Exit(1)
	}
	defer logWriter.Close()
	slog.SetDefault(logger)

	configPath := flag.String("config", defaultConfigPath(), "path to config.json")
	port := flag.Int("port", 13005, "HTTP listen port")
	flag.Parse()
	address, err := listenAddress(*port)
	if err != nil {
		logger.Error("监听端口无效", "端口", *port, "错误", err)
		os.Exit(2)
	}

	configService, err := service.NewConfigService(*configPath)
	if err != nil {
		logger.Error("加载配置失败", "配置路径", *configPath, "错误", err)
		os.Exit(1)
	}
	localService := service.NewLocalService(configService)
	cloudService := service.NewCloudService(configService, logger)
	settingsService := service.NewSettingsService(configService, localService, cloudService)
	uploadLimit := model.DefaultUploadLimit
	if config, snapshotErr := configService.Snapshot(); snapshotErr == nil {
		uploadLimit = config.Upload.MaxConcurrentFiles
	}
	transferPath := filepath.Join(filepath.Dir(configService.Path()), "transfers.json")
	databasePath := filepath.Join(filepath.Dir(configService.Path()), "app.db")
	database, err := service.OpenDatabase(databasePath)
	if err != nil {
		logger.Error("打开应用数据库失败", "数据库路径", databasePath, "错误", err)
		os.Exit(1)
	}
	defer database.Close()
	transferService, err := service.NewSQLiteTransferService(configService, localService, cloudService, uploadLimit, database, transferPath)
	if err != nil {
		logger.Error("加载上传任务失败", "任务路径", transferPath, "错误", err)
		os.Exit(1)
	}
	shareKeyPath := filepath.Join(filepath.Dir(configService.Path()), "share.key")
	shareKey, err := service.LoadShareKey(shareKeyPath)
	if err != nil {
		logger.Error("加载分享密码密钥失败", "密钥路径", shareKeyPath, "错误", err)
		os.Exit(1)
	}
	shareService := service.NewShareServiceWithKey(database, cloudService, shareKey)
	settingsService.SetUploadLimitListener(transferService.SetLimit)

	if configService.Initialized() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		if err := settingsService.InitializeCloud(ctx); err != nil {
			logger.Error("初始化 139 个人网盘失败，本地功能仍可使用", "错误", err)
		}
		cancel()
	}

	router := handler.NewRouter(handler.Dependencies{
		Config: configService, Settings: settingsService, Local: localService,
		Cloud: cloudService, Transfers: transferService, Shares: shareService, Logger: logger,
	})
	mountEmbeddedWeb(router, embeddedWebHandler())
	serverContext, stopServer := context.WithCancel(context.Background())
	server := &http.Server{
		Addr:              address,
		Handler:           router,
		BaseContext:       func(net.Listener) context.Context { return serverContext },
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("后端服务已启动", "地址", "http://"+address, "配置路径", configService.Path())
		serverErrors <- server.ListenAndServe()
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	select {
	case signal := <-signals:
		logger.Info("收到退出信号", "信号", signal.String())
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("后端服务异常退出", "错误", err)
		}
	}

	stopServer()
	shutdownContext, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		logger.Error("关闭 HTTP 服务失败", "错误", err)
	}
	transferService.Close()
	if err := cloudService.Close(); err != nil && configService.Initialized() {
		logger.Error("关闭 139 Client 失败", "错误", err)
	}
	logger.Info("后端服务已停止")
}

func newLogger(path string, console io.Writer) (*slog.Logger, io.Closer, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, nil, fmt.Errorf("create log directory: %w", err)
	}

	logWriter := &lumberjack.Logger{
		Filename:   path,
		MaxSize:    10,
		MaxBackups: 5,
		MaxAge:     30,
		Compress:   true,
	}
	output := io.MultiWriter(console, logWriter)
	logger := slog.New(slog.NewTextHandler(output, &slog.HandlerOptions{
		Level:     slog.LevelInfo,
		AddSource: true,
	}))
	return logger, logWriter, nil
}

func listenAddress(port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("port must be between 1 and 65535")
	}
	return fmt.Sprintf("0.0.0.0:%d", port), nil
}

func defaultConfigPath() string {
	executable, err := os.Executable()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(filepath.Dir(executable), "config.json")
}
