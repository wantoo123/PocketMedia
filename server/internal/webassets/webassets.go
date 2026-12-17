// Package webassets serves the embedded Vite build of the phone UI.
package webassets

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// Handler serves index.html and /assets/* from an fs.FS rooted at the build
// output directory.
type Handler struct {
	fsys  fs.FS
	index []byte
}

// New reads index.html and returns a handler. Tests may pass fstest.MapFS.
func New(fsys fs.FS) (*Handler, error) {
	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read index.html: %w", err)
	}
	return &Handler{fsys: fsys, index: index}, nil
}

// Index returns the built index.html.
func (h *Handler) Index() []byte { return h.index }

// ServeIndex writes index.html with the given status. HEAD has no body.
func (h *Handler) ServeIndex(w http.ResponseWriter, r *http.Request, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", fmt.Sprint(len(h.index)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(h.index)
	}
}

// ServeAsset serves name (the path after /assets/). The boolean is false when
// the asset does not exist.
func (h *Handler) ServeAsset(w http.ResponseWriter, r *http.Request, name string) bool {
	name = strings.TrimPrefix(name, "/")
	if name == "" || !fs.ValidPath(name) {
		return false
	}
	data, err := fs.ReadFile(h.fsys, path.Join("assets", name))
	if err != nil {
		return false
	}
	w.Header().Set("Content-Type", contentType(name))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return true
	}
	http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(data))
	return true
}

// ServeFavicon serves a root-level favicon from the build, if any.
func (h *Handler) ServeFavicon(w http.ResponseWriter, r *http.Request) bool {
	name := path.Base(r.URL.Path)
	switch name {
	case "favicon.svg", "favicon.ico", "favicon.png":
	default:
		return false
	}
	data, err := fs.ReadFile(h.fsys, name)
	if err != nil {
		return false
	}
	w.Header().Set("Content-Type", contentType(name))
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return true
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	return true
}

func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".json", ".map":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".ico":
		return "image/x-icon"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
