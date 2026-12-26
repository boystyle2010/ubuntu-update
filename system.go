package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the runtime image has no tzdata; the host's zone is loaded by name
)

// BootInfo: kernels, /boot space and Livepatch (plan v0.6.0 item 10).
type BootInfo struct {
	RootTotal     int64         `json:"root_total"`
	BootFree      int64         `json:"boot_free"`
	BootTotal     int64         `json:"boot_total"`
	BootPercent   float64       `json:"boot_percent"` // used %
	BootOwn       bool          `json:"boot_own"`     // /boot is a separate partition
	Kernels       []string      `json:"kernels"`      // installed linux-image packages (versions)
	Running       string        `json:"running"`
	Livepatch     string        `json:"livepatch"` // "" (not installed) | on | off
	LivepatchInfo LivepatchInfo `json:"livepatch_info,omitempty"`
	Pro           ProStatus     `json:"pro"`
}

var tzNameRe = regexp.MustCompile(`^[A-Za-z0-9_+\-]+(/[A-Za-z0-9_+\-]+)*$`)

// useHostTimezone makes the schedule follow the host's clock (the container
// image runs in UTC).
func useHostTimezone() {
	name := strings.TrimSpace(runOutput([]string{"cat", "/etc/timezone"}))
	if name == "" {
		link := runOutput([]string{"readlink", "-f", "/etc/localtime"})
		if i := strings.Index(link, "zoneinfo/"); i >= 0 {
			name = link[i+len("zoneinfo/"):]
		}
	}
	if name == "" || !tzNameRe.MatchString(name) {
		return
	}
	if loc, err := time.LoadLocation(name); err == nil {
		time.Local = loc
	}
}

func dfBytes(path string) (total, avail int64) {
	out := runOutput([]string{"df", "--output=size,avail,target", "-B1", path})
	lines := strings.Split(out, "\n")
	if len(lines) >= 2 {
		fmt.Sscanf(strings.TrimSpace(lines[1]), "%d %d", &total, &avail)
	}
	return
}

func getBootInfo() BootInfo {
	b := BootInfo{Kernels: []string{}}
	b.RootTotal, _ = dfBytes("/")
	b.BootTotal, b.BootFree = dfBytes("/boot")
	tgt := runOutput([]string{"df", "--output=target", "/boot"})
	b.BootOwn = strings.HasSuffix(strings.TrimSpace(tgt), "/boot")
	if b.BootTotal > 0 {
		b.BootPercent = float64(b.BootTotal-b.BootFree) / float64(b.BootTotal) * 100
	}
	for _, l := range strings.Split(runOutput([]string{"dpkg-query", "-W", "-f=${Package} ${db:Status-Abbrev}\n", "linux-image-[0-9]*"}), "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && strings.HasPrefix(f[1], "ii") {
			b.Kernels = append(b.Kernels, strings.TrimPrefix(f[0], "linux-image-"))
		}
	}
	b.Running = runOutput([]string{"uname", "-r"})
	proJSON := proStatusRaw()
	lpRaw := livepatchRaw()
	b.Livepatch = parseLivepatch(proJSON, lpRaw)
	b.LivepatchInfo = parseLivepatchInfo(lpRaw)
	b.Pro = parseProStatus(proJSON)
	return b
}

var newReleaseRe = regexp.MustCompile(`New release '([^']+)' available`)

// checkReleaseUpgrade asks do-release-upgrade whether a new Ubuntu release is
// offered (plan v0.6.0 item 9: only shown, never run by this app).
func checkReleaseUpgrade() string {
	out, _ := outputFor(40*time.Second, []string{"sh", "-c", "command -v do-release-upgrade >/dev/null 2>&1 && LC_ALL=C do-release-upgrade -c 2>&1 || true"})
	if m := newReleaseRe.FindStringSubmatch(string(out)); m != nil {
		return m[1]
	}
	return ""
}

func getHostInfo() string {
	out := runOutput([]string{"cat", "/etc/os-release"})
	pretty := "Ubuntu host"
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			pretty = strings.Trim(strings.SplitN(line, "=", 2)[1], `"`)
		}
	}
	hostname := runOutput([]string{"hostname"})
	if hostname == "" {
		hostname = "?"
	}
	return fmt.Sprintf("%s — %s", hostname, pretty)
}

// jobs counts the work started in the background, so tests can wait for it
// before they put the settings it reads back.
var jobs sync.WaitGroup

func background(f func()) { jobs.Go(f) }

func getSystemInfo() {
	kernel := runOutput([]string{"uname", "-r"})
	uptime := runOutput([]string{"env", "LC_ALL=C", "uptime", "-p"})
	uptimeSecs := readUptimeSecs()

	var diskBytes int64
	diskFree := ""
	df := runOutput([]string{"df", "--output=avail", "-B1", "/"})
	lines := strings.Split(df, "\n")
	if len(lines) >= 2 {
		fmt.Sscanf(strings.TrimSpace(lines[1]), "%d", &diskBytes)
		diskFree = fmt.Sprintf("%.1f GB", float64(diskBytes)/1e9)
	}

	rebootFlag := runOutput([]string{"sh", "-c", "test -f /var/run/reboot-required && echo yes || echo no"})
	rebootReq := rebootFlag == "yes"

	var rebootPkgs []string
	if rebootReq {
		if pkgs := runOutput([]string{"cat", "/var/run/reboot-required.pkgs"}); pkgs != "" {
			rebootPkgs = strings.Split(pkgs, "\n")
		}
	}
	if rebootPkgs == nil {
		rebootPkgs = []string{}
	}
	var rebootSince int64
	if rebootReq {
		rebootSince = rebootSinceUnix()
	} else if rebootFlag == "no" { // not when the host gave no answer
		clearRebootSince()
	}
	auto := collectHostAuto()

	var heldList []string
	if held := runOutput([]string{"apt-mark", "showhold"}); held != "" {
		heldList = strings.Split(held, "\n")
	}
	if heldList == nil {
		heldList = []string{}
	}

	boot := getBootInfo()
	nrInstalled, services := collectNeedrestart()
	snaps := collectSnaps()

	mu.Lock()
	state.Boot = boot
	state.Services = services
	state.Needrestart = nrInstalled
	state.Snaps = snaps
	state.Kernel = kernel
	state.Uptime = uptime
	state.UptimeSecs = uptimeSecs
	state.DiskFreeBytes = diskBytes
	state.DiskFree = diskFree
	state.RebootRequired = rebootReq
	state.RebootSince = rebootSince
	state.RebootPkgs = rebootPkgs
	state.HostAuto = auto
	state.Held = heldList
	mu.Unlock()
	notifySystemState()
}

// Every command on the host has a time limit. One that never ends would keep
// aptMu, and with it checks, updates and clean-ups, blocked until a restart.
const (
	factTimeout    = time.Minute     // reading one fact (df, uname, dpkg-query)
	commandTimeout = 2 * time.Minute // small changes (apt-mark, reboot)
	sideTimeout    = time.Hour       // snap, systemctl, journal and file clean-up
	// jobTimeout covers dpkg and snapshots. Stopping dpkg half-way needs a
	// repair (the next update does it), so this is far beyond a slow machine.
	jobTimeout = 4 * time.Hour
)

const maxLine = 8 << 10 // longest output line kept, in bytes

// lineWriter hands complete lines to take. It ends a line at "\n" and at "\r":
// apt redraws some messages (the "Waiting for cache lock" countdown) with "\r"
// only. The rest of an overlong line is dropped; bufio.Scanner stopped reading
// there, and the command then blocked on a full pipe for good.
type lineWriter struct {
	take    func(string)
	line    []byte
	cut, cr bool
}

func (l *lineWriter) Write(p []byte) (int, error) {
	for _, b := range p {
		if b == '\n' && l.cr {
			l.cr = false // "\r\n" is one line end
			continue
		}
		l.cr = b == '\r'
		switch {
		case b == '\n' || b == '\r':
			l.emit()
		case len(l.line) < maxLine:
			l.line = append(l.line, b)
		default:
			l.cut = true
		}
	}
	return len(p), nil
}

func (l *lineWriter) emit() {
	s := string(l.line)
	if l.cut {
		s = strings.ToValidUTF8(s, "") + "…"
	}
	l.line, l.cut = l.line[:0], false
	l.take(s)
}

// flush hands over a last line without a line end.
func (l *lineWriter) flush() {
	if len(l.line) > 0 {
		l.emit()
	}
}

func runCmd(cmd []string) int { return runCmdFor(commandTimeout, cmd) }

func runCmdFor(d time.Duration, cmd []string) int { return runCmdLogged(d, cmd, nil) }

// runCmdLogged is runCmdFor. filter rewrites each output line before it is
// logged (nil keeps the line). Used to drop Livepatch secrets.
func runCmdLogged(d time.Duration, cmd []string, filter func(string) string) int {
	addLog("$ " + strings.Join(cmd, " "))
	return runLines(d, cmd, func(line string) {
		if filter != nil {
			line = filter(line)
		}
		addLog(line)
	})
}

// runLines runs cmd on the host, hands its output to take line by line and
// returns the exit code (see timedOut for one that was stopped). A process left
// behind that keeps the output open (a restarted service) does not hold it up.
func runLines(d time.Duration, cmd []string, take func(string)) int {
	full := hostCmd(withTimeout(d, cmd))
	ctx, cancel := backstop(d)
	defer cancel()
	c := exec.CommandContext(ctx, full[0], full[1:]...)
	c.WaitDelay = 5 * time.Second
	w := &lineWriter{take: take}
	c.Stdout, c.Stderr = w, w
	err := c.Run()
	w.flush()
	var ee *exec.ExitError
	switch {
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		return 0
	case ctx.Err() != nil:
		return 137
	case errors.As(err, &ee):
		return ee.ExitCode()
	}
	addLog("Error: " + err.Error())
	return 1
}

// outputFor runs cmd on the host with the same time limit as runCmdFor and
// returns its standard output.
func outputFor(d time.Duration, cmd []string) ([]byte, error) {
	return runFor(d, cmd, false)
}

// combinedFor is outputFor with standard error included (shown to the user).
func combinedFor(d time.Duration, cmd []string) ([]byte, error) {
	return runFor(d, cmd, true)
}

func runFor(d time.Duration, cmd []string, withStderr bool) (out []byte, err error) {
	full := hostCmd(withTimeout(d, cmd))
	ctx, cancel := backstop(d)
	defer cancel()
	c := exec.CommandContext(ctx, full[0], full[1:]...)
	c.WaitDelay = 5 * time.Second
	if withStderr {
		out, err = c.CombinedOutput()
	} else {
		out, err = c.Output()
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // the command itself ended well
	}
	return out, err
}

// runOutput returns the trimmed output of a quick command, "" when it failed.
func runOutput(cmd []string) string { return runOutputFor(factTimeout, cmd) }

func runOutputFor(d time.Duration, cmd []string) string {
	out, err := outputFor(d, cmd)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// withTimeout prefixes cmd with timeout(1) when d > 0. It runs on the host:
// killing nsenter here would leave the command itself running there.
func withTimeout(d time.Duration, cmd []string) []string {
	if d <= 0 {
		return cmd
	}
	return append([]string{"timeout", "-k", "30", strconv.Itoa(int(d / time.Second))}, cmd...)
}

// backstop is the app-side limit: timeout(1) on the host should stop the
// command first; this only fires when that did not happen.
func backstop(d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), d+90*time.Second)
}

// timedOut: exit code of a command stopped by timeout(1) (TERM / KILL).
func timedOut(rc int) bool { return rc == 124 || rc == 137 }

// livepatchState: "" (not installed) | on | off. Ubuntu Pro ("pro status")
// knows whether the livepatch service is enabled; canonical-livepatch is a
// snap in /snap/bin, which is not in PATH of a plain `sh -c` — use its full path.
func livepatchState() string {
	return parseLivepatch(proStatusRaw(), livepatchRaw())
}

func parseLivepatch(proJSON, lpStatus string) string {
	var pro struct {
		Services []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"services"`
	}
	st := ""
	if json.Unmarshal([]byte(proJSON), &pro) == nil {
		for _, s := range pro.Services {
			if s.Name == "livepatch" {
				switch s.Status {
				case "enabled", "warning":
					return "on"
				case "disabled":
					st = "off"
				}
			}
		}
	}
	if lpStatus != "" {
		low := strings.ToLower(lpStatus)
		if strings.Contains(low, "running: true") || strings.Contains(low, "livepatch: enabled") || strings.Contains(low, "state: applied") ||
			strings.Contains(low, "patchstate: applied") || strings.Contains(low, "patch state: applied") || strings.Contains(low, "running: yes") {
			return "on"
		}
		if !strings.Contains(low, "not found") {
			st = "off"
		}
	}
	return st
}
