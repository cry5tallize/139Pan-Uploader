//go:build !embedweb

package main

import "net/http"

func embeddedWebHandler() http.Handler { return nil }
