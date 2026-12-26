package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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
	pbkdf2Iterations  = 600000
	otpTokenTTL       = 3 * time.Minute
)

type authConfig struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	TOTPEnabled  bool   `json:"totp_enabled"`
	TOTPSecret   string `json:"totp_secret,omitempty"`
	LastTOTPStep int64  `json:"last_totp_step,omitempty"`
	// SHA-256 of the unused 2FA backup codes (one-time, plan v0.6.0 item 8)
	BackupCodes []string `json:"backup_codes,omitempty"`
}

type sessionData struct {
	Username  string    `json:"username"`
	Via       string    `json:"via,omitempty"` // "" = password, "homeos"
	CSRFToken string    `json:"csrf_token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type pendingOTPLogin struct {
	Fails     int
	Username  string
	Remember  bool
	IP        string
	ExpiresAt time.Time
}

var (
	userRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,32}$`)

	credMu       sync.Mutex
	creds        authConfig
	authBroken   string     // why data/auth.json cannot be used ("" = fine), see readAuthFile
	authSaveMu   sync.Mutex // one change of creds at a time; taken before credMu
	pendingSetup string     // temporary TOTP secret awaiting verification

	sessMu      sync.Mutex
	sessions    = map[string]sessionData{}
	otpSessions = map[string]pendingOTPLogin{}

	rateMu   sync.Mutex
	attempts = map[string]*loginAttempt{}
)

// ---------- PBKDF2-HMAC-SHA256 (Pure Go stdlib, OWASP-compliant) ----------

func pbkdf2SHA256(pass, salt []byte, iter, keyLen int) []byte {
	prf := func(data []byte) []byte {
		h := hmac.New(sha256.New, pass)
		h.Write(data)
		return h.Sum(nil)
	}
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	for block := 1; block <= numBlocks; block++ {
		buf := make([]byte, len(salt)+4)
		copy(buf, salt)
		binary.BigEndian.PutUint32(buf[len(salt):], uint32(block))
		u := prf(buf)
		out := make([]byte, len(u))
		copy(out, u)
		for i := 1; i < iter; i++ {
			u = prf(u)
			for j := range out {
				out[j] ^= u[j]
			}
		}
		dk = append(dk, out...)
	}
	return dk[:keyLen]
}

func hashPassword(plain string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	dk := pbkdf2SHA256([]byte(plain), salt, pbkdf2Iterations, 32)
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s", pbkdf2Iterations, hex.EncodeToString(salt), hex.EncodeToString(dk))
}

// A stored hash outside these limits was not written by this app. Without the
// key length check an empty key matched every password, and without the upper
// iteration limit one sign-in could keep a CPU busy for hours.
const (
	minHashIterations = 10000
	maxHashIterations = 2000000
	hashKeyLen        = 32
)

func parsePasswordHash(encoded string) (iter int, salt, key []byte, ok bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return 0, nil, nil, false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < minHashIterations || iter > maxHashIterations {
		return 0, nil, nil, false
	}
	salt, err = hex.DecodeString(parts[2])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return 0, nil, nil, false
	}
	key, err = hex.DecodeString(parts[3])
	if err != nil || len(key) != hashKeyLen {
		return 0, nil, nil, false
	}
	return iter, salt, key, true
}

func verifyPassword(plain, encoded string) bool {
	iter, salt, expected, ok := parsePasswordHash(encoded)
	if !ok {
		return false
	}
	return subtle.ConstantTimeCompare(pbkdf2SHA256([]byte(plain), salt, iter, hashKeyLen), expected) == 1
}

// ---------- TOTP (RFC 6238, 6 digits, 30s period) ----------

func generateTOTPSecret() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}

func totpAt(secret string, counter int64) (string, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", code), nil
}

func verifyTOTPCode(secret, input string, lastStep int64) (int64, bool) {
	code := strings.ReplaceAll(strings.TrimSpace(input), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	nowStep := time.Now().Unix() / 30
	for _, delta := range []int64{-1, 0, 1} {
		step := nowStep + delta
		if step <= lastStep {
			continue
		}
		expected, err := totpAt(secret, step)
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// ---------- Auth & Session Persistence ----------

func authFile() string     { return filepath.Join("data", "auth.json") }
func sessionsFile() string { return filepath.Join("data", "sessions.json") }

// isAuthEnabled is also true while data/auth.json is damaged: the app then
// refuses everybody instead of opening without a password.
func isAuthEnabled() bool {
	credMu.Lock()
	defer credMu.Unlock()
	return creds.PasswordHash != "" || authBroken != ""
}

// authUnusable reports that data/auth.json is there but cannot be used.
func authUnusable() bool {
	credMu.Lock()
	defer credMu.Unlock()
	return authBroken != ""
}

var errAuthOff = errors.New("no password is set")

// writeAuthFile stores c. Data without a usable password is never written: the
// next start would refuse the file.
func writeAuthFile(c authConfig) error {
	if _, _, _, ok := parsePasswordHash(c.PasswordHash); !ok {
		return errAuthOff
	}
	return saveJSON(authFile(), c)
}

// changeAuth applies change to a copy of the sign-in data and stores it. The
// running copy changes only once the file is written, so a refused or failed
// change leaves nothing behind.
func changeAuth(change func(c *authConfig)) error {
	authSaveMu.Lock()
	defer authSaveMu.Unlock()
	credMu.Lock()
	next, broken := creds, authBroken
	credMu.Unlock()
	if broken != "" {
		return errors.New(broken)
	}
	next.BackupCodes = append([]string(nil), next.BackupCodes...)
	change(&next)
	if err := writeAuthFile(next); err != nil {
		return err
	}
	credMu.Lock()
	creds = next
	credMu.Unlock()
	return nil
}

// authChangeFailed answers a request whose changeAuth failed.
func authChangeFailed(w http.ResponseWriter, err error) {
	if errors.Is(err, errAuthOff) {
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "auth_off"})
		return
	}
	w.WriteHeader(http.StatusInternalServerError)
	writeJSON(w, map[string]any{"ok": false, "error": "save_failed"})
}

// readAuthFile loads data/auth.json. found is false only when there is no such
// file. Anything else that is not complete sign-in data is an error.
func readAuthFile() (c authConfig, found bool, err error) {
	b, err := os.ReadFile(authFile())
	if errors.Is(err, fs.ErrNotExist) {
		return c, false, nil
	}
	if err != nil {
		return c, true, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, true, err
	}
	if c.Username == "" {
		return c, true, errors.New("no username")
	}
	if _, _, _, ok := parsePasswordHash(c.PasswordHash); !ok {
		return c, true, errors.New("no usable password hash")
	}
	if c.TOTPEnabled && c.TOTPSecret == "" {
		return c, true, errors.New("2FA is on but its secret is missing")
	}
	return c, true, nil
}

// initAuthConfig loads the account. The environment only creates it: once
// data/auth.json exists, a damaged file locks the app. Falling back would bring
// the (public) sample password back, or switch sign-in off for everybody.
func initAuthConfig() {
	envUser := strings.TrimSpace(os.Getenv("UPDATE_GUI_USERNAME"))
	if envUser == "" {
		envUser = "admin"
	}
	envPass := os.Getenv("UPDATE_GUI_PASSWORD")
	reset := os.Getenv("RESET_AUTH") == "1"
	if reset && envPass == "" {
		log.Println("RESET_AUTH=1 ignored: set UPDATE_GUI_PASSWORD to the new password as well.")
		reset = false
	}

	set := func(c authConfig, broken string) {
		credMu.Lock()
		creds, authBroken = c, broken
		credMu.Unlock()
	}
	if !reset {
		c, found, err := readAuthFile()
		if err != nil {
			set(authConfig{Username: envUser}, err.Error())
			log.Printf("data/auth.json cannot be used (%v). Sign-in is blocked. Restore the file from a backup, or start once with RESET_AUTH=1 and a new UPDATE_GUI_PASSWORD.", err)
			return
		}
		if found {
			set(c, "")
			return
		}
	}
	c := authConfig{Username: envUser}
	if envPass != "" {
		c.PasswordHash = hashPassword(envPass)
		_ = writeAuthFile(c)
	}
	set(c, "")
}

// The password printed in docker-compose.yml is public: warn while it is in use.
const documentedDefaultPassword = "doi-mat-khau-nay-di"

func refreshDefaultPasswordFlag() {
	credMu.Lock()
	hash := creds.PasswordHash
	credMu.Unlock()
	weak := hash != "" && verifyPassword(documentedDefaultPassword, hash)
	mu.Lock()
	state.DefaultPassword = weak
	mu.Unlock()
}

func loadSessions() {
	var loaded map[string]sessionData
	if !loadJSON(sessionsFile(), &loaded) {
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
	_ = saveFile(sessionsFile(), func() ([]byte, error) {
		sessMu.Lock()
		defer sessMu.Unlock()
		snap := make(map[string]sessionData, len(sessions))
		now := time.Now()
		for k, v := range sessions {
			if now.Before(v.ExpiresAt) {
				snap[k] = v
			}
		}
		return json.MarshalIndent(snap, "", "  ")
	})
}

func init() {
	removeStaleTemps()
	initAuthConfig()
	loadSessions()
	go func() {
		for range time.Tick(5 * time.Minute) {
			now := time.Now()
			changed := false
			sessMu.Lock()
			for k, v := range sessions {
				if now.After(v.ExpiresAt) {
					delete(sessions, k)
					changed = true
				}
			}
			for k, v := range otpSessions {
				if now.After(v.ExpiresAt) {
					delete(otpSessions, k)
				}
			}
			sessMu.Unlock()
			sweepAttempts(now)
			if changed {
				saveSessions()
			}
		}
	}()
}

// ---------- Helpers & Middlewares ----------

func randomToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// trustedProxies lists the reverse proxies (TRUSTED_PROXIES, comma separated
// IPs or CIDRs) whose X-Forwarded-For / X-Forwarded-Proto headers are believed.
// Without it those headers are ignored: anyone could otherwise send a fake
// X-Forwarded-For on every request and never hit the login lockout.
var trustedProxies = parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))

func parseTrustedProxies(v string) []*net.IPNet {
	var out []*net.IPNet
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			if ip := net.ParseIP(part); ip != nil {
				if ip.To4() != nil {
					part += "/32"
				} else {
					part += "/128"
				}
			}
		}
		if _, n, err := net.ParseCIDR(part); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func fromTrustedProxy(r *http.Request) bool {
	ip := net.ParseIP(remoteHost(r))
	if ip == nil {
		return false
	}
	for _, n := range trustedProxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	if fromTrustedProxy(r) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			// Right-most entry = the address the trusted proxy actually saw.
			parts := strings.Split(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	return remoteHost(r)
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return fromTrustedProxy(r) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// sameOrigin rejects cross-site state-changing requests (defence in depth on top
// of the CSRF token; also stops login CSRF and DNS-rebinding style posts).
func sameOrigin(r *http.Request) bool {
	// Modern browsers say where the request came from. This also works behind
	// a reverse proxy that rewrites the Host header.
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return true
	case "cross-site", "same-site":
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // non-browser client (curl); still needs session + CSRF token
	}
	u, err := url.Parse(origin)
	if err != nil || origin == "null" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" && fromTrustedProxy(r) {
		return strings.EqualFold(u.Host, strings.TrimSpace(strings.Split(fh, ",")[0]))
	}
	return false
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
		SameSite: http.SameSiteStrictMode,
		MaxAge:   maxAge,
		Expires:  exp,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrf,
		Path:     "/",
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   maxAge,
		Expires:  exp,
	})
}

func getValidSession(r *http.Request) (sessionData, bool) {
	if authUnusable() {
		return sessionData{}, false
	}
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

// sessionID is the session cookie of the request, "" without one.
func sessionID(r *http.Request) string {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		return c.Value
	}
	return ""
}

// endHomeosSessions signs out everyone who came in with a Home OS ticket,
// except the session making this request. Used when the link code is replaced,
// removed or turned off: sessions opened with it must not outlive it.
func endHomeosSessions(r *http.Request) {
	cur, ended := sessionID(r), false
	sessMu.Lock()
	for sid, s := range sessions {
		if s.Via == "homeos" && sid != cur {
			delete(sessions, sid)
			ended = true
		}
	}
	sessMu.Unlock()
	if ended {
		saveSessions()
		closeOrphanTerminals()
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=(), payment=(), usb=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		// All scripts, styles and fonts are served by this app (no CDN). Inline
		// handlers are still used by the UI, hence 'unsafe-inline' for scripts.
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; "+
			"style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; "+
			"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; manifest-src 'self'; worker-src 'self'")
		if isHTTPS(r) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions && !sameOrigin(r) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "bad_origin"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requirePageAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAuthEnabled() {
			if _, err := r.Cookie(csrfCookieName); err != nil {
				setAuthCookies(w, r, "", randomToken(24), int(sessionTTL.Seconds()))
			}
			next(w, r)
			return
		}
		if _, ok := getValidSession(r); !ok {
			target := "/login"
			if r.URL.RawQuery != "" && len(r.URL.RawQuery) < 512 {
				target += "?" + r.URL.RawQuery // keep ?embed=homeos… through the sign-in page
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func requireAPIAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		refuse := func(code int, body map[string]any) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(code)
			body["ok"] = false
			_ = json.NewEncoder(w).Encode(body)
		}
		if authUnusable() {
			// 401 sends an open dashboard to the sign-in page, which explains it.
			refuse(http.StatusUnauthorized, map[string]any{"error": "auth_broken"})
			return
		}
		if bearerToken(r) != "" {
			// Read-only API token: a few GET endpoints only, never with a cookie session.
			r2, ok := tokenAuth(r)
			if !ok {
				g, retry := beginGuess("token", clientIP(r))
				if g == nil {
					refuse(http.StatusTooManyRequests, map[string]any{"error": "locked", "retry_after": retry})
					return
				}
				g.fail()
				refuse(http.StatusUnauthorized, map[string]any{"error": "invalid_token"})
				return
			}
			if r.Method != http.MethodGet || !tokenPaths[r.URL.Path] {
				refuse(http.StatusForbidden, map[string]any{"error": "token_read_only"})
				return
			}
			next(w, r2)
			return
		}
		if isAuthEnabled() {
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

// ---------- Login / Logout Handlers ----------

func handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if !isAuthEnabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if _, ok := getValidSession(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	data := pageData(r)
	data["AuthBroken"] = authUnusable()
	_ = tmplLogin.Execute(w, data)
}

func issueSession(w http.ResponseWriter, r *http.Request, username string, remember bool, ip string) {
	createSession(w, r, username, remember, "")
	addLog("Login succeeded from " + ip)
	audit(username, "login", "", ip)
	writeJSON(w, map[string]any{"ok": true})
}

// createSession stores a new session and sets its cookies.
func createSession(w http.ResponseWriter, r *http.Request, username string, remember bool, via string) {
	ttl := sessionTTL
	if remember {
		ttl = 7 * 24 * time.Hour
	}
	sid := randomToken(32)
	csrf := randomToken(24)

	sessMu.Lock()
	sessions[sid] = sessionData{
		Username:  username,
		Via:       via,
		CSRFToken: csrf,
		ExpiresAt: time.Now().Add(ttl),
	}
	sessMu.Unlock()
	saveSessions()

	setAuthCookies(w, r, sid, csrf, int(ttl.Seconds()))
}

func handleLoginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	ip := clientIP(r)

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
		OTPToken string `json:"otp_token"`
		OTPCode  string `json:"otp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}

	if authUnusable() {
		w.WriteHeader(http.StatusServiceUnavailable)
		writeJSON(w, map[string]any{"ok": false, "error": "auth_broken"})
		return
	}
	g, wait := beginGuess("", ip)
	if g == nil {
		tooManyGuesses(w, wait)
		return
	}
	defer g.release()

	// Step 2: Verify TOTP code
	if req.OTPToken != "" {
		// Count the try on the ticket before checking it (at most 3 per ticket:
		// after that the password step has to be repeated).
		sessMu.Lock()
		pend, ok := otpSessions[req.OTPToken]
		if !ok || time.Now().After(pend.ExpiresAt) || pend.IP != ip || pend.Fails >= 3 {
			delete(otpSessions, req.OTPToken)
			sessMu.Unlock()
			w.WriteHeader(http.StatusUnauthorized)
			writeJSON(w, map[string]any{"ok": false, "error": "otp_expired"})
			return
		}
		pend.Fails++
		otpSessions[req.OTPToken] = pend
		sessMu.Unlock()

		valid, usedBackup := useSecondFactor(req.OTPCode)
		if !valid {
			if pend.Fails >= 3 {
				sessMu.Lock()
				delete(otpSessions, req.OTPToken)
				sessMu.Unlock()
			}
			wrongGuess(w, g, http.StatusUnauthorized, "invalid_otp")
			return
		}
		if usedBackup {
			audit(pend.Username, "login_backup_code", "", ip)
		}

		sessMu.Lock()
		delete(otpSessions, req.OTPToken)
		sessMu.Unlock()
		g.clear()

		issueSession(w, r, pend.Username, pend.Remember, ip)
		return
	}

	// Step 1: Verify Username + PBKDF2 Password
	credMu.Lock()
	cUser := creds.Username
	cHash := creds.PasswordHash
	totpOn := creds.TOTPEnabled && creds.TOTPSecret != ""
	credMu.Unlock()

	userOK := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Username)), []byte(cUser)) == 1
	passOK, busy := checkPassword(r.Context(), req.Password, cHash)
	if busy {
		serverBusy(w)
		return
	}

	if !userOK || !passOK {
		audit(strings.TrimSpace(req.Username), "login_failed", "", ip)
		wrongGuess(w, g, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	if totpOn {
		// Do NOT clear the failure counter yet: otherwise someone who knows the
		// password could alternate password / OTP guesses without ever being locked.
		tok := randomToken(24)
		sessMu.Lock()
		otpSessions[tok] = pendingOTPLogin{
			Username:  cUser,
			Remember:  req.Remember,
			IP:        ip,
			ExpiresAt: time.Now().Add(otpTokenTTL),
		}
		sessMu.Unlock()
		writeJSON(w, map[string]any{"ok": false, "require_otp": true, "otp_token": tok})
		return
	}

	g.clear()

	issueSession(w, r, cUser, req.Remember, ip)
}

func tooManyGuesses(w http.ResponseWriter, wait int) {
	w.WriteHeader(http.StatusTooManyRequests)
	writeJSON(w, map[string]any{"ok": false, "error": "locked", "retry_after": wait})
}

// wrongGuess counts the failure at once, then answers after a short delay.
func wrongGuess(w http.ResponseWriter, g *guess, status int, code string) {
	locked, retry := g.fail()
	time.Sleep(350 * time.Millisecond)
	w.WriteHeader(status)
	if locked {
		writeJSON(w, map[string]any{"ok": false, "error": "locked", "retry_after": retry})
	} else {
		writeJSON(w, map[string]any{"ok": false, "error": code})
	}
}

func serverBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	w.WriteHeader(http.StatusServiceUnavailable)
	writeJSON(w, map[string]any{"ok": false, "error": "server_busy"})
}

func handleLogoutAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	audit(sessionUser(r), "logout", "", clientIP(r))
	if sid := sessionID(r); sid != "" {
		sessMu.Lock()
		delete(sessions, sid)
		sessMu.Unlock()
		saveSessions()
		closeOrphanTerminals()
	}
	setAuthCookies(w, r, "", "", -1)
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- Account Security APIs (Change Credentials & 2FA OTP) ----------

// checkCurrentPassword re-verifies the password for sensitive changes. Wrong
// guesses count toward the same per-IP lockout as the login page, so a stolen
// session cookie cannot be used to brute-force the password.
//
// Without a password there is nothing to confirm, so the change is refused.
// Accepting it let any visitor choose the first password, sign in with it and
// open a root terminal. The first password comes from UPDATE_GUI_PASSWORD.
func checkCurrentPassword(w http.ResponseWriter, r *http.Request, pass string) bool {
	credMu.Lock()
	hash := creds.PasswordHash
	credMu.Unlock()
	if hash == "" {
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "auth_off"})
		return false
	}
	if pass == "" {
		// Nothing was guessed: the page asks for the password and sends again.
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "password_required"})
		return false
	}
	g, wait := beginGuess("", clientIP(r))
	if g == nil {
		tooManyGuesses(w, wait)
		return false
	}
	defer g.release()
	ok, busy := checkPassword(r.Context(), pass, hash)
	if busy {
		serverBusy(w)
		return false
	}
	if !ok {
		// 403, not 401: the session is fine, only the typed password is wrong
		// (a 401 makes the browser sign out).
		wrongGuess(w, g, http.StatusForbidden, "wrong_password")
		return false
	}
	return true
}

// confirmPassword guards changes that outlive the session or send data out
// (schedule, notifications, tokens, Home OS link). An app run without sign-in
// has no password to ask for, and its visitors can do all of this anyway.
func confirmPassword(w http.ResponseWriter, r *http.Request, pass string) bool {
	return !isAuthEnabled() || checkCurrentPassword(w, r, pass)
}

// usingDefaultPassword is true while the password published in
// docker-compose.yml is still the one that signs in.
func usingDefaultPassword() bool {
	credMu.Lock()
	hash := creds.PasswordHash
	credMu.Unlock()
	return hash != "" && verifyPassword(documentedDefaultPassword, hash)
}

// rejectIfDefaultPassword blocks host changes until that public password is
// replaced. Login and the password-change page stay available.
func rejectIfDefaultPassword(w http.ResponseWriter) bool {
	if !usingDefaultPassword() {
		return false
	}
	w.WriteHeader(http.StatusForbidden)
	writeJSON(w, map[string]any{"ok": false, "error": "default_password"})
	return true
}

func handleAuthInfo(w http.ResponseWriter, r *http.Request) {
	credMu.Lock()
	u := creds.Username
	totp := creds.TOTPEnabled
	enabled := creds.PasswordHash != ""
	left := len(creds.BackupCodes)
	credMu.Unlock()
	writeJSON(w, map[string]any{
		"ok":           true,
		"username":     u,
		"totp_enabled": totp,
		"auth_enabled": enabled,
		"backup_left":  left,
	})
}

func handleAuthCredentials(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewUsername     string `json:"new_username"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}

	if !checkCurrentPassword(w, r, req.CurrentPassword) {
		return
	}
	newUser := strings.TrimSpace(req.NewUsername)
	if newUser != "" && !userRe.MatchString(newUser) {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "invalid_username"})
		return
	}
	passChanged := req.NewPassword != ""
	newHash := ""
	if passChanged {
		if len(req.NewPassword) < 8 || len(req.NewPassword) > 256 {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"ok": false, "error": "weak_password"})
			return
		}
		newHash = hashPassword(req.NewPassword)
	}
	finalUser := ""
	if err := changeAuth(func(c *authConfig) {
		if newUser != "" {
			c.Username = newUser
		}
		if passChanged {
			c.PasswordHash = newHash
		}
		finalUser = c.Username
	}); err != nil {
		authChangeFailed(w, err)
		return
	}
	mu.Lock()
	state.AuthEnabled = isAuthEnabled()
	mu.Unlock()
	refreshDefaultPasswordFlag()

	// The Home OS link code is a full sign-in that would otherwise keep working.
	if passChanged && clearHomeosLink() {
		audit(finalUser, "homeos_code_clear", "password_change", clientIP(r))
	}
	endOtherSessions(r, finalUser)

	addLog("Account credentials updated (PBKDF2-SHA256).")
	if passChanged {
		audit(finalUser, "password_change", "", clientIP(r))
	} else {
		audit(finalUser, "username_change", "", clientIP(r))
	}
	writeJSON(w, map[string]any{"ok": true, "username": finalUser})
}

// endOtherSessions signs out everyone else after the way to sign in changed.
func endOtherSessions(r *http.Request, user string) {
	curSID := sessionID(r)
	sessMu.Lock()
	for sid, s := range sessions {
		if sid != curSID {
			delete(sessions, sid)
		} else {
			s.Username = user
			sessions[sid] = s
		}
	}
	clear(otpSessions) // half-finished sign-ins used the old credentials
	sessMu.Unlock()
	saveSessions()
	closeOrphanTerminals()
}

func handleOTPSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !isAuthEnabled() {
		authChangeFailed(w, errAuthOff)
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) // no body = no password
	if !checkCurrentPassword(w, r, req.CurrentPassword) {
		return
	}
	sec := generateTOTPSecret()
	credMu.Lock()
	pendingSetup = sec
	u := creds.Username
	credMu.Unlock()

	issuer := "UbuntuUpdate"
	uri := fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		url.PathEscape(issuer), url.PathEscape(u), sec, url.QueryEscape(issuer))

	writeJSON(w, map[string]any{
		"ok":          true,
		"secret":      sec,
		"otpauth_url": uri,
	})
}

func handleOTPEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var req struct {
		Code            string `json:"code"`
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	// A stolen or Home OS session must not lock the owner out with its own 2FA.
	if !checkCurrentPassword(w, r, req.CurrentPassword) {
		return
	}

	credMu.Lock()
	sec := pendingSetup
	credMu.Unlock()
	if sec == "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "no_setup"})
		return
	}

	step, ok := verifyTOTPCode(sec, req.Code, 0)
	if !ok {
		// 403, not 401: a 401 makes the browser leave for the sign-in page.
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "invalid_otp"})
		return
	}

	codes, hashes := newBackupCodes()
	if err := changeAuth(func(c *authConfig) {
		c.TOTPSecret, c.TOTPEnabled, c.LastTOTPStep = sec, true, step
		c.BackupCodes = hashes
	}); err != nil {
		authChangeFailed(w, err)
		return
	}
	credMu.Lock()
	pendingSetup = ""
	credMu.Unlock()

	endOtherSessions(r, sessionUser(r)) // they signed in without the code
	addLog("2FA OTP enabled.")
	audit(sessionUser(r), "otp_enable", "", clientIP(r))
	writeJSON(w, map[string]any{"ok": true, "backup_codes": codes})
}

func handleOTPDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var req struct {
		CurrentPassword string `json:"current_password"`
		Code            string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}

	if !checkCurrentPassword(w, r, req.CurrentPassword) {
		return
	}
	credMu.Lock()
	sec := creds.TOTPSecret
	lastStep := creds.LastTOTPStep
	credMu.Unlock()

	g, wait := beginGuess("", clientIP(r))
	if g == nil {
		tooManyGuesses(w, wait)
		return
	}
	defer g.release()
	if _, ok := verifyTOTPCode(sec, req.Code, lastStep); !ok {
		wrongGuess(w, g, http.StatusForbidden, "invalid_otp")
		return
	}

	if err := changeAuth(func(c *authConfig) {
		c.TOTPEnabled, c.TOTPSecret, c.LastTOTPStep, c.BackupCodes = false, "", 0, nil
	}); err != nil {
		authChangeFailed(w, err)
		return
	}

	addLog("2FA OTP disabled.")
	audit(sessionUser(r), "otp_disable", "", clientIP(r))
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- 2FA backup codes (10 one-time codes, only SHA-256 stored) ----------

func normBackupCode(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	return strings.NewReplacer("-", "", " ", "").Replace(c)
}

// newBackupCodes returns 10 new codes and the hashes to store.
func newBackupCodes() (out, hashes []string) {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	out = make([]string, 10)
	hashes = make([]string, 10)
	for i := range out {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		for j := range b {
			b[j] = alphabet[int(b[j])%len(alphabet)]
		}
		out[i] = string(b[:4]) + "-" + string(b[4:])
		sum := sha256.Sum256([]byte(normBackupCode(out[i])))
		hashes[i] = hex.EncodeToString(sum[:])
	}
	return out, hashes
}

// useSecondFactor checks a TOTP or backup code and uses it up in one step, so
// the same code sent twice at the same moment signs in only once.
func useSecondFactor(code string) (ok, backup bool) {
	authSaveMu.Lock()
	defer authSaveMu.Unlock()
	credMu.Lock()
	step, valid := verifyTOTPCode(creds.TOTPSecret, code, creds.LastTOTPStep)
	if valid {
		creds.LastTOTPStep = step
	} else if i := findBackupCode(creds.BackupCodes, code); i >= 0 {
		left := append([]string(nil), creds.BackupCodes[:i]...)
		creds.BackupCodes = append(left, creds.BackupCodes[i+1:]...)
		valid, backup = true, true
	}
	snap := creds
	credMu.Unlock()
	if valid {
		_ = writeAuthFile(snap) // a full disk must not keep the owner out
	}
	return valid, backup
}

func findBackupCode(hashes []string, code string) int {
	n := normBackupCode(code)
	if len(n) != 8 {
		return -1
	}
	sum := sha256.Sum256([]byte(n))
	h := hex.EncodeToString(sum[:])
	found := -1
	for i, c := range hashes {
		if subtle.ConstantTimeCompare([]byte(c), []byte(h)) == 1 {
			found = i
		}
	}
	return found
}

// handleBackupCodes: POST {current_password} → 10 new codes (old ones stop working).
func handleBackupCodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var req struct {
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	if !checkCurrentPassword(w, r, req.CurrentPassword) {
		return
	}
	credMu.Lock()
	on := creds.TOTPEnabled
	credMu.Unlock()
	if !on {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "otp_off"})
		return
	}
	codes, hashes := newBackupCodes()
	if err := changeAuth(func(c *authConfig) { c.BackupCodes = hashes }); err != nil {
		authChangeFailed(w, err)
		return
	}
	audit(sessionUser(r), "backup_codes_new", "", clientIP(r))
	writeJSON(w, map[string]any{"ok": true, "backup_codes": codes})
}
