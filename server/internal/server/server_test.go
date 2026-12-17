package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"pocketmedia/internal/library"
	"pocketmedia/internal/media"
	"pocketmedia/internal/webassets"
)

const testRemote = "192.168.1.23:45678"

type testEnv struct {
	srv    *Server
	lib    *library.Library
	mgr    *media.Manager
	videos string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	base := t.TempDir()
	videos := filepath.Join(base, "videos")
	if err := os.MkdirAll(filepath.Join(videos, "电影"), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, 1024)
	for i := range payload {
		payload[i] = byte(i)
	}
	if err := os.WriteFile(filepath.Join(videos, "电影", "sample.mp4"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(videos, "movie.mkv"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(videos)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Scan(context.Background(), library.ScanOptions{Extensions: []string{"mp4", "mkv"}}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tools := media.NewTools(base, filepath.Join(base, "tmp"))
	mgr, err := media.NewManager(filepath.Join(base, "cache"), filepath.Join(base, "tmp"), tools, media.Config{
		Remux: true, Thumbnails: true, CacheMaxGB: 5,
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	assets, err := webassets.New(fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><html>spa-shell</html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log(1)")},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Version:          "test",
		Logger:           logger,
		Library:          lib,
		Media:            mgr,
		Cache:            mgr.Cache(),
		Assets:           assets,
		SessionTTL:       time.Hour,
		AllowOnlyPrivate: true,
		MaxStreams:       2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = srv.Shutdown(context.Background())
		mgr.Close()
		_ = lib.Close()
	})
	return &testEnv{srv: srv, lib: lib, mgr: mgr, videos: videos}
}

func (e *testEnv) do(method, target string, cookie *http.Cookie, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = testRemote
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	e.srv.handler.ServeHTTP(rr, req)
	return rr
}

func (e *testEnv) login(t *testing.T) *http.Cookie {
	t.Helper()
	rr := e.do(http.MethodGet, "/?t="+e.srv.Token(), nil, nil)
	if rr.Code != http.StatusFound {
		t.Fatalf("login status = %d body=%s", rr.Code, rr.Body.String())
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookie {
			if !c.HttpOnly || c.Path != "/" || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("cookie flags: %+v", c)
			}
			return c
		}
	}
	t.Fatal("session cookie missing")
	return nil
}

func TestAuthFlow(t *testing.T) {
	env := newTestEnv(t)

	rr := env.do(http.MethodGet, "/api/library", nil, nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("library without session = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "session_expired") {
		t.Fatalf("body = %s", rr.Body.String())
	}

	rr = env.do(http.MethodGet, "/api/auth/status", nil, nil)
	var status struct {
		Authorized bool   `json:"authorized"`
		Version    string `json:"version"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Authorized || status.Version != "test" {
		t.Fatalf("status = %+v", status)
	}

	cookie := env.login(t)
	rr = env.do(http.MethodGet, "/api/auth/status", cookie, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Authorized {
		t.Fatal("expected authorized")
	}

	// The SPA shell is public; /watch is public too.
	rr = env.do(http.MethodGet, "/", nil, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "spa-shell") {
		t.Fatalf("root = %d %s", rr.Code, rr.Body.String())
	}
	rr = env.do(http.MethodGet, "/watch/abc", nil, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "spa-shell") {
		t.Fatalf("watch = %d", rr.Code)
	}
	rr = env.do(http.MethodGet, "/assets/app.js", nil, nil)
	if rr.Code != http.StatusOK || rr.Body.String() != "console.log(1)" {
		t.Fatalf("asset = %d %s", rr.Code, rr.Body.String())
	}
}

func TestInvalidTokenFallsThroughToSPA(t *testing.T) {
	env := newTestEnv(t)
	rr := env.do(http.MethodGet, "/?t=wrong", nil, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "spa-shell") {
		t.Fatalf("invalid token = %d", rr.Code)
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookie {
			t.Fatal("invalid token set a session")
		}
	}
}

func TestResetTokenInvalidatesSessions(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	if _, err := env.srv.ResetToken(); err != nil {
		t.Fatal(err)
	}
	rr := env.do(http.MethodGet, "/api/library", cookie, nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("old session after reset = %d", rr.Code)
	}
	if env.login(t) == nil {
		t.Fatal("new token login failed")
	}
}

func TestLogout(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodPost, "/api/auth/logout", cookie, nil)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", rr.Code)
	}
	rr = env.do(http.MethodGet, "/api/library", cookie, nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("after logout = %d", rr.Code)
	}
}

func TestPrivateOriginOnly(t *testing.T) {
	env := newTestEnv(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "8.8.8.8:1234"
	rr := httptest.NewRecorder()
	env.srv.handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("public source = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "private_network_only") {
		t.Fatalf("body = %s", rr.Body.String())
	}
}

func TestSecurityHeaders(t *testing.T) {
	env := newTestEnv(t)
	rr := env.do(http.MethodGet, "/", nil, nil)
	for _, h := range []string{"X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options", "Content-Security-Policy"} {
		if rr.Header().Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	csp := rr.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "style-src 'self' 'unsafe-inline'") || !strings.Contains(csp, "media-src 'self' blob:") {
		t.Fatalf("csp = %s", csp)
	}
}

func TestLibraryAndETag(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodGet, "/api/library", cookie, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("library = %d %s", rr.Code, rr.Body.String())
	}
	etag := rr.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	var body struct {
		Count int `json:"count"`
		Items []struct {
			ID       string `json:"id"`
			Playable string `json:"playable"`
			Folder   string `json:"folder"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Count != 2 || len(body.Items) != 2 {
		t.Fatalf("library = %+v", body)
	}
	for _, it := range body.Items {
		switch it.ID {
		case "":
			t.Fatal("empty id")
		}
		if it.Playable == library.Remux {
			t.Fatal("mkv should be demoted to unsupported without ffmpeg")
		}
	}
	rr = env.do(http.MethodGet, "/api/library", cookie, map[string]string{"If-None-Match": etag})
	if rr.Code != http.StatusNotModified {
		t.Fatalf("etag request = %d", rr.Code)
	}
}

func TestPlaybackAndPrepareWithoutTools(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodGet, "/api/library", cookie, nil)
	var body struct {
		Items []struct {
			ID  string `json:"id"`
			Ext string `json:"ext"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var mp4ID, mkvID string
	for _, it := range body.Items {
		if it.Ext == "mp4" {
			mp4ID = it.ID
		}
		if it.Ext == "mkv" {
			mkvID = it.ID
		}
	}
	if mp4ID == "" || mkvID == "" {
		t.Fatalf("ids missing: %+v", body.Items)
	}

	rr = env.do(http.MethodGet, "/api/media/"+mp4ID+"/playback", cookie, nil)
	var pb media.Playback
	if err := json.Unmarshal(rr.Body.Bytes(), &pb); err != nil {
		t.Fatal(err)
	}
	if pb.Mode != media.ModeDirect || pb.Status != media.StatusReady || pb.Type != "mp4" || pb.URL == "" {
		t.Fatalf("mp4 playback = %+v", pb)
	}

	rr = env.do(http.MethodGet, "/api/media/"+mkvID+"/playback", cookie, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &pb); err != nil {
		t.Fatal(err)
	}
	if pb.Mode != media.ModeUnsupported || pb.Reason != "no_ffmpeg" {
		t.Fatalf("mkv playback = %+v", pb)
	}

	rr = env.do(http.MethodPost, "/api/media/"+mkvID+"/prepare", cookie, nil)
	if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "unsupported") {
		t.Fatalf("prepare = %d %s", rr.Code, rr.Body.String())
	}
	rr = env.do(http.MethodGet, "/api/media/nope/playback", cookie, nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("missing media = %d", rr.Code)
	}
}

func TestRangeStream(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodGet, "/api/library", cookie, nil)
	var body struct {
		Items []struct {
			ID  string `json:"id"`
			Ext string `json:"ext"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, it := range body.Items {
		if it.Ext == "mp4" {
			id = it.ID
		}
	}
	if id == "" {
		t.Fatal("mp4 missing")
	}
	rr = env.do(http.MethodGet, "/api/media/"+id+"/stream", cookie, map[string]string{"Range": "bytes=0-3"})
	if rr.Code != http.StatusPartialContent {
		t.Fatalf("range = %d %s", rr.Code, rr.Body.String())
	}
	if rr.Body.Len() != 4 || rr.Body.Bytes()[0] != 0 || rr.Body.Bytes()[3] != 3 {
		t.Fatalf("range body = %v", rr.Body.Bytes())
	}
	if got := rr.Header().Get("Content-Range"); got != "bytes 0-3/1024" {
		t.Fatalf("content-range = %q", got)
	}
	if rr.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("accept-ranges = %q", rr.Header().Get("Accept-Ranges"))
	}
	if rr.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("type = %q", rr.Header().Get("Content-Type"))
	}
	if rr.Header().Get("ETag") == "" {
		t.Fatal("missing stream ETag")
	}

	rr = env.do(http.MethodHead, "/api/media/"+id+"/stream", cookie, nil)
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 {
		t.Fatalf("head = %d body %d", rr.Code, rr.Body.Len())
	}
	if rr.Header().Get("Content-Length") != "1024" {
		t.Fatalf("head length = %q", rr.Header().Get("Content-Length"))
	}

	rr = env.do(http.MethodGet, "/api/media/"+id+"/stream", nil, nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("stream without session = %d", rr.Code)
	}
}

func TestThumbWithoutTools(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodGet, "/api/library", cookie, nil)
	var body struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) == 0 {
		t.Fatal("no items")
	}
	rr = env.do(http.MethodGet, "/api/media/"+body.Items[0].ID+"/thumb?v=1", cookie, nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("thumb = %d", rr.Code)
	}
}

func TestUnknownAPIIsJSON(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodGet, "/api/nope", cookie, nil)
	if rr.Code != http.StatusNotFound || !strings.Contains(rr.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unknown api = %d %q", rr.Code, rr.Header().Get("Content-Type"))
	}
}

func TestWrongMethodOnMedia(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodPost, "/api/media/x/stream", cookie, nil)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("wrong method = %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestDeletedFileReturns404(t *testing.T) {
	env := newTestEnv(t)
	cookie := env.login(t)
	rr := env.do(http.MethodGet, "/api/library", cookie, nil)
	var body struct {
		Items []struct {
			ID  string `json:"id"`
			Ext string `json:"ext"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var mp4ID string
	for _, it := range body.Items {
		if it.Ext == "mp4" {
			mp4ID = it.ID
		}
	}
	if mp4ID == "" {
		t.Fatal("mp4 missing")
	}
	if err := os.Remove(filepath.Join(env.videos, "电影", "sample.mp4")); err != nil {
		t.Fatal(err)
	}
	rr = env.do(http.MethodGet, "/api/media/"+mp4ID+"/playback", cookie, nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("deleted file playback = %d", rr.Code)
	}
	rr = env.do(http.MethodGet, "/api/media/"+mp4ID+"/stream", cookie, nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("deleted file stream = %d", rr.Code)
	}
}
