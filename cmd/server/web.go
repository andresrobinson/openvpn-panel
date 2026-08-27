package main

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed webdist
var embeddedWeb embed.FS

func serveWeb(r *gin.Engine, webDir string) {
	sub, err := fs.Sub(embeddedWeb, "webdist")
	embeddedOK := err == nil
	if embeddedOK {
		if _, err := fs.Stat(sub, "index.html"); err != nil {
			embeddedOK = false
		}
	}

	var diskRoot string
	if !embeddedOK && webDir != "" {
		if _, err := os.Stat(filepath.Join(webDir, "index.html")); err == nil {
			diskRoot = webDir
		}
	}

	if embeddedOK {
		r.NoRoute(fsEntry(sub, "index.html"))
		return
	}
	if diskRoot != "" {
		r.NoRoute(fsEntry(os.DirFS(diskRoot), "index.html"))
		return
	}

	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api") || c.Request.URL.Path == "/ws" {
			c.Status(http.StatusNotFound)
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8",
			[]byte("<html><body><h2>OVPN Panel</h2><p>API is running. Build the frontend with <code>cd web && npm install && npm run build</code> and restart, or use the embedded binary.</p></body></html>"))
	})
}

func fsEntry(root fs.FS, spaIndex string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p := strings.TrimPrefix(c.Request.URL.Path, "/")
		if p == "" {
			p = spaIndex
		}
		if strings.HasPrefix(c.Request.URL.Path, "/api") || c.Request.URL.Path == "/ws" {
			c.Status(http.StatusNotFound)
			return
		}
		data, err := fs.ReadFile(root, filepath.ToSlash(p))
		if err != nil {
			data, err = fs.ReadFile(root, spaIndex)
			if err != nil {
				c.Status(http.StatusNotFound)
				return
			}
		}
		ctype := mime.TypeByExtension(filepath.Ext(p))
		if ctype == "" {
			ctype = http.DetectContentType(data)
		}
		c.Data(http.StatusOK, ctype, data)
	}
}