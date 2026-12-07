package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// ---------- Types ----------
var upgradableRe = regexp.MustCompile(`^([a-z0-9.+\-]+)/(\S+)\s+(\S+)\s+\S+\s+\[upgradable from:\s*(\S+)\]`)

func parseUpgradable(output string) []Package {
	var pkgs []Package
	for _, line := range strings.Split(output, "\n") {
		m := upgradableRe.FindStringSubmatch(strings.TrimSpace(line))
		if m != nil {
			pkgs = append(pkgs, Package{Name: m[1], Origin: m[2], New: m[3], Current: m[4], Security: strings.Contains(m[2], "security")})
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
	state.Message = "Đang kiểm tra cập nhật trên HOST..."
	mu.Unlock()

	addLog("Bắt đầu kiểm tra cập nhật trên HOST...")
	rc := runCmd([]string{"apt-get", "update", "-qq"})
	full := hostCmd([]string{"apt", "list", "--upgradable"})
	out, _ := exec.Command(full[0], full[1:]...).Output()
	all := parseUpgradable(string(out))
	// Filter out packages excluded in Settings
	var pkgs []Package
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

	mu.Lock()
	state.Packages = pkgs
	state.ExcludedCount = excluded
	if sec > 0 {
		state.SecurityCount = sec
	}
	state.Host = getHostInfo()
	state.LastCheck = time.Now().Format("02/01/2006 15:04:05")
	lastCheckAt = time.Now()
	state.LastCheckOK = rc == 0
	if rc != 0 {
		state.Message = "apt-get update trên host bị lỗi — xem log. Kiểm tra container có privileged + pid: host chưa."
	} else if len(pkgs) > 0 {
		state.Message = fmt.Sprintf("Tìm thấy %d gói có bản mới trên HOST (%d bảo mật).", len(pkgs), sec)
	} else {
		state.Message = "HOST đã cập nhật mới nhất. Không có gói nào cần cập nhật."
	}
	state.Checking = false
	autoSec := state.Settings.AutoSecurity
	mu.Unlock()
	addLog(state.Message)
	getSystemInfo()
	saveState()

	// Auto-install security patches if enabled in Settings
	if autoSec && sec > 0 {
		addLog(fmt.Sprintf("Tự động cài %d bản vá bảo mật (đã bật trong Cài đặt)…", sec))
		go doUpgradeSecurity()
	}
}

func doUpgradeSecurity() {
	mu.Lock()
	var names []string
	for _, p := range state.Packages {
		if p.Security {
			names = append(names, p.Name)
		}
	}
	mu.Unlock()
	if len(names) == 0 {
		return
	}
	for _, n := range names {
		_ = runCmd([]string{"apt-get", "install", "-y", n})
	}
	addHistory("Tự cài bảo mật", "Xong", names)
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
		state.UpdatingPkg = "tất cả"
	} else {
		state.UpdatingPkg = pkg
	}
	mu.Unlock()

	target := "tất cả các gói"
	if pkg != "" {
		target = pkg
	}
	addLog("Bắt đầu cập nhật trên HOST: " + target)
	var rc int
	var names []string
	if pkg != "" {
		rc = runCmd([]string{"apt-get", "install", "-y", pkg})
		names = []string{pkg}
	} else {
		// Respect the exclusion list: install each package instead of upgrade -y
		mu.Lock()
		var toUpgrade []string
		for _, p := range state.Packages {
			toUpgrade = append(toUpgrade, p.Name)
		}
		mu.Unlock()
		if len(toUpgrade) == 0 {
			rc = 0
		} else if len(toUpgrade) == 1 {
			rc = runCmd([]string{"apt-get", "install", "-y", toUpgrade[0]})
		} else {
			// Install in bulk in 1 command for speed, still respecting exclude because the list is already filtered
			args := append([]string{"apt-get", "install", "-y"}, toUpgrade...)
			rc = runCmd(args)
		}
		names = toUpgrade
	}

	mu.Lock()
	if rc == 0 {
		state.Message = "Cập nhật HOST xong."
	} else {
		state.Message = "Cập nhật HOST có lỗi, xem log bên dưới."
	}
	state.Updating = false
	state.UpdatingPkg = ""
	mu.Unlock()
	addLog(state.Message)
	if rc == 0 {
		action := "Cập nhật tất cả"
		if pkg != "" {
			action = "Cập nhật " + pkg
		}
		addHistory(action, "Xong", names)
	} else {
		addHistory("Cập nhật", "Lỗi", names)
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

