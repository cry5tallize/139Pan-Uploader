package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type spaHandler struct {
	files  fs.FS
	server http.Handler
	index  []byte
}

func newSPAHandler(files fs.FS) http.Handler {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		panic("embedded web index is unavailable: " + err.Error())
	}
	return &spaHandler{files: files, server: http.FileServer(http.FS(files)), index: index}
}

func (h *spaHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		http.NotFound(writer, request)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+request.URL.Path), "/")
	if name == "" || name == "." {
		name = "index.html"
	}
	if file, err := h.files.Open(name); err == nil {
		info, statErr := file.Stat()
		_ = file.Close()
		if statErr == nil && !info.IsDir() {
			h.server.ServeHTTP(writer, request)
			return
		}
	}
	if path.Ext(name) != "" {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(writer, request, "index.html", time.Time{}, bytes.NewReader(h.index))
}

func mountEmbeddedWeb(router *gin.Engine, web http.Handler) {
	if web == nil {
		return
	}
	router.NoRoute(func(c *gin.Context) {
		requestPath := c.Request.URL.Path
		if requestPath == "/api" || strings.HasPrefix(requestPath, "/api/") || requestPath == "/health" {
			c.Status(http.StatusNotFound)
			return
		}
		web.ServeHTTP(c.Writer, c.Request)
	})
}
