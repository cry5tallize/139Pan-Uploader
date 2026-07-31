//go:build embedweb

package main

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web/dist
var embeddedWeb embed.FS

func embeddedWebHandler() http.Handler {
	files, err := fs.Sub(embeddedWeb, "web/dist")
	if err != nil {
		panic(err)
	}
	return newSPAHandler(files)
}
