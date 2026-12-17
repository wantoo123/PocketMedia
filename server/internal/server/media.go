package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"

	"pocketmedia/internal/library"
)

// tryStream takes one of the configured stream slots without blocking.
func (s *Server) tryStream() (release func(), ok bool) {
	s.mu.Lock()
	sem := s.streamSem
	s.mu.Unlock()
	select {
	case sem <- struct{}{}:
		var once bool
		return func() {
			if !once {
				once = true
				<-sem
			}
		}, true
	default:
		return nil, false
	}
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	item, ok := s.lookupItem(w, r)
	if !ok {
		return
	}
	release, ok := s.tryStream()
	if !ok {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "unavailable", "stream_limit")
		return
	}
	defer release()

	if r.URL.Query().Get("rendition") == "remux" {
		s.serveRemux(w, r, item)
		return
	}
	if !isDirectExt(item.Ext) {
		writeError(w, http.StatusConflict, "unsupported", "container_unsupported")
		return
	}
	f, err := s.opts.Library.OpenFile(item.RelPath)
	if err != nil {
		s.requestRescan()
		writeError(w, http.StatusNotFound, "not_found", "media_not_found")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		writeError(w, http.StatusNotFound, "not_found", "media_not_found")
		return
	}
	w.Header().Set("Content-Type", videoMIME(item.Ext))
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	w.Header().Set("ETag", directETag(item, info.Size(), info.ModTime().Unix()))
	http.ServeContent(w, r, item.Name, info.ModTime(), f)
}

func (s *Server) serveRemux(w http.ResponseWriter, r *http.Request, item *library.Item) {
	path, ok := s.opts.Media.RemuxPath(item)
	if !ok {
		writeError(w, http.StatusConflict, "not_ready", "remux_not_ready")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusConflict, "not_ready", "remux_not_ready")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		writeError(w, http.StatusConflict, "not_ready", "remux_not_ready")
		return
	}
	releaseCache := s.opts.Cache.Acquire(path)
	defer releaseCache()
	s.opts.Media.Touch(path)
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	w.Header().Set("ETag", directETag(item, info.Size(), info.ModTime().Unix()))
	http.ServeContent(w, r, item.ID+".mp4", info.ModTime(), f)
}

func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	item, ok := s.lookupItem(w, r)
	if !ok {
		return
	}
	source, ok := s.opts.Library.AbsPath(item.RelPath)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "media_not_found")
		return
	}
	path, err := s.opts.Media.EnsureThumb(r.Context(), item, source)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) && r.Context().Err() != nil {
			return
		}
		writeError(w, http.StatusNotFound, "not_found", "thumbnail_unavailable")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "thumbnail_unavailable")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "thumbnail_unavailable")
		return
	}
	releaseCache := s.opts.Cache.Acquire(path)
	defer releaseCache()
	s.opts.Cache.Touch(path)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", fmt.Sprintf("\"thumb-%s-%d-%d\"", item.ID, item.MTime.Unix(), item.Size))
	http.ServeContent(w, r, item.ID+".jpg", info.ModTime(), f)
}

func isDirectExt(ext string) bool {
	switch ext {
	case "mp4", "m4v", "mov", "webm":
		return true
	default:
		return false
	}
}

func videoMIME(ext string) string {
	switch ext {
	case "mp4", "m4v":
		return "video/mp4"
	case "mov":
		return "video/quicktime"
	case "webm":
		return "video/webm"
	case "mkv":
		return "video/x-matroska"
	case "ts", "m2ts":
		return "video/mp2t"
	default:
		return "application/octet-stream"
	}
}

func directETag(item *library.Item, size int64, mtimeUnix int64) string {
	id := item.ID
	if len(id) > 8 {
		id = id[:8]
	}
	return fmt.Sprintf("\"%s-%d-%d\"", id, size, mtimeUnix)
}
