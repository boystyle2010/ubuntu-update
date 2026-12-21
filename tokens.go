package main

// Read-only API tokens (plan v0.6.0 item 6): "uu_…", only the SHA-256 is kept
// (data/tokens.json). A token may call a few GET endpoints (Home OS, Home
// Assistant, Uptime Kuma): GET /api/v1/status is made for them.

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type apiToken struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Hash     string `json:"hash"`
	Prefix   string `json:"prefix"` // first characters, to recognise it
	Created  string `json:"created"`
	LastUsed string `json:"last_used,omitempty"`
	LastIP   string `json:"last_ip,omitempty"`
}

type tokenNameKey struct{}

var (
	tokMu     sync.Mutex
	tokens    []apiToken
	tokLoaded bool
	// GET endpoints a read-only token may call.
	tokenPaths = map[string]bool{"/api/v1/status": true, "/api/status": true, "/api/packages/installed": true}
)

func tokensFile() string { return filepath.Join("data", "tokens.json") }

func loadTokensLocked() {
	if tokLoaded {
		return
	}
	tokLoaded = true
	if b, err := os.ReadFile(tokensFile()); err == nil {
		_ = json.Unmarshal(b, &tokens)
	}
	if tokens == nil {
		tokens = []apiToken{}
	}
}

func saveTokensLocked() {
	_ = os.MkdirAll("data", 0700)
	if b, err := json.MarshalIndent(tokens, "", "  "); err == nil {
		_ = os.WriteFile(tokensFile(), b, 0600)
	}
}

func hashToken(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// tokenAuth checks a Bearer token. It returns the request with the token name
// in its context, or ok=false.
func tokenAuth(r *http.Request) (*http.Request, bool) {
	t := bearerToken(r)
	if !strings.HasPrefix(t, "uu_") || len(t) > 200 {
		return r, false
	}
	h := hashToken(t)
	tokMu.Lock()
	defer tokMu.Unlock()
	loadTokensLocked()
	for i := range tokens {
		if subtle.ConstantTimeCompare([]byte(tokens[i].Hash), []byte(h)) == 1 {
			now := time.Now().Format("02/01/2006 15:04")
			if tokens[i].LastUsed != now {
				tokens[i].LastUsed, tokens[i].LastIP = now, clientIP(r)
				saveTokensLocked()
			}
			return r.WithContext(context.WithValue(r.Context(), tokenNameKey{}, tokens[i].Name)), true
		}
	}
	return r, false
}

// isSessionRequest: a browser session (or login off), never a token.
func isSessionRequest(r *http.Request) bool {
	if _, ok := r.Context().Value(tokenNameKey{}).(string); ok {
		return false
	}
	if !isAuthEnabled() {
		return true
	}
	_, ok := getValidSession(r)
	return ok
}

func handleTokens(w http.ResponseWriter, r *http.Request) {
	if !isSessionRequest(r) {
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "session_only"})
		return
	}
	list := func() []map[string]any {
		out := []map[string]any{}
		for _, t := range tokens {
			out = append(out, map[string]any{"id": t.ID, "name": t.Name, "prefix": t.Prefix, "created": t.Created, "last_used": t.LastUsed, "last_ip": t.LastIP})
		}
		return out
	}
	tokMu.Lock()
	loadTokensLocked()
	if r.Method == http.MethodGet {
		out := list()
		tokMu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "tokens": out})
		return
	}
	tokMu.Unlock()
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var in struct {
		Action          string `json:"action"` // create | delete
		Name            string `json:"name"`
		ID              string `json:"id"`
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	if in.Action == "create" {
		if rejectIfDefaultPassword(w) {
			return
		}
		if !checkCurrentPassword(w, r, in.CurrentPassword) {
			return
		}
	}
	user, ip := sessionUser(r), clientIP(r)
	tokMu.Lock()
	defer tokMu.Unlock()
	switch in.Action {
	case "create":
		name := strings.TrimSpace(in.Name)
		if name == "" || len(name) > 40 {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"ok": false, "error": "bad_name"})
			return
		}
		if len(tokens) >= 20 {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"ok": false, "error": "too_many"})
			return
		}
		plain := "uu_" + base64.RawURLEncoding.EncodeToString([]byte(randomToken(30)))[:40]
		tokens = append(tokens, apiToken{ID: randomToken(6), Name: name, Hash: hashToken(plain), Prefix: plain[:7], Created: time.Now().Format("02/01/2006 15:04")})
		saveTokensLocked()
		audit(user, "token_create", name, ip)
		writeJSON(w, map[string]any{"ok": true, "token": plain, "tokens": list()})
	case "delete":
		kept := tokens[:0]
		for _, t := range tokens {
			if t.ID != in.ID {
				kept = append(kept, t)
			} else {
				audit(user, "token_delete", t.Name, ip)
			}
		}
		tokens = kept
		saveTokensLocked()
		writeJSON(w, map[string]any{"ok": true, "tokens": list()})
	default:
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_action"})
	}
}

// handleV1Status: GET /api/v1/status — small summary for dashboards / monitors.
func handleV1Status(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	updating := state.Updating
	var prog any
	if state.Progress != nil && (state.Progress.Active || state.Progress.FinishedAt > time.Now().Add(-time.Hour).Unix()) {
		prog = state.Progress
	}
	writeJSON(w, map[string]any{
		"app":             "ubuntu-update",
		"version":         state.AppVersion,
		"host":            state.Host,
		"updates":         len(state.Packages),
		"security":        state.SecurityCount,
		"held":            len(state.Held),
		"reboot_required": state.RebootRequired,
		"last_check":      state.LastCheck,
		"last_check_ok":   state.LastCheckOK,
		"checking":        state.Checking,
		"updating":        updating,
		"progress":        prog,
		"disk_free_bytes": state.DiskFreeBytes,
		"kernel":          state.Kernel,
		"release_upgrade": state.ReleaseUpgrade,
		"app_update":      state.AppUpdateAvail,
		"next_auto_run":   state.NextAutoRun,
	})
}
