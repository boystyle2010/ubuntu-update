package main

import (
	"fmt"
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
// by unattended-upgrades / apt-daily instead of failing at once.
var aptUpdateCmd = []string{"env", "LC_ALL=C", "apt-get", "-qq",
	"-o", "Acquire::http::Timeout=30", "-o", "Acquire::https::Timeout=30", "-o", "Acquire::Retries=2",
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

var upgradableRe = regexp.MustCompile(`^([a-z0-9][a-z0-9.+\-]*)/(\S+)\s+(\S+)\s+\S+\s+\[upgradable from:\s*(\S+)\]`)

func parseUpgradable(output string) []Package {
	var pkgs []Package
	for _, line := range strings.Split(output, "\n") {
		m := upgradableRe.FindStringSubmatch(strings.TrimSpace(line))
		if m != nil {
			pkgs = append(pkgs, Package{
				Name:     m[1],
				Origin:   m[2],
				New:      m[3],
				Current:  m[4],
				Security: strings.Contains(m[2], "security"),
			})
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
		if e == name {
			return true
		}
	}
	return false
}

func doCheck() {
	mu.Lock()
	if state.Checking || state.Updating {
		// An update runs (or a detached apt job was resumed): it checks again
		// when it ends.
		mu.Unlock()
		return
	}
	state.Checking = true
	setMessage("checking_host", 0, 0)
	mu.Unlock()

	aptMu.Lock()
	addLog("Starting update check on HOST...")
	rc := runCmdFor(checkTimeout, aptUpdateCmd)
	if timedOut(rc) {
		addLog(fmt.Sprintf("apt-get update did not finish within %d minutes and was stopped (mirror or network not answering?).", int(checkTimeout.Minutes())))
	}
	out, _ := outputFor(queryTimeout, []string{"env", "LC_ALL=C", "apt", "list", "--upgradable"})
	sim, _ := outputFor(queryTimeout, []string{"env", "LC_ALL=C", "apt-get", "-s", "-o", "Debug::NoLocking=1",
		"-o", "APT::Get::Show-Versions=0", "-o", "APT::Color=0", "upgrade"})
	aptMu.Unlock()

	phased := parsePhased(string(sim))
	all := parseUpgradable(string(out))
	for i := range all {
		all[i].Phased = phased[all[i].Name]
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
	if rc != 0 {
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
		go func() {
			rel := checkReleaseUpgrade()
			mu.Lock()
			state.ReleaseUpgrade = rel
			mu.Unlock()
		}()
	}

	if rc == 0 {
		notifyAfterCheck(pkgs)
	}
	if autoSec && sec > 0 && sinceFail > 12*time.Hour && !usingDefaultPassword() {
		names := upgradeNames("security", "")
		if len(names) > 0 && startUpgrade("security", "", len(names)) {
			addLog(fmt.Sprintf("Auto-installing %d security patches...", len(names)))
			if left := dockerLeftOut("security"); len(left) > 0 {
				addLog("Left for a manual update, because it restarts Docker and this app drops off: " + strings.Join(left, ", "))
			}
			go runUpgrade("security", "", names)
		}
	}
}

func autoChecker() {
	for range time.Tick(1 * time.Hour) {
		mu.Lock()
		interval := state.Settings.CheckIntervalHours
		last := lastCheckAt
		mu.Unlock()
		if interval <= 0 {
			continue
		}
		if last.IsZero() || time.Since(last) >= time.Duration(interval)*time.Hour {
			doCheck()
		}
	}
}
