// Package server exposes the embedded phone UI, the read-only library API and
// Range media streams to the private LAN.
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pocketmedia/internal/library"
	"pocketmedia/internal/media"
	"pocketmedia/internal/webassets"
)

// Options wires the server to the running application.
type Options struct {
	Version          string
	Logger           *slog.Logger
	Library          *library.Library
	Media            *media.Manager
	Cache            *media.Cache
	Assets           *webassets.Handler
	SessionTTL       time.Duration
	AllowOnlyPrivate bool
	MaxStreams       int
	// RequestRescan is called (asynchronously by the app) after a 404 that
	// suggests the library changed.
	RequestRescan func()
	// InitialToken fixes the startup token. It is only set by development
	// builds for automated browser tests; production builds leave it empty
	// and get a crypto/rand token.
	InitialToken string
}

// Server is the LAN HTTP server.
type Server struct {
	opts   Options
	logger *slog.Logger

	token atomic.Value // string

	mu         sync.Mutex
	sessions   map[string]time.Time
	sessionTTL time.Duration

	handler  http.Handler
	httpSrv  *http.Server
	listener net.Listener
	port     int

	streamSem chan struct{}

	stop       chan struct{}
	stopClosed bool
}

// New validates dependencies, generates the startup token and builds the
// route stack.
func New(opts Options) (*Server, error) {
	if opts.Logger == nil {
		return nil, errors.New("server: logger is required")
	}
	if opts.Library == nil || opts.Media == nil || opts.Cache == nil {
		return nil, errors.New("server: library, media and cache are required")
	}
	if opts.Assets == nil {
		return nil, errors.New("server: embedded assets are required")
	}
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = 24 * time.Hour
	}
	if opts.MaxStreams <= 0 {
		opts.MaxStreams = 6
	}
	s := &Server{
		opts:       opts,
		logger:     opts.Logger,
		sessions:   map[string]time.Time{},
		sessionTTL: opts.SessionTTL,
		streamSem:  make(chan struct{}, opts.MaxStreams),
		stop:       make(chan struct{}),
	}
	token := strings.TrimSpace(opts.InitialToken)
	if token == "" {
		generated, err := newToken()
		if err != nil {
			return nil, fmt.Errorf("generate access token: %w", err)
		}
		token = generated
	} else if len(token) < 8 {
		return nil, errors.New("server: initial token is too short")
	}
	s.token.Store(token)
	s.handler = s.buildHandler()
	go s.sessionJanitor()
	return s, nil
}

// SetMaxStreams changes the stream semaphore. Calls already holding a slot
// keep it; the new size applies to later acquisitions.
func (s *Server) SetMaxStreams(n int) {
	if n <= 0 {
		n = 6
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cap(s.streamSem) == n {
		return
	}
	s.streamSem = make(chan struct{}, n)
}

// Start tries port, then the next fallback ports, on 0.0.0.0 (IPv4).
func (s *Server) Start(port, fallback int) (int, error) {
	s.mu.Lock()
	if s.httpSrv != nil {
		p := s.port
		s.mu.Unlock()
		return p, nil
	}
	s.mu.Unlock()

	if port <= 0 {
		port = 7788
	}
	if fallback < 0 {
		fallback = 0
	}
	var lastErr error
	for i := 0; i <= fallback; i++ {
		p := port + i
		if p > 65535 {
			break
		}
		ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", p))
		if err != nil {
			lastErr = err
			continue
		}
		srv := &http.Server{
			Handler:           s.handler,
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       60 * time.Second,
			WriteTimeout:      0, // video streams must not be cut off
			ErrorLog:          log.New(&slogWriter{logger: s.logger}, "", 0),
		}
		s.mu.Lock()
		s.httpSrv = srv
		s.listener = ln
		s.port = p
		s.mu.Unlock()
		go func() {
			err := srv.Serve(ln)
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				s.logger.Error("http server stopped", "error", err)
			}
		}()
		s.logger.Info("http server started", "port", p)
		return p, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no port available")
	}
	s.logger.Error("http server failed to bind", "port", port, "fallback", fallback, "error", lastErr)
	return 0, fmt.Errorf("bind ports %d-%d: %w", port, port+fallback, lastErr)
}

// Shutdown stops accepting requests and closes the listener. In-flight
// streams are given until ctx expires.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.listener = nil
	stop := s.stop
	if stop != nil && !s.stopClosed {
		close(stop)
		s.stopClosed = true
	}
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	err := srv.Shutdown(ctx)
	if err != nil {
		_ = srv.Close()
	}
	s.logger.Info("http server stopped")
	return err
}

// Port returns the bound port, or 0 before Start.
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

// BaseURL builds the address shown in the desktop and encoded in the QR code.
func (s *Server) BaseURL(ip string) string {
	return fmt.Sprintf("http://%s:%d/", ip, s.Port())
}

// AccessURL includes the bearer token used for the first visit.
func (s *Server) AccessURL(ip string) string {
	return s.BaseURL(ip) + "?t=" + s.Token()
}

func (s *Server) sessionJanitor() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.expireSessions()
		case <-s.stop:
			return
		}
	}
}

func (s *Server) levelDebug() bool {
	return s.logger.Enabled(context.Background(), slog.LevelDebug)
}

func (s *Server) requestRescan() {
	if s.opts.RequestRescan != nil {
		s.opts.RequestRescan()
	}
}

func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/library", s.handleLibrary)
	mux.HandleFunc("GET /api/media/{id}/playback", s.handlePlayback)
	mux.HandleFunc("POST /api/media/{id}/prepare", s.handlePrepare)
	mux.HandleFunc("GET /api/media/{id}/stream", s.handleStream)
	mux.HandleFunc("GET /api/media/{id}/thumb", s.handleThumb)
	mux.HandleFunc("GET /assets/", s.handleAsset)
	mux.HandleFunc("/", s.handleRoot)

	var h http.Handler = mux
	h = s.requireSession(h)
	h = s.privateOrigin(h)
	h = s.accessLog(h)
	h = s.securityHeaders(h)
	return h
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Authorized bool   `json:"authorized"`
		Version    string `json:"version"`
	}{Authorized: s.hasValidSession(r), Version: s.opts.Version})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.deleteSession(s.requestSessionID(r))
	s.clearSessionCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	idx := s.opts.Library.Index()
	tools := s.opts.Media.Tools()
	writeJSON(w, http.StatusOK, struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
		Library struct {
			Ready bool `json:"ready"`
			Count int  `json:"count"`
		} `json:"library"`
		Tools struct {
			FFmpeg  bool `json:"ffmpeg"`
			FFprobe bool `json:"ffprobe"`
		} `json:"tools"`
	}{
		OK:      true,
		Version: s.opts.Version,
		Library: struct {
			Ready bool `json:"ready"`
			Count int  `json:"count"`
		}{Ready: idx != nil && idx.ScanID > 0, Count: idx.Count},
		Tools: struct {
			FFmpeg  bool `json:"ffmpeg"`
			FFprobe bool `json:"ffprobe"`
		}{FFmpeg: tools.FFmpeg, FFprobe: tools.FFprobe},
	})
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	if s.opts.Assets.ServeAsset(w, r, name) {
		return
	}
	http.Error(w, "asset not found", http.StatusNotFound)
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/favicon.ico" || p == "/favicon.svg" || p == "/favicon.png" {
		if s.opts.Assets.ServeFavicon(w, r) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if strings.HasPrefix(p, "/assets/") {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeMethodNotAllowed(w, "GET, HEAD")
			return
		}
		if s.opts.Assets.ServeAsset(w, r, strings.TrimPrefix(p, "/assets/")) {
			return
		}
		http.Error(w, "asset not found", http.StatusNotFound)
		return
	}
	if p != "/" && p != "/watch" && !strings.HasPrefix(p, "/watch/") {
		if strings.HasPrefix(p, "/api/") {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				writeMethodNotAllowed(w, "GET, HEAD")
				return
			}
			writeError(w, http.StatusNotFound, "not_found", "not_found")
			return
		}
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeMethodNotAllowed(w, "GET, HEAD")
		return
	}
	if p == "/" {
		if t := r.URL.Query().Get("t"); t != "" && s.tokenValid(t) {
			id, err := s.createSession()
			if err != nil {
				writeError(w, http.StatusInternalServerError, "internal", "session_create_failed")
				return
			}
			s.setSessionCookie(w, id)
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
	}
	s.opts.Assets.ServeIndex(w, r, http.StatusOK)
}

type slogWriter struct {
	logger *slog.Logger
}

func (w *slogWriter) Write(p []byte) (int, error) {
	w.logger.Warn("http server", "message", strings.TrimSpace(string(p)))
	return len(p), nil
}
