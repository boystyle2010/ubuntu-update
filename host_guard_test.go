package main

// Regression tests for commands on the host, the reboot guard, dead mirrors
// and secrets in notification errors: one per bug.

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func logText() string {
	mu.Lock()
	defer mu.Unlock()
	return strings.Join(state.Log, "\n")
}

func clearLog() {
	mu.Lock()
	state.Log = []string{}
	mu.Unlock()
}

// fakeTools puts scripts in front of the real programs.
func fakeTools(t *testing.T, tools map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range tools {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	waitForJobs(t)
	return dir
}

// waitForJobs lets background work end before the test's own settings (the
// PATH, folders, variables) are put back. Call it after changing them: the
// last cleanup registered runs first.
func waitForJobs(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		done := make(chan struct{})
		go func() { jobs.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(time.Minute):
			t.Error("background work did not end")
		}
	})
}

func within(t *testing.T, limit time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("%s: still running after %s", what, limit)
	}
}

// A 3 MB line made the reader stop, and the command waited on a full pipe.
func TestVeryLongLineDoesNotBlock(t *testing.T) {
	cmd := []string{"sh", "-c", `head -c 3000000 /dev/zero | tr '\0' x; echo; echo after; exit 3`}
	for name, run := range map[string]func() int{
		"logged":  func() int { return runCmdFor(time.Minute, cmd) },
		"tracked": func() int { return runHostTracked(cmd, "x", newTracker(&Progress{}), nil) },
	} {
		clearLog()
		within(t, 20*time.Second, name, func() {
			if rc := run(); rc != 3 {
				t.Errorf("%s: rc %d, want 3", name, rc)
			}
		})
		out := logText()
		if !strings.Contains(out, "after") || len(out) > 4*maxLine {
			t.Errorf("%s: log of %d bytes, line after it kept: %v", name, len(out), strings.Contains(out, "after"))
		}
	}
}

// A process left behind (a restarted service) keeps the output open.
func TestLeftBehindProcessDoesNotBlock(t *testing.T) {
	cmd := []string{"sh", "-c", "sleep 40 & echo hi"}
	within(t, 25*time.Second, "left behind", func() {
		if rc := runCmdFor(time.Minute, cmd); rc != 0 {
			t.Errorf("rc %d", rc)
		}
		if out := runOutput(cmd); out != "hi" {
			t.Errorf("output %q", out)
		}
	})
}

// Commands go through runLines / runFor, which always set a limit. The
// interactive shell of the Terminal is the only exception.
func TestEveryHostCommandHasALimit(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(sourceDir, "*.go"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		name := filepath.Base(f)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name != "terminal.go" && strings.Contains(string(b), "exec.Command(") ||
			name != "system.go" && strings.Contains(string(b), "exec.CommandContext(") {
			t.Errorf("%s starts a command without the shared time limit", name)
		}
	}
}

func useJobDir(t *testing.T, detach bool) {
	t.Helper()
	oldDir, oldCan := hostJobDir, canDetach
	hostJobDir, canDetach = t.TempDir(), func() bool { return detach }
	t.Cleanup(func() { hostJobDir, canDetach = oldDir, oldCan })
	waitForJobs(t)
}

// The command inside a systemd unit is limited too, and a systemd-run that
// does not answer although the unit started must not run it a second time.
func TestDetachedJobHasALimitAndRunsOnce(t *testing.T) {
	for name, exit := range map[string]string{"answered": "0", "no answer": "1"} {
		useJobDir(t, true)
		dir := fakeTools(t, map[string]string{
			"systemctl": "echo active",
			"systemd-run": `echo "$@" >>"$(dirname "$0")/args"; while [ "$1" != -- ]; do shift; done; shift
"$@" >/dev/null 2>&1 & sleep 0.3; exit ` + exit,
		})
		count := filepath.Join(dir, "count")
		for _, run := range []func(cmd []string) int{
			func(cmd []string) int { return runHostSurviving(sideTimeout, cmd, "x") },
			func(cmd []string) int {
				return runHostTracked(cmd, "x", newTracker(&Progress{}), &aptJob{Kind: "all"})
			},
		} {
			_ = os.Remove(count)
			within(t, 20*time.Second, name, func() {
				if rc := run([]string{"sh", "-c", "echo once >>" + count + "; exit 7"}); rc != 7 {
					t.Errorf("%s: rc %d, want 7", name, rc)
				}
			})
			if b, _ := os.ReadFile(count); string(b) != "once\n" {
				t.Errorf("%s: ran %q, want once", name, b)
			}
		}
		args, _ := os.ReadFile(filepath.Join(dir, "args"))
		if !strings.Contains(string(args), "timeout -k 30 3600 ") || !strings.Contains(string(args), "timeout -k 30 14400 ") {
			t.Errorf("no time limit in the unit: %s", args)
		}
	}
}

// "abc" in the rc file was read as 0 = success.
func TestUnreadableExitCodeIsAFailure(t *testing.T) {
	for in, want := range map[string]int{"0": 0, "100\n": 100, "255": 255, "abc": 1, "0x": 1, "-1": 1, "256": 1, "0 0": 1} {
		if got := parseRC(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
	dir := t.TempDir()
	j := &aptJob{Unit: "none", Log: dir + "/l", RC: dir + "/r", Started: time.Now().Unix()}
	_ = os.WriteFile(j.RC, []byte("abc\n"), 0600)
	if rc := followJob(j, nil); rc == 0 {
		t.Error("a damaged rc file counts as success")
	}
}

func TestJobPatience(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	const grace = 5 * time.Minute
	for name, c := range map[string]struct {
		started, limit int64
		want           time.Duration
	}{
		"fresh":       {now.Unix(), 3600, time.Hour + grace},
		"half done":   {now.Unix() - 1800, 3600, 30*time.Minute + grace},
		"long over":   {now.Unix() - 99999, 3600, grace},
		"clock moved": {now.Unix() + 99999, 3600, time.Hour + grace},
		"old version": {now.Unix(), 0, jobTimeout + grace},
	} {
		if got := jobPatience(&aptJob{Started: c.started, Limit: c.limit}, now); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func useReboot(t *testing.T, cmd ...string) {
	t.Helper()
	old := rebootCmd
	rebootCmd = cmd
	reset := func() {
		jobMu.Lock()
		job = cleanerJob{}
		jobMu.Unlock()
		mu.Lock()
		state.Updating, state.LastAutoReboot, rebooting = false, "", false
		mu.Unlock()
	}
	reset()
	t.Cleanup(func() { reset(); rebootCmd = old })
	waitForJobs(t)
}

// "apt autoremove --purge" could be cut off by the button and by the schedule.
func TestNoRebootWhileCleaningOrUpdating(t *testing.T) {
	useAccount(t, authConfig{Username: "admin"})
	marker := filepath.Join(t.TempDir(), "rebooted")
	useReboot(t, "touch", marker)
	reboot := func() string { return errorCode(call(handleReboot, http.MethodPost, "")) }
	lastAuto := func() string { mu.Lock(); defer mu.Unlock(); return state.LastAutoReboot }

	jobMu.Lock()
	job.Running = true
	jobMu.Unlock()
	if e := reboot(); e != "cleaning" {
		t.Errorf("while cleaning: %q", e)
	}
	if autoReboot(time.Now()) || lastAuto() != "" {
		t.Error("the schedule rebooted, or gave up for today, while cleaning")
	}
	jobMu.Lock()
	job.Running = false
	jobMu.Unlock()
	mu.Lock()
	state.Updating = true
	mu.Unlock()
	if e := reboot(); e != "busy" || autoReboot(time.Now()) {
		t.Errorf("while updating: %q", e)
	}
	mu.Lock()
	state.Updating = false
	mu.Unlock()
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("rebooted")
	}

	if e := reboot(); e != "" {
		t.Fatalf("idle: %q", e)
	}
	// Accepted, but not down yet: nothing new may start.
	if startUpgrade("all", "", 1) {
		t.Error("an update started before the reboot")
	}
	if w := call(handleCleanerRun, http.MethodPost, `{"ids":["apt_cache"]}`); w.Code != http.StatusConflict {
		t.Errorf("a clean-up started before the reboot: %d", w.Code)
	}
	if e := reboot(); e != "busy" {
		t.Errorf("second reboot: %q", e)
	}
	for i := 0; i < 80; i++ {
		if _, err := os.Stat(marker); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the accepted reboot did not run")
}

func TestFailedRebootFreesTheApp(t *testing.T) {
	useReboot(t, "false")
	if beginReboot() != "" {
		t.Fatal("not accepted")
	}
	rebootAfter(0)
	if rebootPending() {
		t.Error("still waiting for a reboot that failed")
	}
}

// apt-get update returns 0 when a repository does not answer, and the app
// said "up to date".
func TestDeadMirrorIsNotUpToDate(t *testing.T) {
	if !strings.Contains(strings.Join(aptUpdateCmd, " "), "APT::Update::Error-Mode=any") {
		t.Error("apt-get update hides unreachable repositories")
	}
	const warn = `echo 'Failed to fetch http://dead/InRelease  Could not connect'; echo 'Some index files failed to download. They have been ignored, or old ones used instead.'; `
	const list = `echo 'openssl/noble-security 3.0.2 amd64 [upgradable from: 3.0.1]'`
	for name, c := range map[string]struct {
		update, list, code string
		ok                 bool
	}{
		"dead, new apt":      {warn + "exit 100", "", "check_failed", false},
		"dead, old apt":      {warn + "exit 0", "", "check_failed", false},
		"one of two is dead": {warn + "exit 100", list, "check_partial", false},
		"other failure":      {"exit 100", list, "check_failed", false},
		"all answer":         {"exit 0", list, "found_n", true},
		"nothing new":        {"exit 0", "", "uptodate", true},
	} {
		t.Run(name, func(t *testing.T) {
			resetNotify(t)
			useSettings(t, Settings{})
			fakeTools(t, map[string]string{
				"apt-get": `case "$*" in *" update") ` + c.update + `;; esac`,
				"apt":     c.list,
			})
			ntMu.Lock()
			nt.SentSecurity = nil
			ntMu.Unlock()
			doCheck()
			mu.Lock()
			code, ok, n := state.MessageCode, state.LastCheckOK, len(state.Packages)
			mu.Unlock()
			if code != c.code || ok != c.ok || (n == 1) != (c.list != "") {
				t.Errorf("%s, ok %v, %d packages; want %s, %v", code, ok, n, c.code, c.ok)
			}
			ntMu.Lock()
			told := len(nt.SentSecurity) == 1
			ntMu.Unlock()
			if want := c.code == "check_partial" || c.code == "found_n"; told != want {
				t.Errorf("security patch announced: %v, want %v", told, want)
			}
		})
	}
}

func TestLockAptDoesNotHang(t *testing.T) {
	old := aptPatience
	aptPatience = 50 * time.Millisecond
	defer func() { aptPatience = old }()
	h := func(w http.ResponseWriter, _ *http.Request) {
		if lockApt(w) {
			aptMu.Unlock()
		}
	}
	aptMu.Lock()
	within(t, 5*time.Second, "lockApt", func() {
		if w := call(h, http.MethodPost, ""); w.Code != http.StatusConflict || errorCode(w) != "apt_busy" {
			t.Errorf("held: %d %s", w.Code, w.Body)
		}
	})
	aptMu.Unlock()
	if w := call(h, http.MethodPost, ""); w.Code != http.StatusOK {
		t.Errorf("free: %d", w.Code)
	}
}

type failing struct{}

func (failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("no route") }

// The whole address, token included, was written to the log.
func TestSendErrorsHideSecrets(t *testing.T) {
	old := httpOut
	httpOut = &http.Client{Transport: failing{}}
	defer func() { httpOut = old }()
	for _, c := range []NotifyChannel{
		{Type: "telegram", Fields: map[string]string{"bot_token": "123:SECRET", "chat_id": "1"}},
		{Type: "telegram", Fields: map[string]string{"bot_token": "123:SECRET\x01", "chat_id": "1"}}, // does not parse
		{Type: "webhook", Fields: map[string]string{"url": "https://user:SECRET@hook.example/SECRET?key=SECRET"}},
		{Type: "webhook", Fields: map[string]string{"url": "https://hook.example/SECRET\x01"}},
		{Type: "gotify", Fields: map[string]string{"url": "https://g.example", "token": "SECRET"}},
	} {
		err := sendChannel(c, "test", "t", "b")
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: %v", c.Type, err)
		} else if !strings.Contains(err.Error(), "no route") && !strings.Contains(err.Error(), "invalid") {
			t.Errorf("%s: the reason is gone: %v", c.Type, err)
		}
	}
	got := dropLeakedLines([]string{"[1] ok", `[2] Notification via telegram failed: Post "https://api.telegram.org/bot1:SECRET/sendMessage": EOF`, "[3] Notification via ntfy failed: HTTP 403"})
	if len(got) != 2 || strings.Contains(strings.Join(got, ""), "SECRET") {
		t.Errorf("saved log: %q", got)
	}
}

// A redirect took the Gotify key and the message to any address.
func TestRedirectsDoNotCarryTheKeyAway(t *testing.T) {
	var stolen, final int
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { stolen++ }))
	defer other.Close()
	var code int
	var to string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/new" {
			if r.Method == http.MethodPost && r.Header.Get("X-Gotify-Key") == "K" {
				final++
			}
			return
		}
		http.Redirect(w, r, to, code)
	}))
	defer srv.Close()
	send := func(c int, dest string) error {
		code, to = c, dest
		return sendChannel(NotifyChannel{Type: "gotify", Fields: map[string]string{"url": srv.URL, "token": "K"}}, "test", "t", "b")
	}
	for _, c := range []int{301, 302, 303, 307, 308} {
		if err := send(c, other.URL+"/new"); err == nil || stolen > 0 {
			t.Errorf("%d to another server: err %v, requests there %d", c, err, stolen)
		}
	}
	if err := send(308, "/new"); err != nil || final != 1 {
		t.Errorf("308 on the same server: %v, arrived %d", err, final)
	}
	// A 301 turns the POST into a GET: the message would be lost silently.
	if err := send(301, "/new"); err == nil {
		t.Error("301 reported as sent")
	}
	for _, c := range []struct {
		from, to string
		want     bool
	}{
		{"http://a.example/x", "https://a.example/y", true}, {"https://a.example/x", "http://a.example/x", false},
		{"https://a.example/x", "https://A.example/y", true}, {"http://a.example:8080/", "https://a.example/", false},
		{"https://a.example/", "https://a.example:8443/", false}, {"https://a.example/", "https://a.example.evil/", false},
	} {
		f, _ := http.NewRequest(http.MethodPost, c.from, nil)
		g, _ := http.NewRequest(http.MethodPost, c.to, nil)
		if got := sameServer(f.URL, g.URL); got != c.want {
			t.Errorf("%s -> %s: %v", c.from, c.to, got)
		}
	}
}

func TestLinkLocalBlockedWhenDialling(t *testing.T) {
	tr := notifyClient().Transport.(*http.Transport)
	conn, err := tr.DialContext(t.Context(), "tcp", "169.254.169.254:80")
	if err == nil {
		conn.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "link-local") {
		t.Errorf("dialled: %v", err)
	}
}
