package main

import (
	"bufio"
	"fmt"
	"os/exec"
	"strings"
)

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
	uptime := runOutput([]string{"uptime", "-p"})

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

	var heldList []string
	if held := runOutput([]string{"apt-mark", "showhold"}); held != "" {
		heldList = strings.Split(held, "\n")
	}
	if heldList == nil {
		heldList = []string{}
	}

	mu.Lock()
	state.Kernel = kernel
	state.Uptime = uptime
	state.DiskFreeBytes = diskBytes
	state.DiskFree = diskFree
	state.RebootRequired = rebootReq
	state.RebootPkgs = rebootPkgs
	state.Held = heldList
	mu.Unlock()
}

func runCmd(cmd []string) int {
	full := hostCmd(cmd)
	addLog("$ " + strings.Join(cmd, " "))
	c := exec.Command(full[0], full[1:]...)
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
