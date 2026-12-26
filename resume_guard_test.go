package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// restartDuring records a side job the way runDetachedSide does, then "restarts"
// the app: only the file is left.
func restartDuring(t *testing.T, rc string) {
	t.Helper()
	j := aptJob{Unit: "ubuntu-update-side-cccccccccccc", Log: hostJobDir + "/cccccccccccc.log", RC: hostJobDir + "/cccccccccccc.rc",
		Kind: "side", Started: time.Now().Unix() - 19}
	describeSide(&j)
	resumeAfter(t, j, rc)
}

func resumeAfter(t *testing.T, j aptJob, rc string) {
	t.Helper()
	_ = os.WriteFile(j.Log, nil, 0600)
	_ = os.WriteFile(j.RC, []byte(rc+"\n"), 0600)
	if err := saveJSON(sideJobPath(), j); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	state.Updating, state.UpdatingPkg, state.Progress, state.History = false, "", nil, nil
	mu.Unlock()
	jobMu.Lock()
	job = cleanerJob{}
	jobMu.Unlock()
	clearLog()
	resumeJobs()
	waitFor(t, "the job recorded", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(state.History) > 0 && !state.Updating && !state.Checking
	})
}

func resumeSetup(t *testing.T) {
	t.Helper()
	useJobDir(t, true)
	useHostMode(t)
	useReboot(t, "true")
	fakeTools(t, map[string]string{"nsenter": `while [ "$1" != -- ]; do shift; done; shift; exec "$@"`, "systemctl": "echo active"})
	mu.Lock()
	oldP, oldH := state.Progress, state.History
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		state.Progress, state.History, state.Updating, state.UpdatingPkg = oldP, oldH, false, ""
		mu.Unlock()
		jobMu.Lock()
		job = cleanerJob{}
		jobMu.Unlock()
	})
}

// Restarting services restarts Docker, and with it this app.
func TestResumedSideJobHasAResult(t *testing.T) {
	resumeSetup(t)
	units := []string{"docker.service", "ssh.service"}
	for _, c := range []struct {
		kind, target, rc string
		action, histTo   string
	}{
		{"services", "services", "0", "restart_services", "2"},
		{"services", "services", "1", "restart_services", "2"},
		{"snaps", "all snaps", "0", "snap_refresh", "all snaps"},
		{"livepatch", "enable", "0", "livepatch_enable", "enable"},
	} {
		if !startUpgrade(c.kind, c.target, 1) {
			t.Fatal("busy")
		}
		if c.kind == "services" {
			markServiceRestart(units)
		}
		restartDuring(t, c.rc)
		ok := c.rc == "0"
		mu.Lock()
		p, h := *state.Progress, state.History[0]
		mu.Unlock()
		if p.Active || p.Kind != c.kind || p.Target != c.target || p.Result == nil || p.Result.OK != ok || (p.Stage == "done") != ok {
			t.Errorf("%s rc=%s: progress %+v result %+v", c.kind, c.rc, p, p.Result)
		}
		if c.kind == "services" && strings.Join(p.Units, " ") != strings.Join(units, " ") {
			t.Errorf("services lost: %v", p.Units)
		}
		if h.ActionCode != c.action || h.Target != c.histTo || (h.ResultCode == "ok") != ok {
			t.Errorf("%s rc=%s: history %+v", c.kind, c.rc, h)
		}
	}
}

// A job file written by 0.8.25 or the first edge build names no action.
func TestResumedOldSideJobHasAResult(t *testing.T) {
	resumeSetup(t)
	resumeAfter(t, aptJob{Unit: "ubuntu-update-side-dddddddddddd", Log: hostJobDir + "/dddddddddddd.log", RC: hostJobDir + "/dddddddddddd.rc",
		Kind: "side", Started: time.Now().Unix()}, "0")
	mu.Lock()
	defer mu.Unlock()
	if p := state.Progress; p.Kind != "services" || p.Result == nil || !p.Result.OK {
		t.Errorf("progress %+v", p)
	}
}

func TestResumedCleaningIsNotAServiceRestart(t *testing.T) {
	resumeSetup(t)
	jobMu.Lock()
	job = cleanerJob{Running: true, Step: "journal"}
	jobMu.Unlock()
	restartDuring(t, "0")
	mu.Lock()
	p, h := state.Progress, state.History[0]
	mu.Unlock()
	if p != nil || h.ActionCode != "cleanup" || h.ResultCode != "ok" {
		t.Errorf("progress %+v history %+v", p, h)
	}
	jobMu.Lock()
	defer jobMu.Unlock()
	if job.Running || len(job.Done) != 1 || job.Done[0] != "journal" {
		t.Errorf("clean-up %+v", job)
	}
}

// The snapshot went on, but nobody was left to start the update after it.
func TestResumedSnapshotSaysTheUpdateDidNotStart(t *testing.T) {
	resumeSetup(t)
	if !startUpgrade("security", "", 1) {
		t.Fatal("busy")
	}
	restartDuring(t, "0")
	mu.Lock()
	defer mu.Unlock()
	if p, h := state.Progress, state.History[0]; p.Kind != "security" || p.Stage != "failed" || p.Result == nil || p.Result.ErrorCode != "interrupted" ||
		h.ActionCode != "auto_security" || h.ResultCode != "failed" {
		t.Errorf("progress %+v result %+v history %+v", p, p.Result, h)
	}
}

// The job file must say what the job is before the job can restart this app.
func TestSideJobFileNamesTheJob(t *testing.T) {
	resumeSetup(t)
	seen := t.TempDir() + "/seen.json"
	fakeTools(t, map[string]string{
		"nsenter": `while [ "$1" != -- ]; do shift; done; shift; exec "$@"`, "systemctl": "echo active",
		"systemd-run": "cp " + sideJobPath() + " " + seen + `; while [ "$1" != sh ]; do shift; done; exec "$@"`,
	})
	if !startUpgrade("services", "services", 1) {
		t.Fatal("busy")
	}
	markServiceRestart([]string{"docker.service"})
	finishSideJob("restart_services", "1", []string{"true"})
	b, err := os.ReadFile(seen)
	if err != nil || !strings.Contains(string(b), `"services"`) || !strings.Contains(string(b), "docker.service") {
		t.Errorf("job file: %s %v", b, err)
	}
}
