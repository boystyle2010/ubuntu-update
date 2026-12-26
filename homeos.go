package main

// Sign-in from Home OS (plan v0.6.0 item 4), same ticket as AppManager Pro
// homeos_link.py and OmniDrive:
//
//	v1.<base64url(JSON {iss: "homeos", user, iat, exp, nonce})>.<base64url(HMAC-SHA256(code, "v1." + middle))>
//
// The link code (hos_…) is shown once (Settings → Sign-in from Home OS) and
// pasted into Home OS. Home OS opens /api/auth/homeos?ticket=…&next=… in its
// frame (same-origin proxy); a good ticket opens a normal session. Tickets live
// ≤ 120 s, clock skew ≤ 30 s, every nonce works once. A bad signature counts
// toward the login lockout like a wrong password.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type homeosLink struct {
	Enabled bool   `json:"enabled"`
	Secret  string `json:"secret"`
	Created string `json:"created"`
}

const (
	ticketMaxLifetime = 120
	ticketSkew        = 30
)

var (
	hlMu   sync.Mutex
	hl     homeosLink
	hlInit bool
	nonces = map[string]int64{} // nonce -> forget after (unix)
)

var errBadSignature = errors.New("bad signature")

func homeosFile() string { return filepath.Join("data", "homeos_link.json") }

func loadHomeosLocked() {
	if hlInit {
		return
	}
	hlInit = true
	var saved homeosLink
	if loadJSON(homeosFile(), &saved) {
		hl = saved
	}
}

func saveHomeosLocked() {
	_ = saveJSON(homeosFile(), hl)
}

// clearHomeosLink drops the link code. A password change calls this so a
// stolen session cannot keep a backdoor that still signs in afterwards.
func clearHomeosLink() bool {
	hlMu.Lock()
	defer hlMu.Unlock()
	loadHomeosLocked()
	if hl.Secret == "" && !hl.Enabled {
		return false
	}
	hl.Secret, hl.Created = "", ""
	hl.Enabled = false
	saveHomeosLocked()
	return true
}

func signTicket(code string, payload map[string]any) string {
	raw, _ := json.Marshal(payload)
	body := base64.RawURLEncoding.EncodeToString(raw)
	m := hmac.New(sha256.New, []byte(code))
	m.Write([]byte("v1." + body))
	return "v1." + body + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// verifyTicket checks a Home OS ticket. errBadSignature = possible guessing.
func verifyTicket(ticket string, now time.Time) error {
	_, err := readTicket(ticket, now)
	return err
}

// readTicket also returns who is signed in at Home OS. This app has one
// account, so the name is only recorded, not compared.
func readTicket(ticket string, now time.Time) (string, error) {
	hlMu.Lock()
	loadHomeosLocked()
	cfg := hl
	hlMu.Unlock()
	if !cfg.Enabled || cfg.Secret == "" {
		return "", errors.New("sign-in from Home OS is off")
	}
	parts := strings.Split(ticket, ".")
	if len(ticket) > 2048 || len(parts) != 3 || parts[0] != "v1" {
		return "", errBadSignature
	}
	m := hmac.New(sha256.New, []byte(cfg.Secret))
	m.Write([]byte("v1." + parts[1]))
	got, err1 := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[2], "="))
	raw, err2 := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err1 != nil || err2 != nil || !hmac.Equal(m.Sum(nil), got) {
		return "", errBadSignature
	}
	var d struct {
		Iss   string `json:"iss"`
		User  string `json:"user"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
		Nonce string `json:"nonce"`
	}
	if json.Unmarshal(raw, &d) != nil || d.Iss != "homeos" {
		return "", errors.New("wrong issuer")
	}
	n := now.Unix()
	if d.Exp <= d.Iat || d.Exp-d.Iat > ticketMaxLifetime || d.Iat > n+ticketSkew || n > d.Exp+ticketSkew || len(d.Nonce) < 16 || len(d.Nonce) > 128 {
		return "", errors.New("ticket expired")
	}
	hlMu.Lock()
	defer hlMu.Unlock()
	for k, v := range nonces {
		if v < n {
			delete(nonces, k)
		}
	}
	if _, used := nonces[d.Nonce]; used {
		return "", errors.New("ticket already used")
	}
	nonces[d.Nonce] = d.Exp + ticketSkew
	return strings.ToValidUTF8(d.User[:min(len(d.User), 64)], ""), nil
}

// safeNext keeps the redirect inside Ubuntu Update (no other host, no API path).
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") ||
		strings.HasPrefix(next, "/api/") || len(next) > 1024 || strings.ContainsAny(next, "\r\n\t") {
		return "/"
	}
	return next
}

// handleHomeosSSO: GET /api/auth/homeos?ticket&next (public).
func handleHomeosSSO(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	next := safeNext(r.URL.Query().Get("next"))
	ip := clientIP(r)
	fail := func() {
		q := ""
		if u, err := url.Parse(next); err == nil && u.RawQuery != "" {
			q = "?" + u.RawQuery
		}
		http.Redirect(w, r, "/login"+q, http.StatusFound)
	}
	// Counted apart from the sign-in page: this is a plain link, so any web page
	// could load it with bad tickets and lock its visitor out.
	g, _ := beginGuess("ticket", ip)
	if g == nil || authUnusable() {
		fail()
		return
	}
	defer g.release()
	hosUser, err := readTicket(r.URL.Query().Get("ticket"), time.Now())
	if err != nil {
		if errors.Is(err, errBadSignature) {
			g.fail()
		}
		addLog("Sign-in from Home OS refused: " + err.Error())
		audit("", "homeos_sso_failed", err.Error(), ip)
		fail()
		return
	}
	credMu.Lock()
	user := creds.Username
	credMu.Unlock()
	createSession(w, r, user, false, "homeos")
	audit(user, "login_homeos", hosUser, ip)
	addLog("Signed in from Home OS (" + ip + ")")
	http.Redirect(w, r, next, http.StatusFound)
}

// handleHomeosLink: GET → {enabled, has_secret, created}; POST {enabled} saves;
// POST {action: "new_secret"} returns a new code once; {action: "clear"} removes it.
func handleHomeosLink(w http.ResponseWriter, r *http.Request) {
	hlMu.Lock()
	loadHomeosLocked()
	pub := func() map[string]any {
		return map[string]any{"ok": true, "enabled": hl.Enabled, "has_secret": hl.Secret != "", "created": hl.Created}
	}
	if r.Method == http.MethodGet {
		out := pub()
		hlMu.Unlock()
		writeJSON(w, out)
		return
	}
	hlMu.Unlock()
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !isSessionRequest(r) {
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "session_only"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var in struct {
		Action          string `json:"action"`
		Enabled         *bool  `json:"enabled"`
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	// Turning it off is always possible. Everything else needs the password.
	off := in.Action == "" && (in.Enabled == nil || !*in.Enabled)
	if in.Action == "new_secret" {
		if rejectIfDefaultPassword(w) || !checkCurrentPassword(w, r, in.CurrentPassword) {
			return
		}
	} else if !off && !confirmPassword(w, r, in.CurrentPassword) {
		return
	}
	user, ip := sessionUser(r), clientIP(r)
	hlMu.Lock()
	defer hlMu.Unlock()
	switch in.Action {
	case "new_secret":
		hl.Secret = "hos_" + base64.RawURLEncoding.EncodeToString([]byte(randomToken(24)))[:43]
		hl.Created = time.Now().Format("02/01/2006 15:04")
		hl.Enabled = true
		saveHomeosLocked()
		endHomeosSessions(r)
		audit(user, "homeos_code_new", "", ip)
		out := map[string]any{"ok": true, "enabled": hl.Enabled, "has_secret": true, "created": hl.Created, "secret": hl.Secret}
		writeJSON(w, out)
		return
	case "clear":
		hl.Secret, hl.Created = "", ""
		saveHomeosLocked()
		endHomeosSessions(r)
		audit(user, "homeos_code_clear", "", ip)
	default:
		if in.Enabled != nil {
			hl.Enabled = *in.Enabled
			saveHomeosLocked()
			if !hl.Enabled {
				endHomeosSessions(r)
			}
			audit(user, map[bool]string{true: "homeos_on", false: "homeos_off"}[hl.Enabled], "", ip)
		}
	}
	writeJSON(w, map[string]any{"ok": true, "enabled": hl.Enabled, "has_secret": hl.Secret != "", "created": hl.Created})
}
