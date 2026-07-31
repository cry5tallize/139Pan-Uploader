package handler

import (
	"mime"
	"net/http"
	"path"

	"139Pan-Manager/internal/model"

	"github.com/gin-gonic/gin"
)

func (h *Handler) localContent(c *gin.Context) {
	name := path.Base(c.Query("path"))
	source, err := h.dependencies.Local.OpenContent(model.LocalRef{RootID: c.Query("rootId"), Path: c.Query("path")})
	if err != nil {
		writeError(c, err)
		return
	}
	defer source.Close()
	c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
	http.ServeContent(c.Writer, c.Request, name, source.ModifiedAt(), source)
}

func (h *Handler) localEntries(c *gin.Context) {
	offset, err := queryInt(c, "offset", 0)
	if err != nil {
		writeError(c, err)
		return
	}
	limit, err := queryInt(c, "limit", 100)
	if err != nil {
		writeError(c, err)
		return
	}
	result, err := h.dependencies.Local.List(c.Query("rootId"), c.Query("path"), offset, limit, c.Query("sort"), c.Query("direction"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) createLocalFolder(c *gin.Context) {
	var request model.LocalCreateFolderRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if err := h.dependencies.Local.CreateFolder(request); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) renameLocal(c *gin.Context) {
	var request model.LocalRenameRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if err := h.dependencies.Local.Rename(request); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) copyLocal(c *gin.Context) {
	h.localTransfer(c, false)
}

func (h *Handler) moveLocal(c *gin.Context) {
	h.localTransfer(c, true)
}

func (h *Handler) localTransfer(c *gin.Context, move bool) {
	var request model.LocalTransferRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	var err error
	if move {
		err = h.dependencies.Local.Move(c.Request.Context(), request)
	} else {
		err = h.dependencies.Local.Copy(c.Request.Context(), request)
	}
	if err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) deleteLocal(c *gin.Context) {
	var request model.LocalDeleteRequest
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if len(request.Items) == 0 {
		c.JSON(http.StatusBadRequest, errorResponse("INVALID_REQUEST", "至少选择一个本地对象"))
		return
	}
	if err := h.dependencies.Local.Delete(request); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
