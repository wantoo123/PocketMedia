package server

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"pocketmedia/internal/library"
	"pocketmedia/internal/media"
)

type libraryItem struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Folder   string    `json:"folder"`
	Size     int64     `json:"size"`
	MTime    time.Time `json:"mtime"`
	Ext      string    `json:"ext"`
	Playable string    `json:"playable"`
	HasThumb bool      `json:"hasThumb"`
}

type libraryResponse struct {
	ScanID     int64            `json:"scanId"`
	ScannedAt  time.Time        `json:"scannedAt"`
	RootName   string           `json:"rootName"`
	Count      int              `json:"count"`
	TotalBytes int64            `json:"totalBytes"`
	Folders    []library.Folder `json:"folders"`
	Items      []libraryItem    `json:"items"`
}

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	idx := s.opts.Library.Index()
	if idx == nil {
		idx = library.Empty(s.opts.Library.RootName())
	}
	remux := s.opts.Media.RemuxAvailable()
	thumbs := s.opts.Media.ThumbnailsAvailable()
	etag := fmt.Sprintf("\"lib-%d-%d-%t-%t\"", idx.ScanID, idx.ScannedAt.UnixNano(), remux, thumbs)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if etagMatches(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	items := make([]libraryItem, len(idx.Items))
	for i := range idx.Items {
		it := &idx.Items[i]
		playable := it.Playable
		if playable == library.Remux && !remux {
			playable = library.Unsupported
		}
		items[i] = libraryItem{
			ID:       it.ID,
			Name:     it.Name,
			Folder:   it.Folder,
			Size:     it.Size,
			MTime:    it.MTime,
			Ext:      it.Ext,
			Playable: playable,
			HasThumb: thumbs && s.opts.Media.HasThumb(it),
		}
	}
	resp := libraryResponse{
		ScanID:     idx.ScanID,
		ScannedAt:  idx.ScannedAt,
		RootName:   idx.RootName,
		Count:      idx.Count,
		TotalBytes: idx.TotalBytes,
		Folders:    idx.Folders,
		Items:      items,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePlayback(w http.ResponseWriter, r *http.Request) {
	item, ok := s.lookupItem(w, r)
	if !ok {
		return
	}
	pb := s.opts.Media.Playback(item)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, pb)
}

func (s *Server) handlePrepare(w http.ResponseWriter, r *http.Request) {
	item, ok := s.lookupItem(w, r)
	if !ok {
		return
	}
	source, ok := s.opts.Library.AbsPath(item.RelPath)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal", "invalid_library_path")
		return
	}
	status, reason := s.opts.Media.Prepare(item, source)
	switch status {
	case media.StatusReady:
		writeJSON(w, http.StatusOK, struct {
			Status string `json:"status"`
			Mode   string `json:"mode"`
		}{Status: media.StatusReady, Mode: media.ModeRemux})
	case media.StatusPreparing:
		writeJSON(w, http.StatusAccepted, struct {
			Status string `json:"status"`
		}{Status: media.StatusPreparing})
	case media.ModeUnsupported:
		writeJSON(w, http.StatusConflict, struct {
			Error  string `json:"error"`
			Code   string `json:"code"`
			Reason string `json:"reason,omitempty"`
		}{Error: "unsupported", Code: "unsupported", Reason: reason})
	default:
		writeJSON(w, http.StatusConflict, struct {
			Error  string `json:"error"`
			Code   string `json:"code"`
			Reason string `json:"reason,omitempty"`
		}{Error: "unsupported", Code: "prepare_failed", Reason: reason})
	}
}

func (s *Server) lookupItem(w http.ResponseWriter, r *http.Request) (*library.Item, bool) {
	id := r.PathValue("id")
	idx := s.opts.Library.Index()
	item, ok := idx.Find(id)
	if !ok {
		s.requestRescan()
		writeError(w, http.StatusNotFound, "not_found", "media_not_found")
		return nil, false
	}
	// Detect files removed or renamed since the scan, for every media
	// endpoint. The rescan then drops the stale entry.
	source, ok := s.opts.Library.AbsPath(item.RelPath)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal", "invalid_library_path")
		return nil, false
	}
	if info, err := os.Stat(source); err != nil || info.IsDir() {
		s.requestRescan()
		writeError(w, http.StatusNotFound, "not_found", "media_not_found")
		return nil, false
	}
	return item, true
}

func etagMatches(r *http.Request, etag string) bool {
	for _, candidate := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimSpace(candidate) == etag {
			return true
		}
	}
	return false
}
