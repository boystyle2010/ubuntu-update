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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var hostJobDir = "/run/ubuntu-update" // tmpfs on the host: cleared at reboot

type aptJob struct {
	Unit    string   `json:"unit"`
	Log     string   `json:"log"`
	RC      string   `json:"rc"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	Names   []string `json:"names"`
	Started int64    `json:"started"`
	Count   int      `json:"count"`
	Limit   int64    `json:"limit,omitempty"`  // seconds until timeout(1) stops it
	Action  string   `json:"action,omitempty"` // side job: what it belongs to, see describeSide
	Label   string   `json:"label,omitempty"`  // side job: snap, Livepatch action or clean-up item
	Units   []string `json:"units,omitempty"`  // side job: services being restarted
	Redact  bool     `json:"redact,omitempty"` // drop secret-looking lines (Livepatch)
}

func aptJobFile() string { return filepath.Join("data", "apt-job.json") }

func saveAptJob(j *aptJob) {
	_ = saveJSON(aptJobFile(), j)
}

func clearAptJob() { _ = os.Remove(aptJobFile()) }

func loadAptJob() *aptJob { return loadJob(aptJobFile(), "apt") }

var jobUnitRe = regexp.MustCompile(`^ubuntu-update-(apt|side)-([0-9a-z]{6,20})$`)

// loadJob reads a job file. Its paths are read and then deleted on the host as
// root, so everything must be exactly what runDetached writes: a file from a
// damaged or foreign backup could name /etc/shadow ("/run/ubuntu-update/../..").
func loadJob(path, class string) *aptJob {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var j aptJob
	if json.Unmarshal(b, &j) != nil || !j.valid(class) {
		addLog("Ignored " + path + ": it does not describe a job of this app.")
		_ = os.Remove(path)
		return nil
	}
	return &j
}

var (
	// "" = started by an older version; "update" = the snapshot before an update.
	sideActions = []string{"", "services", "snaps", "livepatch", "cleanup", "update"}
	sideLabelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9 _-]{0,60}$`)
)

func (j *aptJob) valid(class string) bool {
	m := jobUnitRe.FindStringSubmatch(j.Unit)
	if m == nil || m[1] != class || j.Log != hostJobDir+"/"+m[2]+".log" || j.RC != hostJobDir+"/"+m[2]+".rc" {
		return false
	}
	switch j.Kind {
	case "all", "one", "security", "auto", "repair":
		if class != "apt" {
			return false
		}
	case "side":
		if class != "side" || !slices.Contains(sideActions, j.Action) || (j.Label != "" && !sideLabelRe.MatchString(j.Label)) {
			return false
		}
		if j.Action == "update" && upgradeActions[j.Label] == "" {
			return false
		}
		for _, u := range j.Units {
			if !unitRe.MatchString(u) {
				return false
			}
		}
	default:
		return false
	}
	for _, n := range j.Names {
		if !pkgRe.MatchString(n) {
			return false
		}
	}
	return j.Target == "" || pkgRe.MatchString(j.Target)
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
	return runLines(jobTimeout, cmd, t.take)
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
	j.Limit = int64(jobTimeout / time.Second)
	if out, err := runHost([]string{"mkdir", "-p", "-m", "0700", hostJobDir}); err != nil {
		addLog("Error: " + strings.TrimSpace(out))
		return 0, false
	}
	// sh -c '…' sh <cmd…>: the command arrives as "$@", never re-parsed.
	script := `"$@" >` + j.Log + ` 2>&1; echo $? >` + j.RC + `.tmp; mv ` + j.RC + `.tmp ` + j.RC
	start := append([]string{"systemd-run", "--unit=" + j.Unit, "--collect", "--quiet",
		"--description=Ubuntu Update: apt job", "--property=KillMode=process",
		"--", "sh", "-c", script, "sh"}, withTimeout(jobTimeout, cmd)...)
	// Store the job first: if we are killed right after the start, we resume.
	saveAptJob(&j)
	if out, err := runHost(start); err != nil && !unitStarted(&j) {
		clearAptJob()
		addLog("Error: " + strings.TrimSpace(out))
		return 0, false
	}
	rc := followJob(&j, t.take)
	return rc, true
}

func runHost(cmd []string) (string, error) {
	out, err := combinedFor(factTimeout, cmd)
	return string(out), err
}

// unitStarted: systemd-run did not answer in time, yet its unit is there.
// Running the command again beside it would start dpkg twice.
func unitStarted(j *aptJob) bool {
	st := runOutput([]string{"systemctl", "is-active", j.Unit + ".service"})
	return st == "active" || st == "activating" || runOutput([]string{"cat", j.RC}) != ""
}

// parseRC reads the exit code of a finished job. Anything that is not one
// counts as a failure: Atoi's 0 used to turn a damaged file into a success.
func parseRC(s string) int {
	rc, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || rc < 0 || rc > 255 {
		addLog(fmt.Sprintf("The job left an unreadable exit code (%.40q); it is treated as failed.", s))
		return 1
	}
	return rc
}

// jobPatience is how long to wait for a job: its own limit counted from its
// start, plus time for timeout(1) to stop it.
func jobPatience(j *aptJob, now time.Time) time.Duration {
	limit := time.Duration(j.Limit) * time.Second
	if limit <= 0 || limit > jobTimeout {
		limit = jobTimeout // started by an older version
	}
	left := time.Unix(j.Started, 0).Add(limit).Sub(now)
	return min(max(left, 0), limit) + 5*time.Minute
}

var (
	logPiece = 4 << 20         // read at once
	logKeep  = int64(16 << 20) // read before its memory is given back
)

// followJob tails the job's log until its rc file exists, then removes the
// files. take receives each line (nil discards them).
func followJob(j *aptJob, take func(string)) int {
	var off int64
	w := &lineWriter{take: func(line string) {
		if take != nil {
			take(line)
		}
	}}
	freed := off
	// read takes what the job wrote, at most n pieces. The log is on a tmpfs:
	// the part already read is given back now and then, or a noisy job would
	// fill the host's memory. A hole keeps all positions, and lines written
	// meanwhile are not lost.
	read := func(n int) {
		for ; n > 0; n-- {
			out, err := outputFor(factTimeout, []string{"sh", "-c", `tail -c "+$1" -- "$2" | head -c "$3"`, "sh",
				strconv.FormatInt(off+1, 10), j.Log, strconv.Itoa(logPiece)})
			if err != nil {
				return
			}
			off += int64(len(out))
			_, _ = w.Write(out)
			if len(out) < logPiece {
				break
			}
		}
		if off-freed >= logKeep {
			_, _ = runHost([]string{"fallocate", "--punch-hole", "--offset", "0", "--length", strconv.FormatInt(off, 10), j.Log})
			freed = off
		}
	}
	giveUp := time.Now().Add(jobPatience(j, time.Now()))
	rc := -1
	gone := 0
	for {
		read(4)
		if s := runOutput([]string{"cat", j.RC}); s != "" {
			rc = parseRC(s)
			read(1000)
			break
		}
		if time.Now().After(giveUp) {
			addLog("The job is still running long after its time limit and could not be stopped. It is no longer followed.")
			rc = 124
			break
		}
		// The unit vanished without writing an rc (killed, or the host rebooted).
		// No answer from a busy systemd says nothing about the unit.
		st, err := outputFor(factTimeout, []string{"systemctl", "is-active", j.Unit + ".service"})
		var ee *exec.ExitError
		if errors.As(err, &ee) && timedOut(ee.ExitCode()) {
			continue
		}
		if strings.TrimSpace(string(st)) != "active" {
			gone++
			if gone >= 5 {
				addLog("The apt job stopped without an exit code.")
				rc = 1
				read(1000)
				break
			}
		} else {
			gone = 0
		}
		time.Sleep(400 * time.Millisecond)
	}
	w.flush()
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
	background(func() {
		finishUpgrade(j.Kind, j.Target, j.Names, func(tr *aptTracker) int { return followJob(j, tr.take) })
	})
}

// resumeJobs is called at start-up. Both files can exist when the app was
// killed twice; the side job then waits until the apt job has been recorded.
// Without an apt job it is picked up before the first check starts.
func resumeJobs() {
	resumeAptJob()
	if resumeSideJob() {
		return
	}
	background(func() {
		for !resumeSideJob() {
			time.Sleep(time.Second)
		}
	})
}

func sideJobPath() string { return filepath.Join("data", "side-job.json") }

func saveSideJob(j *aptJob) {
	_ = saveJSON(sideJobPath(), j)
}

func clearSideJob() { _ = os.Remove(sideJobPath()) }

func loadSideJob() *aptJob { return loadJob(sideJobPath(), "side") }

// runHostSurviving runs cmd on the host. On systemd it is a transient unit, so
// a Docker restart does not kill dpkg or snap halfway. The apt job file is
// left alone.
func runHostSurviving(limit time.Duration, cmd []string, label string) int {
	addLog("$ " + label)
	redact := cmdNeedsRedact(cmd)
	if canDetach() {
		if rc, ok := runDetachedSide(limit, cmd, redact); ok {
			return rc
		}
		addLog("systemd-run failed — running the command directly")
	}
	if redact {
		return runCmdLogged(limit, cmd, redactSecrets)
	}
	return runCmdFor(limit, cmd)
}

func runDetachedSide(limit time.Duration, cmd []string, redact bool) (int, bool) {
	id := strconv.FormatInt(time.Now().UnixNano(), 36)
	j := aptJob{
		Unit:    "ubuntu-update-side-" + id,
		Log:     hostJobDir + "/" + id + ".log",
		RC:      hostJobDir + "/" + id + ".rc",
		Kind:    "side",
		Started: time.Now().Unix(),
		Limit:   int64(limit / time.Second),
		Redact:  redact,
	}
	describeSide(&j)
	if out, err := runHost([]string{"mkdir", "-p", "-m", "0700", hostJobDir}); err != nil {
		addLog("Error: " + strings.TrimSpace(out))
		return 0, false
	}
	script := `"$@" >` + j.Log + ` 2>&1; echo $? >` + j.RC + `.tmp; mv ` + j.RC + `.tmp ` + j.RC
	start := append([]string{"systemd-run", "--unit=" + j.Unit, "--collect", "--quiet",
		"--description=Ubuntu Update: host job", "--property=KillMode=process",
		"--", "sh", "-c", script, "sh"}, withTimeout(limit, cmd)...)
	saveSideJob(&j)
	if out, err := runHost(start); err != nil && !unitStarted(&j) {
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

// describeSide notes what a side job belongs to, so that after a restart it is
// shown and recorded as that.
func describeSide(j *aptJob) {
	jobMu.Lock()
	cleaning, step := job.Running, job.Step
	jobMu.Unlock()
	if cleaning && step != "scan" && step != "rescan" { // else it waits for aptMu
		j.Action, j.Label = "cleanup", step
		return
	}
	mu.Lock()
	defer mu.Unlock()
	p := state.Progress
	if p == nil || !p.Active {
		return
	}
	switch p.Kind {
	case "services", "snaps", "livepatch":
		j.Action, j.Label, j.Units, j.Count = p.Kind, p.Target, p.Units, p.Count
	default:
		j.Action, j.Label = "update", p.Kind
	}
}

// resumeSideJob reattaches a cleanup / snap / service job that outlived a
// container restart. It does not re-run the command. false: an update runs, ask
// again later.
func resumeSideJob() bool {
	j := loadSideJob()
	if j == nil {
		return true
	}
	if !hostMode {
		clearSideJob()
		return true
	}
	if j.Action == "" {
		j.Action = "services"
		if j.Redact {
			j.Action, j.Label = "livepatch", "refresh"
		}
	}
	mu.Lock()
	if state.Updating || rebooting {
		mu.Unlock()
		return false
	}
	if j.Action != "cleanup" {
		p := &Progress{Active: true, Kind: j.Action, Target: j.Label, Stage: "install", Percent: 40, Units: j.Units, Count: j.Count, StartedAt: j.Started}
		switch j.Action {
		case "services":
			p.Stage = "restart"
		case "update":
			p.Kind, p.Target, p.Stage = j.Label, "", "prepare"
		}
		state.Updating, state.UpdatingPkg, state.Progress = true, p.Kind, p
	}
	mu.Unlock()
	if j.Action == "cleanup" {
		jobMu.Lock()
		job = cleanerJob{Running: true, Step: j.Label, StepIndex: 1, StepTotal: 1, Done: []string{}, Failed: []string{}, StartedAt: time.Unix(j.Started, 0).Format("15:04:05")}
		jobMu.Unlock()
	}
	addLog("Reattached to a host job started before the restart (" + j.Unit + ").")
	aptMu.Lock() // it may be "apt-get autoremove"; a new side job would also take its file
	background(func() {
		rc := followJob(j, func(line string) {
			if j.Redact {
				line = redactSecrets(line)
			}
			if strings.TrimSpace(line) != "" {
				addLog(line)
			}
		})
		aptMu.Unlock()
		switch j.Action {
		case "cleanup":
			recordCleaning(j.Label, rc)
			return // the check at start-up runs by itself
		case "services":
			recordSideJob("restart_services", fmt.Sprint(j.Count), rc)
		case "snaps":
			recordSideJob("snap_refresh", j.Label, rc)
		case "livepatch":
			recordSideJob("livepatch_"+j.Label, j.Label, rc)
		case "update":
			recordInterrupted(j.Label)
		}
		background(func() { doCheck() }) // the one at start-up was refused
	})
	return true
}

// recordInterrupted: the app stopped while the snapshot before an update was
// made. The snapshot ended, but the update itself never started.
func recordInterrupted(kind string) {
	addLog("The update did not start: Ubuntu Update was restarted while the snapshot was being made.")
	mu.Lock()
	if p := state.Progress; p != nil {
		p.Active, p.FinishedAt = false, time.Now().Unix()
		p.FailedAt, p.Stage = p.Stage, "failed"
		p.Result = &UpgradeResult{ErrorCode: "interrupted", Failed: []string{}}
	}
	state.Updating, state.UpdatingPkg = false, ""
	mu.Unlock()
	addHistory(upgradeActions[kind], "", "failed", nil)
	saveState()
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
