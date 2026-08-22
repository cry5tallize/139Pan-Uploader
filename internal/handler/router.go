package handler

import (
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"139Pan-Manager/internal/service"

	"github.com/gin-gonic/gin"
)

type Dependencies struct {
	Config    *service.ConfigService
	Settings  *service.SettingsService
	Local     *service.LocalService
	Cloud     *service.CloudService
	Transfers *service.TransferService
	Shares    *service.ShareService
	Logger    *slog.Logger
}

type Handler struct {
	dependencies Dependencies
}

func NewRouter(dependencies Dependencies) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	handler := &Handler{dependencies: dependencies}
	router.Use(gin.Logger(), handler.recovery(), handler.accessLog(), originGuard())

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "initialized": dependencies.Config.Initialized()})
	})

	api := router.Group("/api/v1")
	api.GET("/bootstrap/status", handler.bootstrapStatus)
	api.POST("/bootstrap", handler.bootstrap)
	api.GET("/filesystem/volumes", handler.volumes)
	api.GET("/filesystem/directories", handler.directories)
	api.GET("/public/shares/:token", handler.publicShareInfo)
	api.POST("/public/shares/:token/unlock", handler.unlockPublicShare)
	api.GET("/public/shares/:token/entries", handler.publicShareEntries)
	api.GET("/public/shares/:token/content", handler.publicShareContent)
	api.HEAD("/public/shares/:token/content", handler.publicShareContent)

	ready := api.Group("")
	ready.Use(handler.requireInitialized())
	ready.GET("/settings", handler.settings)
	ready.PATCH("/settings/upload", handler.updateUploadSettings)
	ready.PATCH("/settings/yun139", handler.updateYun139)
	ready.GET("/settings/local-roots", handler.localRoots)
	ready.POST("/settings/local-roots", handler.addLocalRoot)
	ready.PATCH("/settings/local-roots/:id", handler.updateLocalRoot)
	ready.DELETE("/settings/local-roots/:id", handler.removeLocalRoot)
	ready.GET("/shares", handler.listShares)
	ready.POST("/shares", handler.createShare)
	ready.PATCH("/shares/:id", handler.updateShare)
	ready.DELETE("/shares/:id", handler.deleteShare)
	ready.POST("/shares/:id/rotate-token", handler.rotateShareToken)

	ready.GET("/local/entries", handler.localEntries)
	ready.GET("/local/content", handler.localContent)
	ready.HEAD("/local/content", handler.localContent)
	ready.POST("/local/folders", handler.createLocalFolder)
	ready.POST("/local/rename", handler.renameLocal)
	ready.POST("/local/copy", handler.copyLocal)
	ready.POST("/local/move", handler.moveLocal)
	ready.DELETE("/local/entries", handler.deleteLocal)

	ready.GET("/cloud/status", handler.cloudStatus)
	ready.POST("/cloud/refresh", handler.refreshCloud)
	ready.GET("/cloud/quota", handler.cloudQuota)
	ready.GET("/cloud/entries", handler.cloudEntries)
	ready.POST("/cloud/folders", handler.createCloudFolder)
	ready.POST("/cloud/rename", handler.renameCloud)
	ready.POST("/cloud/copy", handler.copyCloud)
	ready.POST("/cloud/move", handler.moveCloud)
	ready.DELETE("/cloud/entries", handler.deleteCloud)
	ready.GET("/cloud/download", handler.cloudDownload)

	ready.POST("/transfers/uploads", handler.createUpload)
	ready.GET("/transfers", handler.transfers)
	ready.DELETE("/transfers", handler.clearTransfers)
	ready.POST("/transfers/pause-all", handler.pauseAllTransfers)
	ready.POST("/transfers/resume-all", handler.resumeAllTransfers)
	ready.POST("/transfers/cancel-all", handler.cancelAllTransfers)
	ready.GET("/transfers/:id", handler.transfer)
	ready.POST("/transfers/:id/cancel", handler.cancelTransfer)
	ready.POST("/transfers/:id/pause", handler.pauseTransfer)
	ready.POST("/transfers/:id/resume", handler.resumeTransfer)
	ready.POST("/transfers/:id/priority", handler.moveTransfer)
	ready.POST("/transfers/:id/retry", handler.retryTransfer)
	ready.DELETE("/transfers/:id", handler.deleteTransfer)
	ready.GET("/events", handler.events)
	return router
}

func (h *Handler) requireInitialized() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.dependencies.Config.Initialized() {
			writeError(c, service.NewError(service.CodeNotInitialized, "应用尚未初始化"))
			c.Abort()
			return
		}
		c.Next()
	}
}

func (h *Handler) accessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		h.dependencies.Logger.Info("HTTP 请求完成", "方法", c.Request.Method, "路径", c.FullPath(), "状态码", c.Writer.Status(), "耗时", time.Since(started))
	}
}

func (h *Handler) recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		h.dependencies.Logger.Error("HTTP 处理发生 panic", "错误", recovered)
		c.AbortWithStatusJSON(http.StatusInternalServerError, errorResponse("INTERNAL_ERROR", "服务器内部错误"))
	})
}

func originGuard() gin.HandlerFunc {
	allowed := map[string]struct{}{
		"http://localhost:3000": {}, "http://127.0.0.1:3000": {},
		"http://183.66.27.19:23338": {},
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			originURL, err := url.Parse(origin)
			_, developmentOrigin := allowed[origin]
			sameOrigin := err == nil && (originURL.Scheme == "http" || originURL.Scheme == "https") && originURL.Host == c.Request.Host
			if !developmentOrigin && !sameOrigin {
				c.AbortWithStatusJSON(http.StatusForbidden, errorResponse("FORBIDDEN", "不允许的请求来源"))
				return
			}
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Content-Type")
			c.Header("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && origin == "" {
			// Non-browser clients such as local CLI tools are allowed without Origin.
		}
		c.Next()
	}
}
