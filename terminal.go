package main

// Terminal: a shell on the host in the browser (xterm.js).
//
// The shell starts as the machine's normal login user, not root. A root shell
// is a separate session and starts only after the current password is entered
// again. Output goes to the browser as Server-Sent Events (works through the
// Home OS proxy, no WebSocket library needed); keys and resizes come back as
// POSTs. Off by default; turning it on asks for the password again. Only a
// signed-in browser session can use it (never an API token), and only when
// sign-in is on. A shell belongs to the sign-in session that opened it and ends
// with it.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	termMaxSessions = 3 // per sign-in session: it cannot see or close the shells of others
	termMaxTotal    = 9
	termBacklog     = 128 * 1024 // output kept for a reconnecting browser
	termIdle        = 30 * time.Minute
)

type termSession struct {
	ID      string
	Owner   string // sign-in session (cookie) that opened it; nobody else may use it
	User    string // Ubuntu Update account that opened it
	Login   string // Unix account the shell runs as ("root" when elevated)
	Root    bool
	Started time.Time
	ptmx    *os.File
	cmd     *exec.Cmd

	mu      sync.Mutex
	buf     []byte // last termBacklog bytes of output
	seq     int64  // bytes written so far (buf ends at seq)
	subs    map[chan struct{}]bool
	exited  bool
	lastUse time.Time
}

var (
	termMu       sync.Mutex
	termSessions = map[string]*termSession{}
	termCfgMu    sync.Mutex
)

type termConfig struct {
	Enabled bool   `json:"enabled"`
	By      string `json:"by,omitempty"`
	At      string `json:"at,omitempty"`
}

func termConfigFile() string { return filepath.Join("data", "terminal.json") }

func loadTermConfig() termConfig {
	termCfgMu.Lock()
	defer termCfgMu.Unlock()
	var c termConfig
	if !loadJSON(termConfigFile(), &c) {
		return termConfig{} // off
	}
	return c
}

func saveTermConfig(c termConfig) {
	termCfgMu.Lock()
	defer termCfgMu.Unlock()
	_ = saveJSON(termConfigFile(), c)
}

// --- PTY (Linux, no cgo) ---

func ioctl(fd uintptr, req uintptr, arg uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); e != 0 {
		return e
	}
	return nil
}

func openPTY() (ptmx, tty *os.File, err error) {
	ptmx, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	var unlock int32
	if err = ioctl(ptmx.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		ptmx.Close()
		return nil, nil, err
	}
	var n uint32
	if err = ioctl(ptmx.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))); err != nil {
		ptmx.Close()
		return nil, nil, err
	}
	tty, err = os.OpenFile("/dev/pts/"+strconv.FormatUint(uint64(n), 10), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		ptmx.Close()
		return nil, nil, err
	}
	return ptmx, tty, nil
}

func setWinsize(f *os.File, cols, rows int) {
	if cols < 10 || cols > 500 || rows < 3 || rows > 300 {
		return
	}
	ws := struct{ Row, Col, X, Y uint16 }{uint16(rows), uint16(cols), 0, 0}
	_ = ioctl(f.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
}

var (
	unixUserRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,31}$`)
	unixGIDRe  = regexp.MustCompile(`^[0-9]{1,10}$`)
)

// hostAcct is a human login on the machine (uid 1000–59999, a real shell).
type hostAcct struct {
	Name string
	UID  int
	GID  string
}

// pickLoginUser chooses who a new terminal starts as. A member of sudo or
// admin wins; otherwise the lowest uid. Root and nologin accounts are ignored.
func pickLoginUser(passwd, groups string) (hostAcct, bool) {
	sudoGID := map[string]bool{}
	sudoName := map[string]bool{}
	for _, line := range strings.Split(groups, "\n") {
		p := strings.Split(line, ":")
		if len(p) < 4 {
			continue
		}
		if p[2] != "" {
			sudoGID[p[2]] = true
		}
		for _, n := range strings.Split(p[3], ",") {
			n = strings.TrimSpace(n)
			if unixUserRe.MatchString(n) {
				sudoName[n] = true
			}
		}
	}
	var best hostAcct
	found, bestPriv := false, false
	for _, line := range strings.Split(passwd, "\n") {
		p := strings.Split(line, ":")
		if len(p) < 7 || !unixUserRe.MatchString(p[0]) || !unixGIDRe.MatchString(p[3]) {
			continue
		}
		uid, err := strconv.Atoi(p[2])
		if err != nil || uid < 1000 || uid > 59999 {
			continue
		}
		shell := p[6]
		if shell == "" || strings.Contains(shell, "nologin") || strings.HasSuffix(shell, "/false") {
			continue
		}
		priv := sudoName[p[0]] || sudoGID[p[3]]
		if !found || (priv && !bestPriv) || (priv == bestPriv && uid < best.UID) {
			best = hostAcct{Name: p[0], UID: uid, GID: p[3]}
			bestPriv = priv
			found = true
		}
	}
	return best, found
}

func lookupLoginUser() (hostAcct, bool) {
	groups := runOutput([]string{"getent", "group", "sudo"}) + "\n" + runOutput([]string{"getent", "group", "admin"})
	return pickLoginUser(runOutput([]string{"getent", "passwd"}), groups)
}

// shellPlan builds the argv for one session. asRoot is the elevated session,
// which the HTTP handler only requests after the password checked out.
// Otherwise the shell is the login user with root's capabilities cleared, so
// the prompt is not root. A bad account name is refused, never interpolated.
func shellPlan(asRoot bool, acct hostAcct, hasUser bool) (argv []string, login string, root bool, code string) {
	if asRoot {
		sh := []string{"/bin/bash", "-l"}
		if _, err := os.Stat("/bin/bash"); err != nil && !hostMode {
			sh = []string{"/bin/sh", "-l"}
		}
		return hostCmd(sh), "root", true, ""
	}
	if !hasUser || !unixUserRe.MatchString(acct.Name) || !unixGIDRe.MatchString(acct.GID) {
		return nil, "", false, "no_user"
	}
	// setpriv drops to that user. --reset-env keeps TERM and sets HOME, USER
	// and PATH from the account. Capabilities inherited from this process
	// (the container is privileged) are cleared. sudo still works the way the
	// machine configured it, and asks for that account's password.
	return hostCmd([]string{
		"setpriv",
		"--reuid=" + acct.Name,
		"--regid=" + acct.GID,
		"--init-groups",
		"--inh-caps=-all",
		"--ambient-caps=-all",
		"--reset-env",
		"--",
		"/bin/bash", "-l",
	}), acct.Name, false, ""
}

func termEnv(root bool) []string {
	env := []string{
		"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=C.UTF-8",
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin",
	}
	if root {
		env = append(env, "HOME=/root", "USER=root", "LOGNAME=root", "SHELL=/bin/bash")
	}
	return env
}

func startTerminal(owner, actor string, cols, rows int, asRoot bool) (*termSession, error) {
	acct, hasUser := hostAcct{}, false
	if !asRoot {
		acct, hasUser = lookupLoginUser()
	}
	argv, login, root, code := shellPlan(asRoot, acct, hasUser)
	if code != "" {
		return nil, errors.New(code)
	}
	termMu.Lock()
	defer termMu.Unlock()
	live, mine := 0, 0
	for _, s := range termSessions {
		if !s.isExited() {
			live++
			if s.Owner == owner {
				mine++
			}
		}
	}
	if mine >= termMaxSessions || live >= termMaxTotal {
		return nil, errors.New("too_many")
	}
	ptmx, tty, err := openPTY()
	if err != nil {
		return nil, err
	}
	setWinsize(ptmx, cols, rows)
	c := exec.Command(argv[0], argv[1:]...)
	c.Env = termEnv(root)
	c.Dir = "/"
	c.Stdin, c.Stdout, c.Stderr = tty, tty, tty
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := c.Start(); err != nil {
		ptmx.Close()
		tty.Close()
		return nil, err
	}
	tty.Close()
	s := &termSession{ID: randomToken(12), Owner: owner, User: actor, Login: login, Root: root, Started: time.Now(), ptmx: ptmx, cmd: c,
		subs: map[chan struct{}]bool{}, lastUse: time.Now()}
	termSessions[s.ID] = s
	go s.pump()
	return s, nil
}

func (s *termSession) isExited() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exited
}

func (s *termSession) pump() {
	b := make([]byte, 16*1024)
	for {
		n, err := s.ptmx.Read(b)
		if n > 0 {
			s.mu.Lock()
			s.buf = append(s.buf, b[:n]...)
			if len(s.buf) > termBacklog {
				s.buf = append([]byte(nil), s.buf[len(s.buf)-termBacklog:]...)
			}
			s.seq += int64(n)
			s.notifyLocked()
			s.mu.Unlock()
		}
		if err != nil {
			break
		}
	}
	_ = s.cmd.Wait()
	s.ptmx.Close()
	s.mu.Lock()
	s.exited = true
	s.notifyLocked()
	s.mu.Unlock()
	audit(s.User, "terminal_close", s.ID[:6], "")
}

func (s *termSession) notifyLocked() {
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *termSession) kill() {
	if s.cmd.Process != nil {
		// The shell leads its own session: signal the whole process group.
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGHUP)
		time.AfterFunc(2*time.Second, func() {
			if !s.isExited() {
				_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
			}
		})
	}
}

// reapTerminals closes shells nobody has looked at for termIdle.
func reapTerminals() {
	for {
		time.Sleep(time.Minute)
		closeOrphanTerminals()
		termMu.Lock()
		for id, s := range termSessions {
			s.mu.Lock()
			idle := len(s.subs) == 0 && time.Since(s.lastUse) > termIdle
			exited := s.exited && len(s.subs) == 0 && time.Since(s.lastUse) > time.Minute
			s.mu.Unlock()
			if idle {
				s.kill()
			}
			if exited {
				delete(termSessions, id)
			}
		}
		termMu.Unlock()
	}
}

// getTerm finds a shell of the session making the request. Another session gets
// nil, also when it knows the id: typing into a root shell that someone else
// opened with the password would be root without the password.
func getTerm(r *http.Request, id string) *termSession {
	owner := sessionID(r)
	termMu.Lock()
	defer termMu.Unlock()
	if s := termSessions[id]; s != nil && owner != "" && s.Owner == owner {
		return s
	}
	return nil
}

// closeOrphanTerminals ends shells whose sign-in session is over (signed out,
// expired, password changed). Nobody could reach or close them any more.
func closeOrphanTerminals() {
	termMu.Lock()
	defer termMu.Unlock()
	for _, s := range termSessions {
		sessMu.Lock()
		o, ok := sessions[s.Owner]
		sessMu.Unlock()
		if (!ok || time.Now().After(o.ExpiresAt)) && !s.isExited() {
			s.kill()
		}
	}
}

// --- HTTP ---

// termAllowed: sign-in is on and the terminal is turned on.
func termAllowed(w http.ResponseWriter) bool {
	if !isAuthEnabled() {
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "needs_login"})
		return false
	}
	if !loadTermConfig().Enabled {
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]any{"ok": false, "error": "terminal_off"})
		return false
	}
	return true
}

func handleTerminalInfo(w http.ResponseWriter, r *http.Request) {
	c := loadTermConfig()
	type sess struct {
		ID      string `json:"id"`
		User    string `json:"user"`
		Login   string `json:"login"`
		Root    bool   `json:"root"`
		Started int64  `json:"started"`
	}
	list := []sess{}
	owner := sessionID(r)
	termMu.Lock()
	for _, s := range termSessions {
		if s.Owner == owner && !s.isExited() {
			list = append(list, sess{s.ID, s.User, s.Login, s.Root, s.Started.Unix()})
		}
	}
	termMu.Unlock()
	acct, ok := lookupLoginUser()
	login := ""
	if ok {
		login = acct.Name
	}
	writeJSON(w, map[string]any{"ok": true, "enabled": c.Enabled && isAuthEnabled(), "login": isAuthEnabled(),
		"host": hostMode, "login_user": login, "sessions": list, "by": c.By, "at": c.At})
}

func handleTerminalEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Enabled  bool   `json:"enabled"`
		Password string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	if body.Enabled {
		if !isAuthEnabled() {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, map[string]any{"ok": false, "error": "needs_login"})
			return
		}
		if rejectIfDefaultPassword(w) {
			return
		}
		if !checkCurrentPassword(w, r, body.Password) {
			return
		}
	}
	user := sessionUser(r)
	c := termConfig{Enabled: body.Enabled}
	if body.Enabled {
		c.By, c.At = user, time.Now().Format("02/01/2006 15:04")
	} else {
		termMu.Lock()
		for _, s := range termSessions {
			s.kill()
		}
		termMu.Unlock()
	}
	saveTermConfig(c)
	audit(user, map[bool]string{true: "terminal_enable", false: "terminal_disable"}[body.Enabled], "", clientIP(r))
	writeJSON(w, map[string]any{"ok": true, "enabled": c.Enabled})
}

func handleTerminalOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !termAllowed(w) {
		return
	}
	var body struct {
		Cols     int    `json:"cols"`
		Rows     int    `json:"rows"`
		Root     bool   `json:"root"`
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	if body.Root && rejectIfDefaultPassword(w) {
		return
	}
	// A Home OS ticket signs in without the password, so its session has to
	// enter it for any shell, not only for root.
	sess, _ := getValidSession(r)
	if (body.Root || sess.Via == "homeos") && !checkCurrentPassword(w, r, body.Password) {
		return
	}
	user := sessionUser(r)
	s, err := startTerminal(sessionID(r), user, body.Cols, body.Rows, body.Root)
	if err != nil {
		code := "start_failed"
		status := http.StatusConflict
		if err.Error() == "too_many" || err.Error() == "no_user" {
			code = err.Error()
		}
		if code == "no_user" {
			status = http.StatusForbidden
		}
		w.WriteHeader(status)
		writeJSON(w, map[string]any{"ok": false, "error": code, "detail": err.Error()})
		return
	}
	audit(user, "terminal_open", s.Login, clientIP(r))
	writeJSON(w, map[string]any{"ok": true, "id": s.ID, "root": s.Root, "login": s.Login})
}

// handleTerminalStream: SSE. "o" events carry base64 output, "x" = shell ended.
// ?from=<seq> resumes after a reconnect without repeating output.
func handleTerminalStream(w http.ResponseWriter, r *http.Request) {
	if !termAllowed(w) {
		return
	}
	s := getTerm(r, r.URL.Query().Get("id"))
	if s == nil {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{"ok": false, "error": "not_found"})
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.subs[ch] = true
	s.lastUse = time.Now()
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.lastUse = time.Now()
		s.mu.Unlock()
	}()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	sent := from
	ch <- struct{}{}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			_ = rc.Flush()
			continue
		case <-ch:
		}
		s.mu.Lock()
		start := s.seq - int64(len(s.buf))
		if sent < start || sent > s.seq {
			sent = start
		}
		chunk := append([]byte(nil), s.buf[sent-start:]...)
		sent = s.seq
		exited := s.exited
		s.mu.Unlock()
		if len(chunk) > 0 {
			if _, err := fmt.Fprintf(w, "event: o\nid: %d\ndata: %s\n\n", sent, base64.StdEncoding.EncodeToString(chunk)); err != nil {
				return
			}
		}
		if exited {
			fmt.Fprint(w, "event: x\ndata: 1\n\n")
			_ = rc.Flush()
			return
		}
		_ = rc.Flush()
	}
}

func handleTerminalInput(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !termAllowed(w) {
		return
	}
	var body struct {
		ID   string `json:"id"`
		Data string `json:"data"`
		Cols int    `json:"cols"`
		Rows int    `json:"rows"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&body) != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	s := getTerm(r, body.ID)
	if s == nil || s.isExited() {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{"ok": false, "error": "not_found"})
		return
	}
	if body.Cols > 0 {
		setWinsize(s.ptmx, body.Cols, body.Rows)
	}
	if body.Data != "" {
		if _, err := s.ptmx.Write([]byte(body.Data)); err != nil {
			w.WriteHeader(http.StatusGone)
			writeJSON(w, map[string]any{"ok": false, "error": "closed"})
			return
		}
	}
	s.mu.Lock()
	s.lastUse = time.Now()
	s.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true})
}

func handleTerminalClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	if s := getTerm(r, body.ID); s != nil {
		s.kill()
	}
	writeJSON(w, map[string]any{"ok": true})
}
