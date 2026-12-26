package main

// Regression tests for the sign-in guard: a damaged auth.json, the first
// password, parallel guesses, odd password hashes and half-written files.

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// cheapHash is a valid hash with the lowest accepted cost (the real one takes
// seconds under the race detector).
func cheapHash(plain string) string {
	salt := []byte("0123456789abcdef")
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s", minHashIterations, hex.EncodeToString(salt),
		hex.EncodeToString(pbkdf2SHA256([]byte(plain), salt, minHashIterations, hashKeyLen)))
}

func useAccount(t *testing.T, c authConfig) {
	t.Helper()
	reset := func(c authConfig) {
		credMu.Lock()
		creds, authBroken, pendingSetup = c, "", ""
		credMu.Unlock()
		rateMu.Lock()
		attempts = map[string]*loginAttempt{}
		rateMu.Unlock()
		sessMu.Lock()
		sessions, otpSessions = map[string]sessionData{}, map[string]pendingOTPLogin{}
		sessMu.Unlock()
		_ = os.Remove(authFile())
	}
	reset(c)
	t.Cleanup(func() { reset(authConfig{Username: "admin"}) })
}

func call(h http.HandlerFunc, method, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/x", strings.NewReader(body))
	for _, c := range cookies {
		r.AddCookie(c)
		if c.Name == csrfCookieName {
			r.Header.Set("X-CSRF-Token", c.Value)
		}
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func errorCode(w *httptest.ResponseRecorder) string {
	var d struct{ Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &d)
	return d.Error
}

var anyCSRF = &http.Cookie{Name: csrfCookieName, Value: "x"}

// A damaged auth.json must keep everybody out, with or without a password in
// the environment, also after somebody tries to choose a new one.
func TestDamagedAuthFileLocksTheApp(t *testing.T) {
	good, _ := json.MarshalIndent(authConfig{Username: "admin", PasswordHash: cheapHash("real-password"), TOTPEnabled: true, TOTPSecret: "ABCDEFGH"}, "", "  ")
	files := map[string]string{
		"cut in half":    string(good[:len(good)/2]),
		"empty":          "",
		"not an object":  "[]",
		"empty object":   "{}",
		"no hash":        `{"username":"admin","password_hash":""}`,
		"empty key":      `{"username":"admin","password_hash":"pbkdf2_sha256$600000$00112233445566778899aabbccddeeff$"}`,
		"2FA, no secret": `{"username":"admin","password_hash":"` + cheapHash("real-password") + `","totp_enabled":true}`,
	}
	for name, content := range files {
		for _, env := range []string{"", documentedDefaultPassword} {
			t.Run(fmt.Sprintf("%s/env=%q", name, env), func(t *testing.T) {
				useAccount(t, authConfig{})
				t.Setenv("UPDATE_GUI_PASSWORD", env)
				if err := replaceFile(authFile(), []byte(content)); err != nil {
					t.Fatal(err)
				}
				sessMu.Lock()
				sessions["old"] = sessionData{Username: "admin", CSRFToken: "x", ExpiresAt: time.Now().Add(time.Hour)}
				sessMu.Unlock()
				initAuthConfig()

				if !isAuthEnabled() {
					t.Fatal("sign-in was switched off")
				}
				old := &http.Cookie{Name: sessionCookieName, Value: "old"}
				api := func(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
					return call(requireAPIAuth(h), http.MethodPost, body, anyCSRF, old)
				}
				if w := api(handleAuthCredentials, `{"new_password":"attacker-password"}`); w.Code != http.StatusUnauthorized || errorCode(w) != "auth_broken" {
					t.Errorf("set password: %d %s", w.Code, w.Body)
				}
				if w := api(sessionOnly(handleTerminalEnable), `{"enabled":true,"password":"attacker-password"}`); w.Code != http.StatusUnauthorized {
					t.Errorf("terminal: %d %s", w.Code, w.Body)
				}
				for _, pass := range []string{"attacker-password", documentedDefaultPassword, "real-password", ""} {
					b, _ := json.Marshal(map[string]string{"username": "admin", "password": pass})
					if w := call(handleLoginAPI, http.MethodPost, string(b)); w.Code != http.StatusServiceUnavailable || len(w.Result().Cookies()) > 0 {
						t.Errorf("login with %q: %d %s", pass, w.Code, w.Body)
					}
				}
				if w := call(requirePageAuth(func(http.ResponseWriter, *http.Request) { t.Error("page served") }), http.MethodGet, "", old); w.Code != http.StatusSeeOther {
					t.Errorf("page: %d", w.Code)
				}
				if b, _ := os.ReadFile(authFile()); string(b) != content {
					t.Error("the damaged file was overwritten")
				}
			})
		}
	}
}

func TestResetAuthNeedsAPassword(t *testing.T) {
	useAccount(t, authConfig{})
	_ = replaceFile(authFile(), []byte("{"))
	t.Setenv("RESET_AUTH", "1")
	t.Setenv("UPDATE_GUI_PASSWORD", "")
	initAuthConfig()
	if !authUnusable() {
		t.Fatal("RESET_AUTH without a password opened the app")
	}
	t.Setenv("UPDATE_GUI_PASSWORD", "a-new-password")
	initAuthConfig()
	credMu.Lock()
	hash := creds.PasswordHash
	credMu.Unlock()
	if authUnusable() || !verifyPassword("a-new-password", hash) {
		t.Fatal("RESET_AUTH with a password did not recover")
	}
	if _, found, err := readAuthFile(); !found || err != nil {
		t.Fatalf("recovered file: %v %v", found, err)
	}
}

// Without any password a visitor must not be able to choose the first one.
func TestFirstPasswordNotFromTheWeb(t *testing.T) {
	useAccount(t, authConfig{Username: "admin"})
	for name, w := range map[string]*httptest.ResponseRecorder{
		"credentials": call(requireAPIAuth(handleAuthCredentials), http.MethodPost, `{"new_password":"attacker-password"}`, anyCSRF),
		"token":       call(requireAPIAuth(handleTokens), http.MethodPost, `{"action":"create","name":"x"}`, anyCSRF),
		"home os":     call(requireAPIAuth(handleHomeosLink), http.MethodPost, `{"action":"new_secret"}`, anyCSRF),
		"2FA setup":   call(requireAPIAuth(handleOTPSetup), http.MethodPost, ``, anyCSRF),
	} {
		if w.Code != http.StatusForbidden || errorCode(w) != "auth_off" {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if isAuthEnabled() {
		t.Fatal("a password was set")
	}
	if _, err := os.Stat(authFile()); err == nil {
		t.Fatal("auth.json was written")
	}
}

// burst sends n equal requests at the same moment and counts the answers.
func burst(n int, do func() *httptest.ResponseRecorder) map[int]int {
	var wg sync.WaitGroup
	var m sync.Mutex
	start, codes := make(chan struct{}), map[int]int{}
	for range n {
		wg.Go(func() {
			<-start
			w := do()
			m.Lock()
			codes[w.Code]++
			m.Unlock()
		})
	}
	close(start)
	wg.Wait()
	return codes
}

func TestParallelGuessesAreLimited(t *testing.T) {
	secret := generateTOTPSecret()
	account := authConfig{Username: "admin", PasswordHash: cheapHash("right-password"), TOTPEnabled: true, TOTPSecret: secret}
	login := `{"username":"admin","password":"wrong"}`
	for name, c := range map[string]struct {
		do     func() *httptest.ResponseRecorder
		failed int
	}{
		"password": {func() *httptest.ResponseRecorder { return call(handleLoginAPI, http.MethodPost, login) }, 401},
		"current password": {func() *httptest.ResponseRecorder {
			return call(handleBackupCodes, http.MethodPost, `{"current_password":"wrong"}`)
		}, 403},
		"code": {func() *httptest.ResponseRecorder {
			// A ticket per try: only the address limit is left to stop them.
			tok := randomToken(8)
			sessMu.Lock()
			otpSessions[tok] = pendingOTPLogin{Username: "admin", IP: "192.0.2.1", ExpiresAt: time.Now().Add(time.Minute)}
			sessMu.Unlock()
			return call(handleLoginAPI, http.MethodPost, `{"otp_token":"`+tok+`","otp_code":"zzzzzz"}`)
		}, 401},
		"code to turn 2FA off": {func() *httptest.ResponseRecorder {
			return call(handleOTPDisable, http.MethodPost, `{"current_password":"right-password","code":"zzzzzz"}`)
		}, 403},
		"api token": {func() *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
			r.Header.Set("Authorization", "Bearer uu_wrong")
			w := httptest.NewRecorder()
			requireAPIAuth(func(http.ResponseWriter, *http.Request) {})(w, r)
			return w
		}, 401},
	} {
		t.Run(name, func(t *testing.T) {
			useAccount(t, account)
			codes := burst(24, c.do)
			if codes[c.failed] > maxLoginAttempts || codes[c.failed]+codes[429] != 24 {
				t.Errorf("answers %v, want at most %d × %d and 429 for the rest", codes, maxLoginAttempts, c.failed)
			}
			if name == "code to turn 2FA off" {
				return // two counted steps per request, so fewer than 5 codes get through
			}
			if w := c.do(); w.Code != http.StatusTooManyRequests {
				t.Errorf("after the burst: %d", w.Code)
			}
		})
	}
}

func TestOneTicketAllowsThreeCodes(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash("p"), TOTPEnabled: true, TOTPSecret: generateTOTPSecret()})
	otpSessions["tk"] = pendingOTPLogin{Username: "admin", IP: "192.0.2.1", ExpiresAt: time.Now().Add(time.Minute)}
	var m sync.Mutex
	checked := 0
	burst(5, func() *httptest.ResponseRecorder {
		w := call(handleLoginAPI, http.MethodPost, `{"otp_token":"tk","otp_code":"zzzzzz"}`)
		m.Lock()
		if e := errorCode(w); e == "invalid_otp" || e == "locked" {
			checked++
		}
		m.Unlock()
		return w
	})
	if checked > 3 {
		t.Fatalf("%d codes checked on one ticket", checked)
	}
}

// The same code sent twice at once signs in once.
func TestCodeUsedOnceInParallel(t *testing.T) {
	secret := generateTOTPSecret()
	codes, hashes := newBackupCodes()
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash("p"), TOTPEnabled: true, TOTPSecret: secret, BackupCodes: hashes})
	totp, _ := totpAt(secret, time.Now().Unix()/30)
	for name, code := range map[string]string{"app": totp, "backup": codes[4]} {
		n := burst(8, func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			if ok, _ := useSecondFactor(code); !ok {
				w.Code = 401
			}
			return w
		})
		if n[200] != 1 {
			t.Errorf("%s code accepted %d times", name, n[200])
		}
	}
	if c, _, err := readAuthFile(); err != nil || len(c.BackupCodes) != 9 {
		t.Errorf("stored: %d backup codes, %v", len(c.BackupCodes), err)
	}
}

func TestGuessCounter(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash("right-password")})
	login := func(pass string) int {
		return call(handleLoginAPI, http.MethodPost, `{"username":"admin","password":"`+pass+`"}`).Code
	}
	for i := range 4 {
		if c := login("wrong"); c != 401 {
			t.Fatalf("try %d: %d", i+1, c)
		}
	}
	if c := login("right-password"); c != 200 {
		t.Fatalf("right password on the fifth try: %d", c)
	}
	// Signing in clears the counter; five new mistakes lock again.
	for range 5 {
		login("wrong")
	}
	if c := login("right-password"); c != 429 {
		t.Fatalf("after five mistakes: %d", c)
	}
	// Wrong API tokens and Home OS tickets have their own counters.
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash("right-password")})
	for _, kind := range []string{"token", "ticket"} {
		for range 6 {
			if g, _ := beginGuess(kind, "192.0.2.1"); g != nil {
				g.fail()
			}
		}
	}
	if c := login("right-password"); c != 200 {
		t.Fatalf("sign-in locked by another counter: %d", c)
	}
	// One IPv6 client owns the whole /64.
	if guessKey("", "2001:db8:1:2::1") != guessKey("", "2001:db8:1:2:ffff::9") || guessKey("", "2001:db8:1:2::1") == guessKey("", "2001:db8:1:3::1") {
		t.Fatal("IPv6 keys")
	}
}

func TestPasswordHashLimits(t *testing.T) {
	good := cheapHash("secret")
	if !verifyPassword("secret", good) || verifyPassword("Secret", good) {
		t.Fatal("valid hash")
	}
	p := strings.Split(good, "$")
	for name, h := range map[string]string{
		"empty key":       strings.Join([]string{p[0], p[1], p[2], ""}, "$"),
		"short key":       strings.Join([]string{p[0], p[1], p[2], p[3][:2]}, "$"),
		"long key":        strings.Join([]string{p[0], p[1], p[2], p[3] + p[3]}, "$"),
		"empty salt":      strings.Join([]string{p[0], p[1], "", p[3]}, "$"),
		"few iterations":  strings.Join([]string{p[0], "1", p[2], p[3]}, "$"),
		"many iterations": strings.Join([]string{p[0], "999999999999", p[2], p[3]}, "$"),
		"empty":           "",
	} {
		start := time.Now()
		if verifyPassword("secret", h) || verifyPassword("", h) {
			t.Errorf("%s: accepted", name)
		}
		if time.Since(start) > time.Second {
			t.Errorf("%s: took %v", name, time.Since(start))
		}
	}
	if _, _, _, ok := parsePasswordHash(hashPassword("x")); !ok {
		t.Error("the app's own hash is refused")
	}
}

func TestRefusedChangeLeavesNothingBehind(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash("right-password")})
	w := call(handleAuthCredentials, http.MethodPost, `{"current_password":"right-password","new_username":"mallory","new_password":"x"}`)
	if w.Code != 400 || creds.Username != "admin" {
		t.Fatalf("weak password: %d, user is now %q", w.Code, creds.Username)
	}
	// data/auth.json cannot be written: refuse, and keep the running account.
	if err := os.MkdirAll(filepath.Join(authFile(), "x"), 0700); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(authFile())
	w = call(handleAuthCredentials, http.MethodPost, `{"current_password":"right-password","new_username":"mallory"}`)
	if w.Code != 500 || errorCode(w) != "save_failed" || creds.Username != "admin" {
		t.Fatalf("failed save: %d %s, user is now %q", w.Code, w.Body, creds.Username)
	}
}

func TestReadersNeverSeeHalfAFile(t *testing.T) {
	mu.Lock()
	saved, prog := state, &Progress{Active: true}
	state.Progress = prog
	state.Log = []string{strings.Repeat("x", 200000)}
	mu.Unlock()
	defer func() { mu.Lock(); state = saved; mu.Unlock() }()
	saveState()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					mu.Lock()
					prog.Percent++ // the tracker of a running update
					mu.Unlock()
					saveState()
				}
			}
		})
	}
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); {
		b, err := os.ReadFile(stateFile())
		if err != nil || !json.Valid(b) {
			t.Errorf("read %d bytes, %v", len(b), err)
			break
		}
	}
	close(stop)
	wg.Wait()
	if left, _ := filepath.Glob("data/" + tempPrefix + "*"); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// A process killed while it writes leaves the old file or the new one.
func TestKilledWriterLeavesAWholeFile(t *testing.T) {
	if path := os.Getenv("UU_TEST_WRITE"); path != "" {
		for i := 0; ; i++ {
			_ = saveJSON(path, map[string]string{"n": fmt.Sprint(i), "pad": strings.Repeat("y", 300000)})
		}
	}
	path := filepath.Join(t.TempDir(), "f.json")
	for i := range 6 {
		c := exec.Command(os.Args[0], "-test.run=^TestKilledWriterLeavesAWholeFile$")
		c.Dir = sourceDir
		c.Env = append(os.Environ(), "UU_TEST_WRITE="+path)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		for range 500 {
			if _, err := os.Stat(path); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(time.Duration(i*7) * time.Millisecond)
		_ = c.Process.Kill()
		_ = c.Wait()
		if b, err := os.ReadFile(path); err != nil || !json.Valid(b) {
			t.Fatalf("kill %d: %d bytes, %v", i, len(b), err)
		}
	}
}

func TestDamagedStoreIsKept(t *testing.T) {
	path := filepath.Join("data", "some-store.json")
	_ = replaceFile(path, []byte(`{"a":`))
	var v map[string]string
	if loadJSON(path, &v) {
		t.Fatal("damaged file loaded")
	}
	if b, _ := os.ReadFile(path + ".corrupt"); string(b) != `{"a":` {
		t.Fatalf("kept %q", b)
	}
}
