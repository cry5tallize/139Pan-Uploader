package handler

import (
	"net/http"
	"time"

	"139Pan-Manager/internal/model"

	"github.com/gin-gonic/gin"
)

func (h *Handler) createUpload(c *gin.Context) {
	var request model.CreateUploadRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if len(request.Sources) == 0 {
		c.JSON(http.StatusBadRequest, errorResponse("INVALID_REQUEST", "至少选择一个上传来源"))
		return
	}
	transfer, err := h.dependencies.Transfers.CreateUpload(request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, transfer)
}

func (h *Handler) transfers(c *gin.Context) {
	c.JSON(http.StatusOK, h.dependencies.Transfers.Snapshot())
}

func (h *Handler) transfer(c *gin.Context) {
	transfer, err := h.dependencies.Transfers.Get(c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, transfer)
}

func (h *Handler) cancelTransfer(c *gin.Context) {
	if err := h.dependencies.Transfers.Cancel(c.Param("id")); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) pauseTransfer(c *gin.Context) {
	transfer, err := h.dependencies.Transfers.Pause(c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, transfer)
}

func (h *Handler) resumeTransfer(c *gin.Context) {
	transfer, err := h.dependencies.Transfers.Resume(c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, transfer)
}

func (h *Handler) moveTransfer(c *gin.Context) {
	var request model.TransferPriorityRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	transfer, err := h.dependencies.Transfers.Move(c.Param("id"), request.Direction)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, transfer)
}

func (h *Handler) retryTransfer(c *gin.Context) {
	transfer, err := h.dependencies.Transfers.Retry(c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, transfer)
}

func (h *Handler) pauseAllTransfers(c *gin.Context) {
	if err := h.dependencies.Transfers.PauseAll(); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.dependencies.Transfers.Snapshot())
}

func (h *Handler) resumeAllTransfers(c *gin.Context) {
	if err := h.dependencies.Transfers.ResumeAll(); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.dependencies.Transfers.Snapshot())
}

func (h *Handler) cancelAllTransfers(c *gin.Context) {
	if err := h.dependencies.Transfers.CancelAll(); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.dependencies.Transfers.Snapshot())
}

func (h *Handler) deleteTransfer(c *gin.Context) {
	result, err := h.dependencies.Transfers.Delete(c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	status := http.StatusOK
	if result.Pending {
		status = http.StatusAccepted
	}
	c.JSON(status, result)
}

func (h *Handler) clearTransfers(c *gin.Context) {
	result, err := h.dependencies.Transfers.ClearTerminal()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) events(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	ticker := time.NewTicker(time.Second)
	heartbeat := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	defer heartbeat.Stop()
	c.SSEvent("transfers", h.dependencies.Transfers.Snapshot())
	c.Writer.Flush()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
			c.SSEvent("transfers", h.dependencies.Transfers.Snapshot())
			c.Writer.Flush()
		case <-heartbeat.C:
			_, _ = c.Writer.Write([]byte(": heartbeat\n\n"))
			c.Writer.Flush()
		}
	}
}
