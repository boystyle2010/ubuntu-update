package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Progress of the running (or last) upgrade, shown by the progress sheet and
// returned by GET /api/status as "progress". The shape follows the `progress`
// of AppManager Pro jobs ({stage, percent}) so Home OS can show it the same way.
type Progress struct {
	Active     bool           `json:"active"`
	Kind       string         `json:"kind"`             // all | one | security | auto
	Target     string         `json:"target,omitempty"` // package for kind "one"
	Stage      string         `json:"stage"`            // prepare | download | install | configure | cleanup | done | failed
	Percent    int            `json:"percent"`
	Pkg        string         `json:"pkg,omitempty"`       // package being unpacked / configured
	Waiting    string         `json:"waiting,omitempty"`   // program holding the apt / dpkg lock while apt waits for it
	Done       int            `json:"done"`                // downloaded files
	Total      int            `json:"total"`               // files to download
	Size       string         `json:"size,omitempty"`      // "12.3 MB" to download
	Count      int            `json:"count"`               // packages asked for
	Units      []string       `json:"units,omitempty"`     // services a restart job is bringing back
	FailedAt   string         `json:"failed_at,omitempty"` // stage reached when it failed
	StartedAt  int64          `json:"started_at"`
	FinishedAt int64          `json:"finished_at,omitempty"`
	Result     *UpgradeResult `json:"result,omitempty"`
}

// UpgradeResult is the summary shown when the upgrade ends.
type UpgradeResult struct {
	OK        bool     `json:"ok"`
	Upgraded  int      `json:"upgraded"`
	Installed int      `json:"installed"` // newly installed (dependencies)
	Failed    []string `json:"failed"`    // packages dpkg could not process
	ErrorCode string   `json:"error_code,omitempty"`
	ErrorLine string   `json:"error_line,omitempty"`
	Reboot    bool     `json:"reboot"`
	Outcome   string   `json:"outcome,omitempty"` // livepatch: none | available | pending | applied
}

var (
	summaryRe  = regexp.MustCompile(`^(\d+) upgraded, (\d+) newly installed, (\d+) to remove and (\d+) not upgraded`)
	needGetRe  = regexp.MustCompile(`^Need to get ([0-9.,]+ [kMG]?B)(?:/[0-9.,]+ [kMG]?B)? of archives`)
	dlFileRe   = regexp.MustCompile(`file (\d+) of (\d+)`)
	failPkgRe  = regexp.MustCompile(`^\s+([a-z0-9][a-z0-9.+\-]*)(?::[a-z0-9]+)?\s*$`)
	lockHeldRe = regexp.MustCompile(`held by process \d+ \(([^)]{1,40})\)`)
	// aptLockWait: how long apt waits for a lock held by another program
	// (unattended-upgrades, apt-daily, a shell session) instead of failing at once.
	aptLockWait = "300"
	aptOptions  = []string{"-o", "APT::Status-Fd=1", "-o", "Dpkg::Use-Pty=0", "-o", "DPkg::Lock::Timeout=" + aptLockWait,
		"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}
)

// aptTracker turns apt-get output (normal lines + Status-Fd lines) into Progress.
type aptTracker struct {
	p          *Progress
	res        UpgradeResult
	inFailList bool
	waitLogged bool
	tail       []string // recent apt lines, so a dpkg failure can show the real reason
}

func newTracker(p *Progress) *aptTracker {
	return &aptTracker{p: p, res: UpgradeResult{Failed: []string{}}}
}

// splitStatus parses "pmstatus:<pkg[:arch]>:<percent>:<message>" (the package
// name may hold a ':' for the architecture, the message may hold ':' too).
func splitStatus(rest string) (string, float64, string, bool) {
	f := strings.Split(rest, ":")
	for i := 1; i < len(f); i++ {
		if v, err := strconv.ParseFloat(f[i], 64); err == nil {
			return strings.Join(f[:i], ":"), v, strings.Join(f[i+1:], ":"), true
		}
	}
	return "", 0, "", false
}

func (t *aptTracker) setPercent(v int) {
	if v > 99 {
		v = 99
	}
	if v > t.p.Percent {
		t.p.Percent = v
	}
}

// feed handles one output line. It returns false for Status-Fd lines, which are
// not written to the Terminal Log.
func (t *aptTracker) feed(line string) bool {
	trim := strings.TrimSpace(line)
	if trim != "" && !strings.HasPrefix(trim, "dlstatus:") && !strings.HasPrefix(trim, "pmstatus:") && !strings.HasPrefix(trim, "pmconffile:") {
		t.tail = append(t.tail, trim)
		if len(t.tail) > 50 {
			t.tail = append([]string(nil), t.tail[len(t.tail)-50:]...)
		}
	}
	if strings.HasPrefix(line, "dlstatus:") || strings.HasPrefix(line, "pmstatus:") {
		t.p.Waiting = "" // apt got the lock
	}
	if strings.Contains(line, "Waiting for cache lock") {
		// apt waits for a lock held by another program (DPkg::Lock::Timeout).
		// The message is redrawn every second: log it once, show who holds it.
		t.p.Waiting = "apt"
		if m := lockHeldRe.FindStringSubmatch(line); m != nil {
			t.p.Waiting = m[1]
		}
		show := !t.waitLogged
		t.waitLogged = true
		return show
	}
	switch {
	case strings.HasPrefix(line, "dlstatus:"):
		_, pct, msg, ok := splitStatus(strings.TrimPrefix(line, "dlstatus:"))
		if !ok {
			return false
		}
		t.p.Stage = "download"
		if m := dlFileRe.FindStringSubmatch(msg); m != nil {
			t.p.Done, _ = strconv.Atoi(m[1])
			t.p.Total, _ = strconv.Atoi(m[2])
		}
		t.setPercent(5 + int(pct*0.35))
		return false
	case strings.HasPrefix(line, "pmstatus:"):
		pkg, pct, msg, ok := splitStatus(strings.TrimPrefix(line, "pmstatus:"))
		if !ok {
			return false
		}
		if t.p.Stage == "download" && t.p.Total > 0 {
			t.p.Done = t.p.Total
		}
		if i := strings.IndexByte(pkg, ':'); i > 0 {
			pkg = pkg[:i]
		}
		if pkg != "" && pkg != "dpkg-exec" {
			t.p.Pkg = pkg
		}
		low := strings.ToLower(msg)
		switch {
		case strings.Contains(low, "trigger"):
			t.p.Stage = "cleanup"
		case strings.Contains(low, "configur") || strings.HasPrefix(low, "installed") || strings.HasPrefix(low, "setting up"):
			t.p.Stage = "configure"
		default:
			if t.p.Stage != "configure" && t.p.Stage != "cleanup" {
				t.p.Stage = "install"
			}
		}
		t.setPercent(40 + int(pct*0.55))
		return false
	case strings.HasPrefix(line, "pmerror:"):
		pkg, _, msg, ok := splitStatus(strings.TrimPrefix(line, "pmerror:"))
		if ok {
			t.addFailed(pkg)
			t.res.ErrorLine = strings.TrimSpace(pkg + ": " + msg)
		}
		return true
	case strings.HasPrefix(line, "pmconffile:"):
		return false
	}

	if m := needGetRe.FindStringSubmatch(trim); m != nil {
		t.p.Size = m[1]
	}
	if m := summaryRe.FindStringSubmatch(trim); m != nil {
		t.res.Upgraded, _ = strconv.Atoi(m[1])
		t.res.Installed, _ = strconv.Atoi(m[2])
	}
	if strings.HasPrefix(trim, "Errors were encountered while processing") {
		t.inFailList = true
		return true
	}
	if t.inFailList {
		if m := failPkgRe.FindStringSubmatch(line); m != nil {
			t.addFailed(m[1])
			return true
		}
		t.inFailList = false
	}
	if code := aptErrorCode(trim); code != "" && (t.res.ErrorCode == "" || t.res.ErrorCode == "generic") {
		t.res.ErrorCode = code
		t.res.ErrorLine = trim
	} else if strings.HasPrefix(trim, "E: ") && t.res.ErrorCode == "" {
		t.res.ErrorCode = "generic"
		t.res.ErrorLine = trim
	}
	if strings.Contains(trim, "Sub-process /usr/bin/dpkg returned an error code") || strings.Contains(strings.ToLower(trim), "dpkg: error processing") {
		if cause := dpkgCause(t.tail); cause != "" {
			if t.res.ErrorCode == "" || t.res.ErrorCode == "generic" {
				t.res.ErrorCode = "generic"
			}
			t.res.ErrorLine = cause
		}
	}
	return true
}

// dpkgCause is the maintainer-script failure hidden above apt's generic
// "dpkg returned an error code (1)". The generic line stays when nothing
// more specific was printed.
func dpkgCause(lines []string) string {
	var keep []string
	for _, l := range lines {
		low := strings.ToLower(l)
		if strings.Contains(low, "sub-process /usr/bin/dpkg returned") {
			continue
		}
		if strings.Contains(low, "dpkg: error") || strings.Contains(low, "returned error exit status") ||
			strings.Contains(low, "no space left") || strings.Contains(low, "update-initramfs") ||
			strings.Contains(low, "mkinitramfs") || strings.Contains(low, "dkms") ||
			strings.Contains(low, "not enough free space") || strings.HasPrefix(l, "E: ") {
			keep = append(keep, l)
		}
	}
	if len(keep) == 0 {
		return ""
	}
	if len(keep) > 8 {
		keep = keep[len(keep)-8:]
	}
	return strings.Join(keep, "\n")
}

func (t *aptTracker) addFailed(pkg string) {
	if i := strings.IndexByte(pkg, ':'); i > 0 {
		pkg = pkg[:i]
	}
	if pkg == "" {
		return
	}
	for _, f := range t.res.Failed {
		if f == pkg {
			return
		}
	}
	t.res.Failed = append(t.res.Failed, pkg)
}

// take feeds one output line to the tracker and writes it to the Terminal Log
// when it is not a Status-Fd line. Empty lines are skipped.
func (t *aptTracker) take(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	mu.Lock()
	show := t.feed(line)
	mu.Unlock()
	if show {
		addLog(line)
	}
}

// aptErrorCode recognises the common apt failures that have a simple fix.
func aptErrorCode(line string) string {
	l := strings.ToLower(line)
	switch {
	case strings.Contains(l, "dpkg was interrupted"):
		return "dpkg_interrupted"
	case strings.Contains(l, "could not get lock") || strings.Contains(l, "unable to acquire the dpkg frontend lock") ||
		strings.Contains(l, "unable to lock the administration directory"):
		return "dpkg_locked"
	case strings.Contains(l, "no space left on device") || strings.Contains(l, "you don't have enough free space"):
		return "disk_full"
	case strings.Contains(l, "temporary failure resolving") || strings.Contains(l, "failed to fetch") ||
		strings.Contains(l, "could not resolve") || strings.Contains(l, "unable to fetch some archives") ||
		strings.Contains(l, "network is unreachable") || strings.Contains(l, "connection timed out"):
		return "network"
	}
	return ""
}

// aptCmd is the full apt-get command line for args.
func aptCmd(args []string) []string {
	cmd := append([]string{"env", "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive", "apt-get"}, aptOptions...)
	return append(cmd, args...)
}

// upgradeActions: kind of an update -> its action in the history.
var upgradeActions = map[string]string{"all": "upgrade_all", "one": "upgrade_one", "security": "auto_security", "auto": "auto_update", "repair": "dpkg_repair"}

// startUpgrade marks an upgrade as running (false when one already runs) and
// resets the progress. Called synchronously by the API so a second tap is refused.
func startUpgrade(kind, target string, count int) bool {
	mu.Lock()
	defer mu.Unlock()
	if state.Updating || rebooting {
		return false
	}
	state.Updating = true
	switch kind {
	case "all", "auto":
		state.UpdatingPkg = "all"
	case "security":
		state.UpdatingPkg = "security"
	case "repair":
		state.UpdatingPkg = "repair"
	default:
		state.UpdatingPkg = target
	}
	state.Progress = &Progress{
		Active: true, Kind: kind, Target: target, Stage: "prepare", Percent: 2,
		Count: count, StartedAt: time.Now().Unix(),
	}
	return true
}

// upgradeNames returns the packages an upgrade of this kind installs.
func upgradeNames(kind, target string) []string {
	mu.Lock()
	defer mu.Unlock()
	if kind == "one" {
		return []string{target}
	}
	held := map[string]bool{}
	for _, h := range state.Held {
		held[h] = true
		held[bareName(h)] = true // libc6:i386 held keeps libc6 back too
	}
	names := []string{}
	for _, p := range state.Packages {
		if held[p.Name] || held[bareName(p.Name)] {
			continue // apt-get would refuse to change a held package
		}
		if p.Phased && !state.Settings.IncludePhased {
			continue // Ubuntu holds this update back for now (phased rollout)
		}
		if (kind == "security" || kind == "auto") && restartsDocker(bareName(p.Name)) {
			continue // a Docker upgrade restarts the daemon and drops this app; do it by hand
		}
		if kind == "security" && !p.Security {
			continue
		}
		if kind == "auto" && state.Settings.Schedule.SecurityOnly && !p.Security {
			continue
		}
		names = append(names, p.Name)
	}
	return names
}

// restartsDocker is true for the packages whose upgrade restarts the Docker
// daemon and therefore stops this container. Manual Update still installs them.
func restartsDocker(name string) bool {
	switch name {
	case "docker-ce", "docker-ce-cli", "docker-ce-rootless-extras", "docker.io",
		"docker-buildx-plugin", "docker-compose-plugin", "docker-model-plugin",
		"containerd", "containerd.io":
		return true
	}
	return false
}

// dockerLeftOut lists those packages when an automatic run will skip them.
func dockerLeftOut(kind string) []string {
	if kind != "security" && kind != "auto" {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	var out []string
	for _, p := range state.Packages {
		if restartsDocker(bareName(p.Name)) {
			out = append(out, p.Name)
		}
	}
	return out
}

// runUpgrade installs the packages, then records the result. startUpgrade must
// have returned true. kind "repair" finishes an interrupted dpkg run.
func runUpgrade(kind, target string, names []string) {
	finishUpgrade(kind, target, names, func(tr *aptTracker) int {
		meta := &aptJob{Kind: kind, Target: target, Names: names, Count: len(names)}
		if kind == "repair" {
			addLog("Repairing dpkg on HOST (dpkg --configure -a)...")
			return runHostTracked(repairCmd, "dpkg --configure -a && apt-get -f install", tr, meta)
		}
		if len(names) == 0 {
			return 0
		}
		if err := createSnapshot(); err != nil {
			addLog("Snapshot failed, update not started: " + err.Error())
			return 1
		}
		if dpkgInterrupted() {
			// A previous run was cut off: finish it first, or apt refuses to start.
			addLog("dpkg was interrupted earlier — running dpkg --configure -a first...")
			if rc := runHostTracked(repairCmd, "dpkg --configure -a && apt-get -f install", tr, meta); rc != 0 {
				return rc
			}
		}
		addLog("Updating " + strconv.Itoa(len(names)) + " package(s) on HOST...")
		args := append([]string{"install", "-y", "--only-upgrade", "--"}, names...)
		return runHostTracked(aptCmd(args), "apt-get "+strings.Join(args, " "), tr, meta)
	})
}

// failureCode names why a job failed when its output did not.
func failureCode(rc int, code string) string {
	switch {
	case code != "" && code != "generic":
		return code
	case timedOut(rc):
		return "timeout"
	}
	return "generic"
}

// finishUpgrade runs run (under aptMu) and records the result.
func finishUpgrade(kind, target string, names []string, run func(tr *aptTracker) int) {
	mu.Lock()
	prog := state.Progress
	mu.Unlock()
	tr := newTracker(prog)

	aptMu.Lock()
	rc := run(tr)
	aptMu.Unlock()

	mu.Lock()
	reached := prog.Stage
	prog.Stage = "cleanup"
	if prog.Percent < 95 {
		prog.Percent = 95
	}
	prog.Pkg = ""
	prog.Waiting = ""
	mu.Unlock()
	getSystemInfo()

	res := tr.res
	res.OK = rc == 0
	if rc != 0 {
		res.ErrorCode = failureCode(rc, res.ErrorCode)
	}
	if rc == 0 {
		res.ErrorCode, res.ErrorLine = "", ""
		if res.Upgraded == 0 && len(names) > 0 {
			res.Upgraded = len(names)
		}
	}
	mu.Lock()
	res.Reboot = state.RebootRequired
	prog.Result = &res
	prog.Active = false
	prog.FinishedAt = time.Now().Unix()
	if rc == 0 {
		prog.Stage, prog.Percent = "done", 100
		setMessage("upgrade_done", 0, 0)
	} else {
		prog.FailedAt = reached
		prog.Stage = "failed"
		setMessage("upgrade_failed", 0, 0)
	}
	state.Updating = false
	state.UpdatingPkg = ""
	msg := state.Message
	mu.Unlock()

	addLog(msg)
	code := "ok"
	if rc != 0 {
		code = "failed"
		if kind == "security" || kind == "auto" {
			mu.Lock()
			lastAutoFail = time.Now() // no automatic retry loop after a failure
			mu.Unlock()
		}
	}
	action := upgradeActions[kind]
	addHistory(action, target, code, names)
	notifyUpgradeResult(kind, res, names)
	saveState()
	background(func() { doCheck() })
}
