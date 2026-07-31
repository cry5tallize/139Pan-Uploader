package handler

import (
	"net/http"

	"139Pan-Manager/internal/model"

	"github.com/gin-gonic/gin"
)

func (h *Handler) cloudStatus(c *gin.Context) {
	c.JSON(http.StatusOK, h.dependencies.Cloud.Status())
}

func (h *Handler) refreshCloud(c *gin.Context) {
	if err := h.dependencies.Cloud.Refresh(c.Request.Context()); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.dependencies.Cloud.Status())
}

func (h *Handler) cloudQuota(c *gin.Context) {
	quota, err := h.dependencies.Cloud.Quota(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, quota)
}

func (h *Handler) cloudEntries(c *gin.Context) {
	pageSize, err := queryInt(c, "pageSize", 100)
	if err != nil {
		writeError(c, err)
		return
	}
	result, err := h.dependencies.Cloud.List(c.Request.Context(), c.Query("parentId"), c.Query("cursor"), pageSize)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) createCloudFolder(c *gin.Context) {
	var request model.CloudCreateFolderRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if err := h.dependencies.Cloud.CreateFolder(c.Request.Context(), request); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) renameCloud(c *gin.Context) {
	var request model.CloudRenameRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if err := h.dependencies.Cloud.Rename(c.Request.Context(), request); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) copyCloud(c *gin.Context) { h.cloudTransfer(c, false) }
func (h *Handler) moveCloud(c *gin.Context) { h.cloudTransfer(c, true) }

func (h *Handler) cloudTransfer(c *gin.Context, move bool) {
	var request model.CloudTransferRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	var err error
	if move {
		err = h.dependencies.Cloud.Move(c.Request.Context(), request)
	} else {
		err = h.dependencies.Cloud.Copy(c.Request.Context(), request)
	}
	if err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) deleteCloud(c *gin.Context) {
	var request model.CloudDeleteRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if len(request.Items) == 0 {
		c.JSON(http.StatusBadRequest, errorResponse("INVALID_REQUEST", "至少选择一个云端对象"))
		return
	}
	if err := h.dependencies.Cloud.Trash(c.Request.Context(), request); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) cloudDownload(c *gin.Context) {
	url, err := h.dependencies.Cloud.DownloadURL(c.Request.Context(), model.CloudRef{ID: c.Query("id")})
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": url})
}
