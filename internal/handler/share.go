package handler

import (
	"net/http"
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
	url, _, err := h.dependencies.Shares.PublicDownload(c.Param("token"), c.Query("ticket"), c.Query("path"))
	if err != nil {
		writeError(c, err)
		return
	}
	// 第一版先返回 139 的短期地址；后续可将 CloudService 扩展为响应流代理。
	// 不接受客户端提交的 URL，因此不会形成任意目标的 SSRF。
	c.JSON(http.StatusOK, gin.H{"url": url})
}

func shareToken(c *gin.Context) string { return strings.TrimSpace(c.Param("token")) }
