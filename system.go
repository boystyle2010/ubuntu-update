package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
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
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	full := hostCmd([]string{"sh", "-c", "command -v do-release-upgrade >/dev/null 2>&1 && LC_ALL=C do-release-upgrade -c 2>&1 || true"})
	out, _ := exec.CommandContext(ctx, full[0], full[1:]...).Output()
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

func getSystemInfo() {
	kernel := runOutput([]string{"uname", "-r"})
	uptime := runOutputEnv([]string{"uptime", "-p"}, []string{"LC_ALL=C"})
	uptimeSecs := readUptimeSecs()

	var diskBytes int64
	diskFree := ""
	df := runOutput([]string{"df", "--output=avail", "-B1", "/"})
	lines := strings.Split(df, "\n")
	if len(lines) >= 2 {
		fmt.Sscanf(strings.TrimSpace(lines[1]), "%d", &diskBytes)
		diskFree = fmt.Sprintf("%.1f GB", float64(diskBytes)/1e9)
	}

	rebootReq := false
	full := hostCmd([]string{"sh", "-c", "test -f /var/run/reboot-required && echo yes || echo no"})
	if out, err := exec.Command(full[0], full[1:]...).Output(); err == nil {
		rebootReq = strings.TrimSpace(string(out)) == "yes"
	}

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

func runCmd(cmd []string) int { return runCmdFor(0, cmd) }

func runCmdFor(d time.Duration, cmd []string) int { return runCmdLogged(d, cmd, nil) }

// runCmdLogged is runCmdFor. filter rewrites each output line before it is
// logged (nil keeps the line). Used to drop Livepatch secrets.
func runCmdLogged(d time.Duration, cmd []string, filter func(string) string) int {
	addLog("$ " + strings.Join(cmd, " "))
	full := hostCmd(withTimeout(d, cmd))
	ctx, cancel := backstop(d)
	defer cancel()
	c := exec.CommandContext(ctx, full[0], full[1:]...)
	c.WaitDelay = 5 * time.Second
	stdout, err := c.StdoutPipe()
	if err != nil {
		addLog("Error: " + err.Error())
		return 1
	}
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		addLog("Error: " + err.Error())
		return 1
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1024*64), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if filter != nil {
			line = filter(line)
		}
		addLog(line)
	}
	if err := c.Wait(); err != nil {
		if ctx.Err() != nil {
			return 137
		}
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 1
	}
	return 0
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

func runFor(d time.Duration, cmd []string, withStderr bool) ([]byte, error) {
	full := hostCmd(withTimeout(d, cmd))
	ctx, cancel := backstop(d)
	defer cancel()
	c := exec.CommandContext(ctx, full[0], full[1:]...)
	c.WaitDelay = 5 * time.Second
	if withStderr {
		return c.CombinedOutput()
	}
	return c.Output()
}

// withTimeout prefixes cmd with timeout(1) when d > 0.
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
