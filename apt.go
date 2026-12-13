package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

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
	rc := runCmd([]string{"apt-get", "update", "-qq"})
	full := hostCmd([]string{"apt", "list", "--upgradable"})
	out, _ := exec.Command(full[0], full[1:]...).Output()
	aptMu.Unlock()

	all := parseUpgradable(string(out))
	pkgs := make([]Package, 0, len(all))
	excluded := 0
	for _, p := range all {
		if isExcluded(p.Name) {
			excluded++
			continue
		}
		pkgs = append(pkgs, p)
	}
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
	state.LastCheck = time.Now().Format("02/01/2006 15:04:05")
	lastCheckAt = time.Now()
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
	if autoSec && sec > 0 && time.Since(lastAutoFail) > 12*time.Hour {
		names := upgradeNames("security", "")
		if len(names) > 0 && startUpgrade("security", "", len(names)) {
			addLog(fmt.Sprintf("Auto-installing %d security patches...", len(names)))
			go runUpgrade("security", "", names)
		}
	}
}

func autoChecker() {
	for range time.Tick(1 * time.Hour) {
		mu.Lock()
		interval := state.Settings.CheckIntervalHours
		mu.Unlock()
		if interval <= 0 {
			continue
		}
		if lastCheckAt.IsZero() || time.Since(lastCheckAt) >= time.Duration(interval)*time.Hour {
			doCheck()
		}
	}
}
