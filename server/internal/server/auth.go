package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"net/http"
	"strings"
	"time"
)

const sessionCookie = "pm_session"

var tokenEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return tokenEncoding.EncodeToString(b), nil
}

func newSessionID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Token returns the current startup token.
func (s *Server) Token() string {
	v := s.token.Load()
	if v == nil {
		return ""
	}
	return v.(string)
}

// ResetToken replaces the token and invalidates every session. Existing
// phones receive 401 on their next request and must scan again.
func (s *Server) ResetToken() (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	s.token.Store(token)
	s.mu.Lock()
	s.sessions = map[string]time.Time{}
	s.mu.Unlock()
	return token, nil
}

func (s *Server) tokenValid(candidate string) bool {
	token := s.Token()
	if token == "" || candidate == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1
}

func (s *Server) createSession() (string, error) {
	id, err := newSessionID()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.sessions[id] = time.Now()
	s.mu.Unlock()
	return id, nil
}

func (s *Server) sessionValid(id string) bool {
	if id == "" {
		return false
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	last, ok := s.sessions[id]
	if !ok {
		return false
	}
	if now.Sub(last) > s.sessionTTL {
		delete(s.sessions, id)
		return false
	}
	s.sessions[id] = now
	return true
}

func (s *Server) deleteSession(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

func (s *Server) expireSessions() {
	cutoff := time.Now().Add(-s.sessionTTL)
	s.mu.Lock()
	for id, last := range s.sessions {
		if last.Before(cutoff) {
			delete(s.sessions, id)
		}
	}
	s.mu.Unlock()
}

func (s *Server) setSessionCookie(w http.ResponseWriter, id string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    id,
		Path:     "/",
		MaxAge:   int(s.sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) requestSessionID(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// requireSession enforces the HttpOnly session for everything except the SPA
// shell, assets and the two auth endpoints.
func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.sessionValid(s.requestSessionID(r)) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "session_expired")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isPublicPath(p string) bool {
	if p == "/" || p == "/watch" || strings.HasPrefix(p, "/watch/") {
		return true
	}
	if strings.HasPrefix(p, "/assets/") {
		return true
	}
	switch p {
	case "/favicon.ico", "/favicon.svg", "/favicon.png",
		"/api/auth/status", "/api/auth/logout":
		return true
	}
	return false
}

func (s *Server) hasValidSession(r *http.Request) bool {
	return s.sessionValid(s.requestSessionID(r))
}
