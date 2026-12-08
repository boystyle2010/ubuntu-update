package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName = "uu_session"
	csrfCookieName    = "uu_csrf"
	sessionTTL        = 24 * time.Hour
	maxLoginAttempts  = 5
	lockoutDuration   = 5 * time.Minute
)

type sessionData struct {
	Username  string    `json:"username"`
	CSRFToken string    `json:"csrf_token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type loginAttempt struct {
	Count     int
	LockedEnd time.Time
}

var (
	authUsername = func() string {
		if u := strings.TrimSpace(os.Getenv("UPDATE_GUI_USERNAME")); u != "" {
			return u
		}
		return "admin"
	}()
	sessMu   sync.Mutex
	sessions = map[string]sessionData{}

	rateMu   sync.Mutex
	attempts = map[string]*loginAttempt{}
)

func sessionsFile() string { return filepath.Join("data", "sessions.json") }

func loadSessions() {
	b, err := os.ReadFile(sessionsFile())
	if err != nil {
		return
	}
	var loaded map[string]sessionData
	if err := json.Unmarshal(b, &loaded); err != nil {
		return
	}
	now := time.Now()
	sessMu.Lock()
	for k, v := range loaded {
		if now.Before(v.ExpiresAt) {
			sessions[k] = v
		}
	}
	sessMu.Unlock()
}

func saveSessions() {
	sessMu.Lock()
	snap := make(map[string]sessionData, len(sessions))
	now := time.Now()
	for k, v := range sessions {
		if now.Before(v.ExpiresAt) {
			snap[k] = v
		}
	}
	sessMu.Unlock()

	_ = os.MkdirAll("data", 0700)
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(sessionsFile(), b, 0600)
}

func init() {
	loadSessions()
	go func() {
		for range time.Tick(30 * time.Minute) {
			now := time.Now()
			changed := false
			sessMu.Lock()
			for k, v := range sessions {
				if now.After(v.ExpiresAt) {
					delete(sessions, k)
					changed = true
				}
			}
			sessMu.Unlock()
			if changed {
				saveSessions()
			}
		}
	}()
}

func randomToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setAuthCookies(w http.ResponseWriter, r *http.Request, sid, csrf string, maxAge int) {
	secure := isHTTPS(r)
	var exp time.Time
	if maxAge > 0 {
		exp = time.Now().Add(time.Duration(maxAge) * time.Second)
	} else {
		exp = time.Unix(0, 0)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
		Expires:  exp,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrf,
		Path:     "/",
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
		Expires:  exp,
	})
}

func getValidSession(r *http.Request) (sessionData, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return sessionData{}, false
	}
	sessMu.Lock()
	s, ok := sessions[c.Value]
	if !ok || time.Now().After(s.ExpiresAt) {
		if ok {
			delete(sessions, c.Value)
			sessMu.Unlock()
			saveSessions()
			return sessionData{}, false
		}
		sessMu.Unlock()
		return sessionData{}, false
	}
	sessMu.Unlock()
	return s, true
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		next.ServeHTTP(w, r)
	})
}

func requirePageAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if password == "" {
			if _, err := r.Cookie(csrfCookieName); err != nil {
				setAuthCookies(w, r, "", randomToken(24), int(sessionTTL.Seconds()))
			}
			next(w, r)
			return
		}
		if _, ok := getValidSession(r); !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func requireAPIAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if password != "" {
			sess, ok := getValidSession(r)
			if !ok {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "unauthorized"})
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				hdr := r.Header.Get("X-CSRF-Token")
				if hdr == "" || subtle.ConstantTimeCompare([]byte(hdr), []byte(sess.CSRFToken)) != 1 {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusForbidden)
					_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid_csrf"})
					return
				}
			}
		} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
			c, err := r.Cookie(csrfCookieName)
			hdr := r.Header.Get("X-CSRF-Token")
			if err != nil || c.Value == "" || subtle.ConstantTimeCompare([]byte(hdr), []byte(c.Value)) != 1 {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid_csrf"})
				return
			}
		}
		next(w, r)
	}
}

func handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if password == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if _, ok := getValidSession(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	mu.Lock()
	s := state.Settings
	mu.Unlock()

	if s.Theme == "" {
		s.Theme = "system"
	}
	if s.ThemeColor == "" {
		s.ThemeColor = "blue"
	}
	if s.CornerStyle == "" {
		s.CornerStyle = "rounded"
	}
	if s.TextSize == "" {
		s.TextSize = "default"
	}
	if s.Language == "" {
		s.Language = "vi"
	}
	if s.SurfaceOpacity <= 0 {
		s.SurfaceOpacity = 55
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = tmplLogin.Execute(w, map[string]any{
		"Version":        assetVersion,
		"Theme":          s.Theme,
		"ThemeColor":     s.ThemeColor,
		"CornerStyle":    s.CornerStyle,
		"TextSize":       s.TextSize,
		"GlassBlur":      s.GlassBlur,
		"SurfaceOpacity": float64(s.SurfaceOpacity) / 100.0,
		"SoftMode":       s.SoftMode,
		"Language":       s.Language,
	})
}

func handleLoginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	ip := clientIP(r)

	rateMu.Lock()
	att, exists := attempts[ip]
	if exists && time.Now().Before(att.LockedEnd) {
		remain := int(time.Until(att.LockedEnd).Seconds()) + 1
		rateMu.Unlock()
		w.WriteHeader(http.StatusTooManyRequests)
		writeJSON(w, map[string]any{"ok": false, "error": "locked", "retry_after": remain})
		return
	}
	rateMu.Unlock()

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}

	userOK := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Username)), []byte(authUsername)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(req.Password), []byte(password)) == 1

	if !userOK || !passOK {
		rateMu.Lock()
		if !exists || time.Now().After(att.LockedEnd) {
			att = &loginAttempt{}
			attempts[ip] = att
		}
		att.Count++
		locked := false
		if att.Count >= maxLoginAttempts {
			att.LockedEnd = time.Now().Add(lockoutDuration)
			att.Count = 0
			locked = true
		}
		rateMu.Unlock()

		time.Sleep(350 * time.Millisecond)
		w.WriteHeader(http.StatusUnauthorized)
		if locked {
			writeJSON(w, map[string]any{"ok": false, "error": "locked", "retry_after": int(lockoutDuration.Seconds())})
		} else {
			writeJSON(w, map[string]any{"ok": false, "error": "invalid_credentials"})
		}
		return
	}

	rateMu.Lock()
	delete(attempts, ip)
	rateMu.Unlock()

	ttl := sessionTTL
	if req.Remember {
		ttl = 7 * 24 * time.Hour
	}
	sid := randomToken(32)
	csrf := randomToken(24)

	sessMu.Lock()
	sessions[sid] = sessionData{
		Username:  authUsername,
		CSRFToken: csrf,
		ExpiresAt: time.Now().Add(ttl),
	}
	sessMu.Unlock()
	saveSessions()

	setAuthCookies(w, r, sid, csrf, int(ttl.Seconds()))
	addLog("Login succeeded from " + ip)
	writeJSON(w, map[string]any{"ok": true})
}

func handleLogoutAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		sessMu.Lock()
		delete(sessions, c.Value)
		sessMu.Unlock()
		saveSessions()
	}
	setAuthCookies(w, r, "", "", -1)
	writeJSON(w, map[string]any{"ok": true})
}
