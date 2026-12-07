package main

import (
	"bufio"
	"fmt"
	"os/exec"
	"strings"
)

// ---------- Types ----------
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
	mu.Lock()
	defer mu.Unlock()
	state.Kernel = runOutput([]string{"uname", "-r"})
	state.Uptime = runOutput([]string{"uptime", "-p"})
	// df: avail in bytes
	df := runOutput([]string{"df", "--output=avail", "-B1", "/"})
	lines := strings.Split(df, "\n")
	if len(lines) >= 2 {
		var b int64
		fmt.Sscanf(strings.TrimSpace(lines[1]), "%d", &b)
		state.DiskFreeBytes = b
		state.DiskFree = fmt.Sprintf("%.1f GB trống", float64(b)/1e9)
	}
	// reboot-required?
	if out := runOutput([]string{"test", "-f", "/var/run/reboot-required"}); true {
		_ = out
	}
	// Use sh -c to test the file, because test prints nothing
	full := hostCmd([]string{"sh", "-c", "test -f /var/run/reboot-required && echo yes || echo no"})
	if out, err := exec.Command(full[0], full[1:]...).Output(); err == nil {
		state.RebootRequired = strings.TrimSpace(string(out)) == "yes"
	}
	if state.RebootRequired {
		pkgs := runOutput([]string{"cat", "/var/run/reboot-required.pkgs"})
		if pkgs != "" {
			state.RebootPkgs = strings.Split(pkgs, "\n")
		}
	} else {
		state.RebootPkgs = []string{}
	}
	// Held packages
	held := runOutput([]string{"apt-mark", "showhold"})
	if held != "" {
		state.Held = strings.Split(held, "\n")
	} else {
		state.Held = []string{}
	}
	// Security count via apt-check (Ubuntu): "12;5" = total;security
	if chk := runOutput([]string{"sh", "-c", "/usr/lib/update-notifier/apt-check 2>&1 || true"}); chk != "" {
		parts := strings.Split(chk, ";")
		if len(parts) == 2 {
			var n int
			fmt.Sscanf(strings.TrimSpace(parts[1]), "%d", &n)
			state.SecurityCount = n
		}
	}
}

func runCmd(cmd []string) int {
	full := hostCmd(cmd)
	addLog(strings.Join(full, " "))
	c := exec.Command(full[0], full[1:]...)
	stdout, err := c.StdoutPipe()
	if err != nil {
		addLog("Lỗi: " + err.Error())
		return 1
	}
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		addLog("Lỗi: " + err.Error())
		return 1
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1024*64), 1024*1024)
	for sc.Scan() {
		addLog(sc.Text())
	}
	if err := c.Wait(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 1
	}
	return 0
}

// name/origin new arch [upgradable from: current]
