package handler

import (
	"net/http"

	"139Pan-Manager/internal/model"

	"github.com/gin-gonic/gin"
)

func (h *Handler) bootstrapStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"initialized": h.dependencies.Config.Initialized(), "configPath": h.dependencies.Settings.ConfigPath()})
}

func (h *Handler) bootstrap(c *gin.Context) {
	var request model.BootstrapRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	settings, err := h.dependencies.Settings.Bootstrap(c.Request.Context(), request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, settings)
}

func (h *Handler) settings(c *gin.Context) {
	settings, err := h.dependencies.Settings.View()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func (h *Handler) updateUploadSettings(c *gin.Context) {
	var request model.UpdateUploadSettingsRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	settings, err := h.dependencies.Settings.UpdateUpload(request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func (h *Handler) updateYun139(c *gin.Context) {
	var request model.UpdateYun139Request
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	settings, err := h.dependencies.Settings.UpdateYun139(c.Request.Context(), request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func (h *Handler) localRoots(c *gin.Context) {
	roots, err := h.dependencies.Local.Roots()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": roots})
}

func (h *Handler) addLocalRoot(c *gin.Context) {
	var request model.CreateLocalRootRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	settings, err := h.dependencies.Settings.AddRoot(request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, settings)
}

func (h *Handler) updateLocalRoot(c *gin.Context) {
	var request model.UpdateLocalRootRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	settings, err := h.dependencies.Settings.UpdateRoot(c.Param("id"), request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func (h *Handler) removeLocalRoot(c *gin.Context) {
	revision, err := queryUint64(c, "revision")
	if err != nil {
		writeError(c, err)
		return
	}
	settings, err := h.dependencies.Settings.RemoveRoot(c.Param("id"), revision)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func (h *Handler) volumes(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": h.dependencies.Local.Volumes()})
}

func (h *Handler) directories(c *gin.Context) {
	items, err := h.dependencies.Local.Directories(c.Query("path"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
