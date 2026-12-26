package main

// Regression tests for what a signed-in session may do without the password:
// one test per bug, so a later change cannot bring it back.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testPass = "right-password"

// A browser's Web Push keys (a real point on the curve).
const (
	testPushKey  = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	testPushAuth = "AAAAAAAAAAAAAAAAAAAAAA"
)

// signIn adds a session and returns its cookies. via "homeos" = by ticket.
func signIn(t *testing.T, via string) []*http.Cookie {
	t.Helper()
	w := httptest.NewRecorder()
	createSession(w, httptest.NewRequest(http.MethodPost, "/x", nil), "admin", false, via)
	return w.Result().Cookies()
}

func signedIn(cookies []*http.Cookie) bool {
	return call(requireAPIAuth(handleAuthInfo), http.MethodGet, "", cookies...).Code == http.StatusOK
}

// withPass adds the current password to a JSON object.
func withPass(body, pass string) string {
	return strings.TrimSuffix(body, "}") + `,"current_password":"` + pass + `"}`
}

func resetNotify(t *testing.T) {
	t.Helper()
	reset := func() {
		loadNotify()
		ntMu.Lock()
		nt.Channels, nt.Subs = nil, nil
		ntMu.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

func resetHomeos(t *testing.T, l homeosLink) {
	t.Helper()
	set := func(l homeosLink) { hlMu.Lock(); hl, hlInit = l, true; hlMu.Unlock() }
	set(l)
	t.Cleanup(func() { set(homeosLink{}) })
}

func useSettings(t *testing.T, s Settings) {
	t.Helper()
	normalizeSettings(&s)
	mu.Lock()
	old := state.Settings
	state.Settings = s
	mu.Unlock()
	t.Cleanup(func() { mu.Lock(); state.Settings = old; mu.Unlock() })
}

// Each change is refused without the password and with a wrong one, leaves
// nothing behind, and works with the right one.
func TestSensitiveChangesNeedThePassword(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	resetNotify(t)
	resetHomeos(t, homeosLink{Secret: "hos_x", Created: "x"})
	me := signIn(t, "")

	tokMu.Lock()
	loadTokensLocked()
	oldTokens := tokens
	tokens = []apiToken{{ID: "tok1", Name: "dash"}}
	tokMu.Unlock()
	t.Cleanup(func() { tokMu.Lock(); tokens = oldTokens; tokMu.Unlock() })
	ntMu.Lock()
	nt.Channels = []NotifyChannel{{ID: "abc123", Type: "gotify", Fields: map[string]string{"url": "https://g.example", "token": "T"}}}
	ntMu.Unlock()
	var hits int
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer hook.Close()

	channels := func() int { ntMu.Lock(); defer ntMu.Unlock(); return len(nt.Channels) }
	subs := func() int { ntMu.Lock(); defer ntMu.Unlock(); return len(nt.Subs) }
	push := `{"endpoint":"https://push.example/1","keys":{"p256dh":"` + testPushKey + `","auth":"` + testPushAuth + `"}`
	for _, c := range []struct {
		name string
		h    http.HandlerFunc
		body string
		done func() bool // the change happened
	}{
		{"2FA setup", handleOTPSetup, `{"x":1}`, func() bool { credMu.Lock(); defer credMu.Unlock(); return pendingSetup != "" }},
		{"send a test", handleNotify, `{"action":"test","channel":{"type":"webhook","fields":{"url":"` + hook.URL + `"}}}`, func() bool { return hits > 0 }},
		{"save a channel", handleNotify, `{"action":"save","channel":{"type":"webhook","fields":{"url":"https://a.example"}}}`, func() bool { return channels() == 2 }},
		{"delete a channel", handleNotify, `{"action":"delete","channel":{"id":"abc123"}}`, func() bool { return channels() == 1 }},
		{"web push on", handleWebPushSubscribe, push + `}`, func() bool { return subs() == 1 }},
		{"web push off", handleWebPushSubscribe, push + `,"remove":true}`, func() bool { return subs() == 0 }},
		{"delete a token", handleTokens, `{"action":"delete","id":"tok1"}`, func() bool { tokMu.Lock(); defer tokMu.Unlock(); return len(tokens) == 0 }},
		{"home os on", handleHomeosLink, `{"enabled":true}`, func() bool { hlMu.Lock(); defer hlMu.Unlock(); return hl.Enabled }},
		{"home os clear", handleHomeosLink, `{"action":"clear"}`, func() bool { hlMu.Lock(); defer hlMu.Unlock(); return hl.Secret == "" }},
	} {
		rateMu.Lock()
		attempts = map[string]*loginAttempt{} // one wrong password per case would lock the later ones
		rateMu.Unlock()
		for body, want := range map[string]string{c.body: "password_required", withPass(c.body, "nope"): "wrong_password"} {
			w := call(requireAPIAuth(c.h), http.MethodPost, body, me...)
			if w.Code != http.StatusForbidden || errorCode(w) != want || c.done() {
				t.Errorf("%s: %d %s, changed %v; want 403 %s", c.name, w.Code, w.Body, c.done(), want)
			}
		}
		if w := call(requireAPIAuth(c.h), http.MethodPost, withPass(c.body, testPass), me...); w.Code != http.StatusOK || !c.done() {
			t.Errorf("%s with the password: %d %s", c.name, w.Code, w.Body)
		}
	}
}

// Turning 2FA on with a secret of one's own would lock the owner out.
func TestOTPEnableNeedsThePassword(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	sec := generateTOTPSecret()
	credMu.Lock()
	pendingSetup = sec
	credMu.Unlock()
	code, err := totpAt(sec, time.Now().Unix()/30)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"code":"` + code + `"}`
	on := func() bool { credMu.Lock(); defer credMu.Unlock(); return creds.TOTPEnabled }
	if w := call(handleOTPEnable, http.MethodPost, body); errorCode(w) != "password_required" || on() {
		t.Fatalf("without the password: %d %s, on %v", w.Code, w.Body, on())
	}
	if w := call(handleOTPEnable, http.MethodPost, withPass(body, testPass)); w.Code != http.StatusOK || !on() {
		t.Fatalf("with the password: %d %s", w.Code, w.Body)
	}
}

// An empty password is a question, not a guess: it must not lock anyone out.
func TestAskingForThePasswordIsNotAGuess(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	for i := 0; i < 20; i++ {
		if w := call(handleOTPSetup, http.MethodPost, ``); errorCode(w) != "password_required" {
			t.Fatalf("try %d: %d %s", i, w.Code, w.Body)
		}
	}
}

// Schedule, snapshot and excluded packages ask; appearance never does.
func TestOnlyHostSettingsNeedThePassword(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	base := `"schedule":{"enabled":true,"days":[0,2],"time":"03:00","reboot_from":"03:30","reboot_to":"05:00"},"snapshot":{"enabled":false,"method":"auto"},"exclude":["docker-ce","nginx"]`
	set := func(body, pass string) *httptest.ResponseRecorder {
		if pass != "" {
			body = withPass(body, pass)
		}
		return call(handleSettings, http.MethodPost, body)
	}
	useSettings(t, Settings{})
	if w := set(`{`+base+`}`, testPass); w.Code != http.StatusOK {
		t.Fatalf("first save: %d %s", w.Code, w.Body)
	}
	for name, body := range map[string]string{
		"appearance": `{` + base + `,"theme":"dark","corner_style":"sharp","language":"en","glass_blur":10,"theme_color":"#ec4899"}`,
		"other":      `{` + base + `,"check_interval_hours":3,"notify_reboot":true,"confirm_before_upgrade":true}`,
		"same list":  `{` + strings.Replace(base, `"docker-ce","nginx"`, `"nginx","docker-ce","nginx"`, 1) + `}`,
	} {
		if w := set(body, ""); w.Code != http.StatusOK {
			t.Errorf("%s asked for the password: %d %s", name, w.Code, w.Body)
		}
	}
	now := func() Settings { mu.Lock(); defer mu.Unlock(); return state.Settings }
	for name, change := range map[string][2]string{
		"schedule":    {`"time":"03:00"`, `"time":"04:00"`},
		"auto reboot": {`"enabled":true,"days"`, `"enabled":true,"auto_reboot":true,"days"`},
		"snapshot":    {`"enabled":false,"method":"auto"`, `"enabled":true,"method":"auto"`},
		"exclude":     {`"docker-ce",`, ``},
	} {
		body := `{` + strings.Replace(base, change[0], change[1], 1) + `}`
		before := now()
		if w := set(body, ""); errorCode(w) != "password_required" || hostPolicyChanged(before, now()) {
			t.Errorf("%s without the password: %d %s", name, w.Code, w.Body)
		}
		if w := set(body, testPass); w.Code != http.StatusOK || !hostPolicyChanged(before, now()) {
			t.Errorf("%s with the password: %d %s", name, w.Code, w.Body)
		}
		set(`{`+base+`}`, testPass)
	}
}

// An app run without sign-in has no password to ask for and keeps working.
func TestNoPasswordAskedWithoutSignIn(t *testing.T) {
	useAccount(t, authConfig{Username: "admin"})
	resetNotify(t)
	useSettings(t, Settings{})
	if w := call(handleSettings, http.MethodPost, `{"exclude":["nginx"]}`); w.Code != http.StatusOK {
		t.Errorf("settings: %d %s", w.Code, w.Body)
	}
	if w := call(handleNotify, http.MethodPost, `{"action":"save","channel":{"type":"webhook","fields":{"url":"https://a.example"}}}`); w.Code != http.StatusOK {
		t.Errorf("notify: %d %s", w.Code, w.Body)
	}
}

// Replacing, removing or turning off the link ends the sessions opened with it,
// but not the one that asks, nor those that signed in with the password.
func TestLinkChangeEndsHomeosSessions(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	for _, body := range []string{withPass(`{"action":"new_secret"}`, testPass), withPass(`{"action":"clear"}`, testPass), `{"enabled":false}`} {
		resetHomeos(t, homeosLink{Enabled: true, Secret: "hos_x", Created: "x"})
		asking, other, password := signIn(t, "homeos"), signIn(t, "homeos"), signIn(t, "")
		if w := call(requireAPIAuth(handleHomeosLink), http.MethodPost, body, asking...); w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
		if !signedIn(asking) || signedIn(other) || !signedIn(password) {
			t.Errorf("%s: asking %v, other %v, password %v; want true false true", body, signedIn(asking), signedIn(other), signedIn(password))
		}
	}
}

func useTerminal(t *testing.T) {
	t.Helper()
	if _, err := os.Stat("/dev/ptmx"); err != nil {
		t.Skip("no /dev/ptmx")
	}
	saveTermConfig(termConfig{Enabled: true})
	t.Cleanup(func() {
		saveTermConfig(termConfig{})
		termMu.Lock()
		for id, s := range termSessions {
			s.kill()
			delete(termSessions, id)
		}
		termMu.Unlock()
	})
}

func openRoot(t *testing.T, cookies []*http.Cookie) *termSession {
	t.Helper()
	w := call(requireAPIAuth(handleTerminalOpen), http.MethodPost, `{"cols":80,"rows":24,"root":true,"password":"`+testPass+`"}`, cookies...)
	if w.Code != http.StatusOK {
		t.Fatalf("open: %d %s", w.Code, w.Body)
	}
	owner := httptest.NewRequest(http.MethodGet, "/x", nil)
	for _, c := range cookies {
		owner.AddCookie(c)
	}
	id := w.Body.String()
	id = id[strings.Index(id, `"id":"`)+6:]
	s := getTerm(owner, id[:strings.Index(id, `"`)])
	if s == nil {
		t.Fatal("the owner cannot reach its shell")
	}
	return s
}

func endsSoon(s *termSession) bool {
	for i := 0; i < 100; i++ {
		if s.isExited() {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// Another session cannot see, read, type into or close a root shell.
func TestTerminalBelongsToItsSession(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	useTerminal(t)
	owner := signIn(t, "")
	s := openRoot(t, owner)
	for _, via := range []string{"", "homeos"} {
		other := signIn(t, via)
		if w := call(requireAPIAuth(handleTerminalInfo), http.MethodGet, "", other...); strings.Contains(w.Body.String(), s.ID) {
			t.Errorf("listed for another session (via %q)", via)
		}
		if w := call(requireAPIAuth(handleTerminalInput), http.MethodPost, `{"id":"`+s.ID+`","data":"touch pwned\n"}`, other...); w.Code != http.StatusNotFound {
			t.Errorf("typing (via %q): %d %s", via, w.Code, w.Body)
		}
		stream := func(w http.ResponseWriter, r *http.Request) {
			r.URL.RawQuery = "id=" + s.ID
			handleTerminalStream(w, r)
		}
		if w := call(requireAPIAuth(stream), http.MethodGet, "", other...); w.Code != http.StatusNotFound {
			t.Errorf("reading (via %q): %d", via, w.Code)
		}
		call(requireAPIAuth(handleTerminalClose), http.MethodPost, `{"id":"`+s.ID+`"}`, other...)
	}
	if w := call(requireAPIAuth(handleTerminalInfo), http.MethodGet, "", owner...); !strings.Contains(w.Body.String(), s.ID) {
		t.Error("not listed for its owner")
	}
	if w := call(requireAPIAuth(handleTerminalInput), http.MethodPost, `{"id":"`+s.ID+`","data":"exit\n"}`, owner...); w.Code != http.StatusOK {
		t.Errorf("the owner cannot type: %d %s", w.Code, w.Body)
	}
	if !endsSoon(s) {
		t.Error("exit did not end the shell")
	}
}

// A shell ends with the sign-in session that opened it.
func TestTerminalEndsWithItsSession(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	useTerminal(t)
	resetHomeos(t, homeosLink{Enabled: true, Secret: "hos_x", Created: "x"})
	keeper := signIn(t, "")
	kept := openRoot(t, keeper)
	for name, end := range map[string]func(c []*http.Cookie){
		"sign out": func(c []*http.Cookie) { call(requireAPIAuth(handleLogoutAPI), http.MethodPost, "", c...) },
		"expired": func(c []*http.Cookie) {
			sessMu.Lock()
			for sid, s := range sessions {
				if sid == c[0].Value || sid == c[1].Value {
					s.ExpiresAt = time.Now().Add(-time.Second)
					sessions[sid] = s
				}
			}
			sessMu.Unlock()
			closeOrphanTerminals() // what the reaper does every minute
		},
		"link off": func([]*http.Cookie) {
			call(requireAPIAuth(handleHomeosLink), http.MethodPost, `{"enabled":false}`, keeper...)
		},
	} {
		c := signIn(t, "homeos")
		s := openRoot(t, c)
		if end(c); !endsSoon(s) {
			t.Errorf("%s: the shell is still open", name)
		}
	}
	other := signIn(t, "")
	s := openRoot(t, other)
	body := `{"current_password":"` + testPass + `","new_password":"another-password"}`
	if w := call(requireAPIAuth(handleAuthCredentials), http.MethodPost, body, keeper...); w.Code != http.StatusOK {
		t.Fatalf("password change: %d %s", w.Code, w.Body)
	}
	if !endsSoon(s) {
		t.Error("password change: another session's shell is still open")
	}
	if kept.isExited() {
		t.Error("the shell of the session that stays was closed")
	}
}

// Shells left behind by one session must not use up the places of another,
// which can no longer see or close them.
func TestTerminalLimitIsPerSession(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	useTerminal(t)
	a := signIn(t, "")
	for i := 0; i < termMaxSessions; i++ {
		openRoot(t, a)
	}
	body := `{"root":true,"password":"` + testPass + `"}`
	if e := errorCode(call(requireAPIAuth(handleTerminalOpen), http.MethodPost, body, a...)); e != "too_many" {
		t.Errorf("one more in the same session: %q, want too_many", e)
	}
	openRoot(t, signIn(t, ""))
}

// A Home OS ticket is not the password: even the normal shell asks for it.
func TestHomeosSessionNeedsThePasswordForAShell(t *testing.T) {
	useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
	useTerminal(t)
	open := func(via, body string) string {
		return errorCode(call(requireAPIAuth(handleTerminalOpen), http.MethodPost, body, signIn(t, via)...))
	}
	if e := open("homeos", `{}`); e != "password_required" {
		t.Errorf("from Home OS: %q", e)
	}
	if e := open("homeos", `{"password":"nope"}`); e != "wrong_password" {
		t.Errorf("from Home OS, wrong password: %q", e)
	}
	for via, body := range map[string]string{"homeos": `{"password":"` + testPass + `"}`, "": `{}`} {
		if e := open(via, body); strings.Contains(e, "password") { // "no_user" is fine here
			t.Errorf("via %q: %q", via, e)
		}
	}
}

// The history of the suggestion row used to keep sudo passwords.
func TestTerminalHistoryKeepsNoPasswords(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs node")
	}
	out, err := exec.Command(node, filepath.Join(sourceDir, "testdata/termsuggest_check.js"), filepath.Join(sourceDir, "static/js/termsuggest.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
