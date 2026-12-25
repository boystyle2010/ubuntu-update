package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParsePhased(t *testing.T) {
	out := `Reading package lists...
Building dependency tree...
Calculating upgrade...
The following upgrades have been deferred due to phasing:
  gnome-shell libmutter-14-0
  ubuntu-drivers-common:amd64
The following packages will be upgraded:
  curl libcurl4t64
2 upgraded, 0 newly installed, 0 to remove and 3 not upgraded.
`
	got := parsePhased(out)
	want := map[string]bool{"gnome-shell": true, "libmutter-14-0": true, "ubuntu-drivers-common": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if len(parsePhased("0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n")) != 0 {
		t.Fatal("no phasing section")
	}
}

func TestUpgradeNamesSkipsPhased(t *testing.T) {
	mu.Lock()
	saved := state
	state.Packages = []Package{
		{Name: "curl", Security: true},
		{Name: "gnome-shell", Phased: true},
		{Name: "vim"},
		{Name: "held-pkg"},
	}
	state.Held = []string{"held-pkg"}
	state.Settings.IncludePhased = false
	state.Settings.Schedule.SecurityOnly = false
	mu.Unlock()
	defer func() { mu.Lock(); state = saved; mu.Unlock() }()

	if got := upgradeNames("all", ""); !reflect.DeepEqual(got, []string{"curl", "vim"}) {
		t.Fatalf("all: %v", got)
	}
	if got := upgradeNames("auto", ""); !reflect.DeepEqual(got, []string{"curl", "vim"}) {
		t.Fatalf("auto: %v", got)
	}
	// Asking for one package by name installs it, phased or not.
	if got := upgradeNames("one", "gnome-shell"); !reflect.DeepEqual(got, []string{"gnome-shell"}) {
		t.Fatalf("one: %v", got)
	}
	mu.Lock()
	state.Settings.IncludePhased = true
	mu.Unlock()
	if got := upgradeNames("all", ""); !reflect.DeepEqual(got, []string{"curl", "gnome-shell", "vim"}) {
		t.Fatalf("include phased: %v", got)
	}
}

func TestUpgradeNamesLeavesDockerForManual(t *testing.T) {
	mu.Lock()
	saved := state
	state.Packages = []Package{{Name: "curl", Security: true}, {Name: "docker-ce"}, {Name: "vim"}}
	state.Held = nil
	state.Settings.IncludePhased = false
	state.Settings.Schedule.SecurityOnly = false
	mu.Unlock()
	defer func() { mu.Lock(); state = saved; mu.Unlock() }()

	if got := upgradeNames("all", ""); !reflect.DeepEqual(got, []string{"curl", "docker-ce", "vim"}) {
		t.Fatalf("manual still installs docker: %v", got)
	}
	if got := upgradeNames("one", "docker-ce"); !reflect.DeepEqual(got, []string{"docker-ce"}) {
		t.Fatalf("one: %v", got)
	}
	if got := upgradeNames("auto", ""); !reflect.DeepEqual(got, []string{"curl", "vim"}) {
		t.Fatalf("auto skips docker: %v", got)
	}
	if got := upgradeNames("security", ""); !reflect.DeepEqual(got, []string{"curl"}) {
		t.Fatalf("security skips docker: %v", got)
	}
	if got := dockerLeftOut("auto"); !reflect.DeepEqual(got, []string{"docker-ce"}) {
		t.Fatalf("left out: %v", got)
	}
}

func TestTrackerLockWait(t *testing.T) {
	p := &Progress{Stage: "prepare"}
	tr := newTracker(p)
	l1 := "Waiting for cache lock: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 1234 (unattended-upgr)... 3s"
	l2 := "Waiting for cache lock: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 1234 (unattended-upgr)... 4s"
	if !tr.feed(l1) || p.Waiting != "unattended-upgr" {
		t.Fatalf("first wait line: waiting=%q", p.Waiting)
	}
	if tr.feed(l2) {
		t.Fatal("the redrawn wait line must be logged once")
	}
	if tr.res.ErrorCode != "" {
		t.Fatalf("waiting is not an error: %q", tr.res.ErrorCode)
	}
	tr.feed("dlstatus:1:10:Retrieving file 1 of 3")
	if p.Waiting != "" || p.Stage != "download" {
		t.Fatalf("lock taken: waiting=%q stage=%q", p.Waiting, p.Stage)
	}
	// Giving up after DPkg::Lock::Timeout is still reported as a lock error.
	tr.feed("E: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 1234 (unattended-upgr)")
	if tr.res.ErrorCode != "dpkg_locked" {
		t.Fatalf("error code %q", tr.res.ErrorCode)
	}
}

func TestScanLinesCR(t *testing.T) {
	var got []string
	w := &lineWriter{take: func(s string) { got = append(got, s) }}
	for _, b := range []byte("a\r\nwait 1s\rwait 2s\rdone\nlast") {
		_, _ = w.Write([]byte{b}) // also split across reads
	}
	w.flush()
	want := []string{"a", "wait 1s", "wait 2s", "done", "last"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestAptCommandsWaitForLock(t *testing.T) {
	joined := strings.Join(aptCmd([]string{"install"}), " ")
	if !strings.Contains(joined, "DPkg::Lock::Timeout="+aptLockWait) {
		t.Fatalf("aptCmd: %s", joined)
	}
	if !strings.Contains(repairCmd[2], "DPkg::Lock::Timeout="+aptLockWait) {
		t.Fatalf("repairCmd: %s", repairCmd[2])
	}
	if !strings.Contains(strings.Join(aptUpdateCmd, " "), "Acquire::http::Timeout=30") {
		t.Fatal("apt-get update has no network timeout")
	}
}

func TestWithTimeout(t *testing.T) {
	if got := withTimeout(0, []string{"true"}); !reflect.DeepEqual(got, []string{"true"}) {
		t.Fatalf("no limit: %v", got)
	}
	got := withTimeout(10*time.Minute, []string{"apt-get", "update"})
	if !reflect.DeepEqual(got, []string{"timeout", "-k", "30", "600", "apt-get", "update"}) {
		t.Fatalf("got %v", got)
	}
	if !timedOut(124) || !timedOut(137) || timedOut(0) || timedOut(100) {
		t.Fatal("timedOut")
	}
}

// A command that outlives its limit is stopped and reported as timed out
// (runs locally: HOST_MODE is off in tests).
func TestRunCmdForStops(t *testing.T) {
	if hostMode {
		t.Skip("host mode")
	}
	start := time.Now()
	rc := runCmdFor(time.Second, []string{"sleep", "30"})
	if !timedOut(rc) {
		t.Fatalf("rc %d", rc)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("not stopped in time")
	}
}

func TestParsePhasedOutputVersion30(t *testing.T) {
	out := "Not upgrading yet due to phasing:\n  gnome-shell  mutter-common\n\nUpgrading:\n  curl\n"
	got := parsePhased(out)
	if !got["gnome-shell"] || !got["mutter-common"] || got["curl"] || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}
