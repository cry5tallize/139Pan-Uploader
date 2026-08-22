package handler

import (
	"net/http"
	"net/url"
	"strings"

	"139Pan-Manager/internal/model"
	"github.com/gin-gonic/gin"
)

func (h *Handler) listShares(c *gin.Context) {
	items, err := h.dependencies.Shares.List()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *Handler) createShare(c *gin.Context) {
	var request model.CreateShareRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	result, err := h.dependencies.Shares.Create(request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *Handler) updateShare(c *gin.Context) {
	var request model.UpdateShareRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	result, err := h.dependencies.Shares.Update(c.Param("id"), request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) deleteShare(c *gin.Context) {
	if err := h.dependencies.Shares.Delete(c.Param("id")); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) rotateShareToken(c *gin.Context) {
	result, err := h.dependencies.Shares.RotateToken(c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) publicShareInfo(c *gin.Context) {
	result, err := h.dependencies.Shares.PublicInfo(c.Param("token"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) unlockPublicShare(c *gin.Context) {
	var request model.ShareUnlockRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	result, err := h.dependencies.Shares.Unlock(c.Param("token"), request.Password)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) publicShareEntries(c *gin.Context) {
	result, err := h.dependencies.Shares.ListPublicEntries(c.Param("token"), c.Query("ticket"), c.Query("path"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) publicShareContent(c *gin.Context) {
	temporaryURL, _, err := h.dependencies.Shares.PublicDownload(c.Param("token"), c.Query("ticket"), c.Query("path"))
	if err != nil {
		writeError(c, err)
		return
	}
	parsed, err := url.Parse(temporaryURL)
	if err != nil || parsed.Scheme != "https" || !strings.HasSuffix(strings.ToLower(parsed.Hostname()), ".139.com") {
		c.JSON(http.StatusBadGateway, errorResponse("UPSTREAM_ERROR", "139 下载地址无效"))
		return
	}
	// 应用只负责鉴权和获取一次性地址，文件内容由浏览器直接从 139 下载。
	// 这里不代理响应体，避免应用成为大文件带宽中转站。
	c.JSON(http.StatusOK, gin.H{"url": parsed.String()})
}

func shareToken(c *gin.Context) string { return strings.TrimSpace(c.Param("token")) }
