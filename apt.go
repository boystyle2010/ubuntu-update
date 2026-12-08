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
	if state.Checking {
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

	mu.Lock()
	state.Packages = pkgs
	state.ExcludedCount = excluded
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
	saveState()

	if autoSec && sec > 0 {
		addLog(fmt.Sprintf("Auto-installing %d security patches...", sec))
		go doUpgradeSecurity()
	}
}

func doUpgradeSecurity() {
	mu.Lock()
	if state.Updating {
		mu.Unlock()
		return
	}
	var names []string
	for _, p := range state.Packages {
		if p.Security {
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 {
		mu.Unlock()
		return
	}
	state.Updating = true
	state.UpdatingPkg = "security"
	mu.Unlock()

	aptMu.Lock()
	args := append([]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y", "--only-upgrade", "--"}, names...)
	rc := runCmd(args)
	aptMu.Unlock()

	mu.Lock()
	state.Updating = false
	state.UpdatingPkg = ""
	mu.Unlock()

	if rc == 0 {
		addHistory("auto_security", "", "ok", names)
	} else {
		addHistory("auto_security", "", "failed", names)
	}
	saveState()
	go doCheck()
}

func doUpgrade(pkg string) {
	mu.Lock()
	if state.Updating {
		mu.Unlock()
		return
	}
	state.Updating = true
	if pkg == "" {
		state.UpdatingPkg = "all"
	} else {
		state.UpdatingPkg = pkg
	}
	mu.Unlock()

	aptMu.Lock()
	var rc int
	var names []string
	if pkg != "" {
		addLog("Updating package on HOST: " + pkg)
		rc = runCmd([]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y", "--only-upgrade", "--", pkg})
		names = []string{pkg}
	} else {
		mu.Lock()
		toUpgrade := make([]string, 0, len(state.Packages))
		for _, p := range state.Packages {
			toUpgrade = append(toUpgrade, p.Name)
		}
		mu.Unlock()
		if len(toUpgrade) == 0 {
			rc = 0
		} else {
			addLog(fmt.Sprintf("Updating %d packages on HOST...", len(toUpgrade)))
			args := append([]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y", "--only-upgrade", "--"}, toUpgrade...)
			rc = runCmd(args)
		}
		names = toUpgrade
	}
	aptMu.Unlock()

	mu.Lock()
	if rc == 0 {
		setMessage("upgrade_done", 0, 0)
	} else {
		setMessage("upgrade_failed", 0, 0)
	}
	state.Updating = false
	state.UpdatingPkg = ""
	msg := state.Message
	mu.Unlock()

	addLog(msg)
	resCode := "ok"
	if rc != 0 {
		resCode = "failed"
	}
	if pkg != "" {
		addHistory("upgrade_one", pkg, resCode, names)
	} else {
		addHistory("upgrade_all", "", resCode, names)
	}
	saveState()
	go doCheck()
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
