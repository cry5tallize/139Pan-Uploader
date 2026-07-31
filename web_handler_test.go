package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPAHandlerServesAssetsAndHistoryFallback(t *testing.T) {
	files := fstest.MapFS{
		"index.html":         &fstest.MapFile{Data: []byte("<html>app</html>")},
		"static/app.js":      &fstest.MapFile{Data: []byte("console.log('app')")},
		"static/directory/x": &fstest.MapFile{Data: []byte("x")},
	}
	handler := newSPAHandler(fs.FS(files))

	tests := []struct {
		path     string
		status   int
		contains string
	}{
		{path: "/", status: http.StatusOK, contains: "<html>app</html>"},
		{path: "/settings", status: http.StatusOK, contains: "<html>app</html>"},
		{path: "/static/app.js", status: http.StatusOK, contains: "console.log('app')"},
		{path: "/static/missing.js", status: http.StatusNotFound, contains: "404 page not found"},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.contains) {
				t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
			}
		})
	}
}
