package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	// checkTimeout: longest an "apt-get update" may take before it is stopped.
	checkTimeout = 10 * time.Minute
	// queryTimeout: longest a read-only apt query (list, simulate) may take.
	queryTimeout = 3 * time.Minute
)

// aptUpdateCmd refreshes the package lists. A mirror that stops answering
// fails after 30 s per request instead of hanging; apt waits for a lock held
// by unattended-upgrades / apt-daily instead of failing at once. Without
// Error-Mode=any it returns 0 when a repository could not be loaded, and an
// unreachable mirror looked like "up to date". The other lists still load.
var aptUpdateCmd = []string{"env", "LC_ALL=C", "apt-get", "-qq",
	"-o", "APT::Update::Error-Mode=any", "-o", "Acquire::http::Timeout=30", "-o", "Acquire::https::Timeout=30", "-o", "Acquire::Retries=2",
	"-o", "DPkg::Lock::Timeout=" + aptLockWait, "update"}

// parsePhased returns the packages "apt-get -s upgrade" lists under "The
// following upgrades have been deferred due to phasing:" ("Not upgrading yet
// due to phasing:" with APT::Output-Version 30). Ubuntu phased updates reach a
// share of machines at a time; "apt-get upgrade" keeps them back, while
// "apt-get install <pkg>" (what Ubuntu Update runs) would install them.
func parsePhased(output string) map[string]bool {
	out := map[string]bool{}
	in := false
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "The following upgrades have been deferred due to phasing") ||
			strings.HasPrefix(line, "Not upgrading yet due to phasing") {
			in = true
			continue
		}
		if !in {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			break
		}
		for _, f := range strings.Fields(line) {
			if i := strings.IndexByte(f, ':'); i > 0 {
				f = f[:i] // name:arch
			}
			if pkgRe.MatchString(f) {
				out[f] = true
			}
		}
	}
	return out
}

var upgradableRe = regexp.MustCompile(`^([a-z0-9][a-z0-9.+\-]*)/(\S+)\s+(\S+)\s+(\S+)\s+\[upgradable from:\s*(\S+)\]`)

// hostArch is the architecture of the host's own packages ("amd64").
func hostArch() string { return runOutput([]string{"dpkg", "--print-architecture"}) }

// bareName is a package name without ":arch".
func bareName(name string) string {
	name, _, _ = strings.Cut(name, ":")
	return name
}

// parseUpgradable reads "apt list --upgradable". That prints libc6 once per
// installed architecture, always without ":i386". Both update together, so
// they are one entry here. A package installed only for another architecture
// (wine32:i386) gets its full name: apt skips the bare one as "not installed".
func parseUpgradable(output, native string) []Package {
	var pkgs []Package
	at := map[string]int{} // bare name -> index in pkgs
	foreign := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		m := upgradableRe.FindStringSubmatch(strings.TrimSpace(line))
		if m != nil {
			p := Package{
				Name:     m[1],
				Origin:   m[2],
				New:      m[3],
				Current:  m[5],
				Security: strings.Contains(m[2], "security"),
			}
			other := native != "" && m[4] != native && m[4] != "all"
			if other {
				p.Name += ":" + m[4]
			}
			i, seen := at[m[1]]
			if !seen {
				at[m[1]] = len(pkgs)
				foreign[m[1]] = other
				pkgs = append(pkgs, p)
				continue
			}
			p.Security = p.Security || pkgs[i].Security
			if foreign[m[1]] && !other {
				pkgs[i], foreign[m[1]] = p, false
			}
			pkgs[i].Security = p.Security
		}
	}
	if pkgs == nil {
		pkgs = []Package{}
	}
	return pkgs
}

func isExcluded(name string) bool {
	mu.Lock()
	defer mu.Unlock()
	for _, e := range state.Settings.Exclude {
		if e == name || e == bareName(name) {
			return true
		}
	}
	return false
}

// updateLists runs apt-get update. reposFailed: some repository could not be
// loaded. apt before 2.1 (Ubuntu 20.04) does not know Error-Mode and still
// returns 0 then, so its message counts too.
func updateLists() (rc int, reposFailed bool) {
	addLog("$ " + strings.Join(aptUpdateCmd, " "))
	rc = runLines(checkTimeout, aptUpdateCmd, func(line string) {
		if strings.Contains(line, "Some index files failed to download") {
			reposFailed = true
		}
		addLog(line)
	})
	if reposFailed && rc == 0 {
		rc = 100
	}
	return rc, reposFailed
}

// lockApt takes aptMu for a request. Checks, updates and clean-ups hold it for
// minutes, longer than a request may last: then it answers "apt_busy".
func lockApt(w http.ResponseWriter) bool {
	for end := time.Now().Add(aptPatience); !aptMu.TryLock(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]any{"ok": false, "error": "apt_busy"})
			return false
		}
	}
	return true
}

var aptPatience = 10 * time.Second

// doCheck reports whether the lists are good enough to install from: false when
// "apt-get update" failed, or when another check or update was running.
func doCheck() bool {
	mu.Lock()
	if state.Checking || state.Updating {
		// An update runs (or a detached apt job was resumed): it checks again
		// when it ends.
		mu.Unlock()
		return false
	}
	state.Checking = true
	setMessage("checking_host", 0, 0)
	mu.Unlock()

	aptMu.Lock()
	addLog("Starting update check on HOST...")
	rc, reposFailed := updateLists()
	if timedOut(rc) {
		addLog(fmt.Sprintf("apt-get update did not finish within %d minutes and was stopped (mirror or network not answering?).", int(checkTimeout.Minutes())))
	}
	out, _ := outputFor(queryTimeout, []string{"env", "LC_ALL=C", "apt", "list", "--upgradable"})
	sim, _ := outputFor(queryTimeout, []string{"env", "LC_ALL=C", "apt-get", "-s", "-o", "Debug::NoLocking=1",
		"-o", "APT::Get::Show-Versions=0", "-o", "APT::Color=0", "upgrade"})
	aptMu.Unlock()

	phased := parsePhased(string(sim))
	all := parseUpgradable(string(out), hostArch())
	for i := range all {
		all[i].Phased = phased[bareName(all[i].Name)]
	}
	pkgs := make([]Package, 0, len(all))
	excluded := 0
	for _, p := range all {
		if isExcluded(p.Name) {
			excluded++
			continue
		}
		pkgs = append(pkgs, p)
	}
	markHostSkip(pkgs, string(sim), collectHostAuto())
	sec := 0
	for _, p := range pkgs {
		if p.Security {
			sec++
		}
	}

	hostStr := getHostInfo()
	broken := hostMode && dpkgInterrupted()

	mu.Lock()
	state.Packages = pkgs
	state.ExcludedCount = excluded
	state.DpkgBroken = broken
	state.SecurityCount = sec
	state.Host = hostStr
	now := time.Now()
	state.LastCheck = now.Format("01/02/2006 3:04 PM")
	state.LastCheckUnix = now.Unix()
	lastCheckAt = now
	state.LastCheckOK = rc == 0
	partial := reposFailed && len(pkgs) > 0
	usable := rc == 0 || partial
	lastCheckUsable = usable
	if partial {
		// What the other repositories (or older lists) offer is real: show it.
		setMessage("check_partial", len(pkgs), sec)
	} else if rc != 0 {
		setMessage("check_failed", 0, 0)
	} else if len(pkgs) > 0 {
		setMessage("found_n", len(pkgs), sec)
	} else {
		setMessage("uptodate", 0, 0)
	}
	state.Checking = false
	autoSec := state.Settings.AutoSecurity
	sinceFail := time.Since(lastAutoFail)
	msg := state.Message
	mu.Unlock()

	addLog(msg)
	getSystemInfo()
	dropInstalledCache()
	saveState()
	if rc == 0 {
		background(func() {
			rel := checkReleaseUpgrade()
			mu.Lock()
			state.ReleaseUpgrade = rel
			mu.Unlock()
		})
	}

	if usable {
		// One dead third-party repository must not silence security news.
		notifyAfterCheck(pkgs)
	}
	if usable && autoSec && sec > 0 && sinceFail > 12*time.Hour && !usingDefaultPassword() {
		names := upgradeNames("security", "")
		if len(names) > 0 && startUpgrade("security", "", len(names)) {
			addLog(fmt.Sprintf("Auto-installing %d security patches...", len(names)))
			if left := dockerLeftOut("security"); len(left) > 0 {
				addLog("Left for a manual update, because it restarts Docker and this app drops off: " + strings.Join(left, ", "))
			}
			background(func() { runUpgrade("security", "", names) })
		}
	}
	return usable
}

var lastCheckUsable = true // guarded by mu

// checkDue: the interval has passed. A failed check is tried again after an
// hour instead of a whole interval later.
func checkDue(hours int, last time.Time, usable bool, now time.Time) bool {
	if hours <= 0 {
		return false
	}
	wait := time.Duration(hours) * time.Hour
	if !usable {
		wait = 50 * time.Minute // the loop ticks once an hour
	}
	return last.IsZero() || now.Sub(last) >= wait
}

func autoChecker() {
	for range time.Tick(1 * time.Hour) {
		mu.Lock()
		interval := state.Settings.CheckIntervalHours
		last, usable := lastCheckAt, lastCheckUsable
		mu.Unlock()
		if checkDue(interval, last, usable, time.Now()) {
			doCheck()
		}
	}
}
