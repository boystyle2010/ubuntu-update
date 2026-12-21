package main

// Host apt/dpkg jobs that survive a restart of this container.
//
// Upgrading docker-ce (or containerd) restarts the Docker daemon, which kills
// every container — this one too — and, when apt runs as our child process,
// apt/dpkg die in the middle of "Setting up …". dpkg is then left
// "interrupted" and every later apt command says
// "dpkg was interrupted, you must manually run 'sudo dpkg --configure -a'".
//
// On a systemd host the command therefore runs in its own transient unit
// (systemd-run): it keeps going when the container stops. Its output goes to a
// log file on the host, its exit code to an rc file. We tail the log, and the
// job is written to data/apt-job.json so that after a restart the app attaches
// to the same job again and records the result.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const hostJobDir = "/run/ubuntu-update" // tmpfs on the host: cleared at reboot

type aptJob struct {
	Unit    string   `json:"unit"`
	Log     string   `json:"log"`
	RC      string   `json:"rc"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	Names   []string `json:"names"`
	Started int64    `json:"started"`
	Count   int      `json:"count"`
	Redact  bool     `json:"redact,omitempty"` // drop secret-looking lines (Livepatch)
}

func aptJobFile() string { return filepath.Join("data", "apt-job.json") }

func saveAptJob(j *aptJob) {
	_ = os.MkdirAll("data", 0700)
	if b, err := json.Marshal(j); err == nil {
		_ = os.WriteFile(aptJobFile(), b, 0600)
	}
}

func clearAptJob() { _ = os.Remove(aptJobFile()) }

func loadAptJob() *aptJob {
	b, err := os.ReadFile(aptJobFile())
	if err != nil {
		return nil
	}
	var j aptJob
	if json.Unmarshal(b, &j) != nil || j.Unit == "" || !strings.HasPrefix(j.Log, hostJobDir+"/") || !strings.HasPrefix(j.RC, hostJobDir+"/") {
		clearAptJob()
		return nil
	}
	return &j
}

// canDetach: host mode on a systemd host with systemd-run.
var canDetach = func() bool {
	if !hostMode {
		return false
	}
	return runOutput([]string{"sh", "-c", "test -d /run/systemd/system && command -v systemd-run >/dev/null && echo yes"}) == "yes"
}

// runHostTracked runs cmd on the host and feeds its output to the tracker.
// meta (kind/target/names) is stored with a detached job for resuming.
func runHostTracked(cmd []string, label string, t *aptTracker, meta *aptJob) int {
	addLog("$ " + label)
	if meta != nil && canDetach() {
		if rc, ok := runDetached(cmd, t, meta); ok {
			return rc
		}
		addLog("systemd-run failed — running the command directly")
	}
	return runDirect(hostCmd(cmd), t)
}

func runDirect(full []string, t *aptTracker) int {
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
	feedLines(bufio.NewScanner(stdout), t)
	if err := c.Wait(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 1
	}
	return 0
}

func feedLines(sc *bufio.Scanner, t *aptTracker) {
	sc.Buffer(make([]byte, 1024*64), 1024*1024)
	sc.Split(scanLinesCR)
	for sc.Scan() {
		t.take(sc.Text())
	}
}

// scanLinesCR splits on "\n" and on "\r": apt redraws some messages (the
// "Waiting for cache lock" countdown) with "\r" only, so a plain line scanner
// would see nothing until the wait ends.
func scanLinesCR(data []byte, atEOF bool) (int, []byte, error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// runDetached starts cmd in a transient systemd unit and follows it. ok=false
// when the unit could not be started (then nothing ran).
func runDetached(cmd []string, t *aptTracker, meta *aptJob) (int, bool) {
	id := strconv.FormatInt(time.Now().UnixNano(), 36)
	j := *meta
	j.Unit = "ubuntu-update-apt-" + id
	j.Log = hostJobDir + "/" + id + ".log"
	j.RC = hostJobDir + "/" + id + ".rc"
	j.Started = time.Now().Unix()
	if out, err := runHost([]string{"mkdir", "-p", "-m", "0700", hostJobDir}); err != nil {
		addLog("Error: " + strings.TrimSpace(out))
		return 0, false
	}
	// sh -c '…' sh <cmd…>: the command arrives as "$@", never re-parsed.
	script := `"$@" >` + j.Log + ` 2>&1; echo $? >` + j.RC + `.tmp; mv ` + j.RC + `.tmp ` + j.RC
	start := append([]string{"systemd-run", "--unit=" + j.Unit, "--collect", "--quiet",
		"--description=Ubuntu Update: apt job", "--property=KillMode=process",
		"--", "sh", "-c", script, "sh"}, cmd...)
	// Store the job first: if we are killed right after the start, we resume.
	saveAptJob(&j)
	if out, err := runHost(start); err != nil {
		clearAptJob()
		addLog("Error: " + strings.TrimSpace(out))
		return 0, false
	}
	rc := followJob(&j, t.take)
	return rc, true
}

func runHost(cmd []string) (string, error) {
	full := hostCmd(cmd)
	out, err := exec.Command(full[0], full[1:]...).CombinedOutput()
	return string(out), err
}

// followJob tails the job's log until its rc file exists, then removes the
// files. take receives each line (nil discards them).
func followJob(j *aptJob, take func(string)) int {
	var off int64
	var partial string
	read := func() {
		full := hostCmd([]string{"tail", "-c", "+" + strconv.FormatInt(off+1, 10), j.Log})
		out, err := exec.Command(full[0], full[1:]...).Output()
		if err != nil || len(out) == 0 {
			return
		}
		off += int64(len(out))
		data := partial + strings.ReplaceAll(string(out), "\r", "\n")
		lines := strings.Split(data, "\n")
		partial = lines[len(lines)-1]
		for _, line := range lines[:len(lines)-1] {
			if take != nil {
				take(line)
			}
		}
	}
	rc := -1
	gone := 0
	for {
		read()
		if s := runOutput([]string{"cat", j.RC}); s != "" {
			rc, _ = strconv.Atoi(strings.TrimSpace(s))
			read()
			break
		}
		// The unit vanished without writing an rc (killed, or the host rebooted).
		if runOutput([]string{"systemctl", "is-active", j.Unit + ".service"}) != "active" {
			gone++
			if gone >= 5 {
				addLog("The apt job stopped without an exit code.")
				rc = 1
				read()
				break
			}
		} else {
			gone = 0
		}
		time.Sleep(400 * time.Millisecond)
	}
	if partial != "" && take != nil {
		take(partial)
	}
	_, _ = runHost([]string{"rm", "-f", j.Log, j.RC})
	if strings.Contains(j.Unit, "-apt-") {
		clearAptJob()
	} else {
		clearSideJob()
	}
	return rc
}

// resumeAptJob is called at start-up: a job that was running when the app
// stopped is followed to its end and recorded like any upgrade.
func resumeAptJob() {
	j := loadAptJob()
	if j == nil {
		return
	}
	if !hostMode {
		clearAptJob()
		return
	}
	mu.Lock()
	if state.Updating {
		mu.Unlock()
		return
	}
	state.Updating = true
	state.UpdatingPkg = map[string]string{"one": j.Target, "repair": "repair"}[j.Kind]
	if state.UpdatingPkg == "" {
		state.UpdatingPkg = "all"
	}
	p := &Progress{Active: true, Kind: j.Kind, Target: j.Target, Stage: "install", Percent: 40, Count: j.Count, StartedAt: j.Started}
	state.Progress = p
	mu.Unlock()
	addLog(fmt.Sprintf("Reattached to the apt job started before the restart (%s).", j.Unit))
	go finishUpgrade(j.Kind, j.Target, j.Names, func(tr *aptTracker) int { return followJob(j, tr.take) })
}

func sideJobPath() string { return filepath.Join("data", "side-job.json") }

func saveSideJob(j *aptJob) {
	_ = os.MkdirAll("data", 0700)
	if b, err := json.Marshal(j); err == nil {
		_ = os.WriteFile(sideJobPath(), b, 0600)
	}
}

func clearSideJob() { _ = os.Remove(sideJobPath()) }

func loadSideJob() *aptJob {
	b, err := os.ReadFile(sideJobPath())
	if err != nil {
		return nil
	}
	var j aptJob
	if json.Unmarshal(b, &j) != nil || j.Unit == "" || !strings.HasPrefix(j.Log, hostJobDir+"/") || !strings.HasPrefix(j.RC, hostJobDir+"/") {
		clearSideJob()
		return nil
	}
	return &j
}

// runHostSurviving runs cmd on the host. On systemd it is a transient unit, so
// a Docker restart does not kill dpkg or snap halfway. The apt job file is
// left alone.
func runHostSurviving(cmd []string, label string) int {
	addLog("$ " + label)
	redact := cmdNeedsRedact(cmd)
	if canDetach() {
		if rc, ok := runDetachedSide(cmd, redact); ok {
			return rc
		}
		addLog("systemd-run failed — running the command directly")
	}
	if redact {
		return runCmdLogged(0, cmd, redactSecrets)
	}
	return runCmd(cmd)
}

func runDetachedSide(cmd []string, redact bool) (int, bool) {
	id := strconv.FormatInt(time.Now().UnixNano(), 36)
	j := aptJob{
		Unit:    "ubuntu-update-side-" + id,
		Log:     hostJobDir + "/" + id + ".log",
		RC:      hostJobDir + "/" + id + ".rc",
		Kind:    "side",
		Started: time.Now().Unix(),
		Redact:  redact,
	}
	if out, err := runHost([]string{"mkdir", "-p", "-m", "0700", hostJobDir}); err != nil {
		addLog("Error: " + strings.TrimSpace(out))
		return 0, false
	}
	script := `"$@" >` + j.Log + ` 2>&1; echo $? >` + j.RC + `.tmp; mv ` + j.RC + `.tmp ` + j.RC
	start := append([]string{"systemd-run", "--unit=" + j.Unit, "--collect", "--quiet",
		"--description=Ubuntu Update: host job", "--property=KillMode=process",
		"--", "sh", "-c", script, "sh"}, cmd...)
	saveSideJob(&j)
	if out, err := runHost(start); err != nil {
		clearSideJob()
		msg := strings.TrimSpace(out)
		if redact {
			msg = redactSecrets(msg)
		}
		addLog("Error: " + msg)
		return 0, false
	}
	rc := followJob(&j, func(line string) {
		if redact {
			line = redactSecrets(line)
		}
		if strings.TrimSpace(line) != "" {
			addLog(line)
		}
	})
	return rc, true
}

// resumeSideJob reattaches a cleanup / snap / service job that outlived a
// container restart. It does not re-run the command.
func resumeSideJob() {
	j := loadSideJob()
	if j == nil {
		return
	}
	if !hostMode {
		clearSideJob()
		return
	}
	mu.Lock()
	if state.Updating {
		mu.Unlock()
		return
	}
	kind := "services"
	if j.Redact {
		kind = "livepatch"
	}
	state.Updating = true
	state.UpdatingPkg = kind
	state.Progress = &Progress{Active: true, Kind: kind, Stage: "install", Percent: 40, StartedAt: j.Started}
	if kind == "services" {
		state.Progress.Stage = "restart"
	}
	mu.Unlock()
	addLog("Reattached to a host job started before the restart (" + j.Unit + ").")
	go func() {
		rc := followJob(j, func(line string) {
			if j.Redact {
				line = redactSecrets(line)
			}
			if strings.TrimSpace(line) != "" {
				addLog(line)
			}
		})
		mu.Lock()
		if p := state.Progress; p != nil {
			p.Active = false
			p.FinishedAt = time.Now().Unix()
			if rc == 0 {
				p.Stage, p.Percent = "done", 100
			} else {
				p.Stage = "failed"
			}
		}
		state.Updating = false
		state.UpdatingPkg = ""
		mu.Unlock()
		saveState()
		go getSystemInfo()
	}()
}

// dpkgInterrupted: dpkg stopped half-way (pending files in /var/lib/dpkg/updates,
// or packages left unpacked / half-configured).
func dpkgInterrupted() bool {
	out := runOutput([]string{"sh", "-c", "ls -A /var/lib/dpkg/updates 2>/dev/null | head -1; dpkg --audit 2>/dev/null | head -3"})
	return strings.TrimSpace(out) != ""
}

// repairCmd finishes what an interrupted dpkg left, then lets apt fix the rest.
// dpkg itself cannot wait for its lock: "apt-get check" waits first (it takes
// the same lock), so a running unattended-upgrades does not fail the repair.
var repairCmd = []string{"sh", "-c", "env LC_ALL=C apt-get -qq -o DPkg::Lock::Timeout=" + aptLockWait + " check >/dev/null 2>&1; " +
	"env LC_ALL=C DEBIAN_FRONTEND=noninteractive dpkg --force-confdef --force-confold --configure -a && " +
	"env LC_ALL=C DEBIAN_FRONTEND=noninteractive apt-get -o APT::Status-Fd=1 -o Dpkg::Use-Pty=0 -o DPkg::Lock::Timeout=" + aptLockWait + " " +
	"-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold -f install -y"}
