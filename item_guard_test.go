package main

// Regression tests for the last batch of the audit: job files, packages of a
// second architecture, clean-ups, snapshots, checks and notifications.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Paths from the job file are read and then deleted on the host as root.
func TestJobFileMustBeOurs(t *testing.T) {
	useJobDir(t, false)
	const id = "dnu6onpqjw2b"
	good := func(class, kind string) aptJob {
		return aptJob{Unit: "ubuntu-update-" + class + "-" + id, Log: hostJobDir + "/" + id + ".log", RC: hostJobDir + "/" + id + ".rc", Kind: kind, Names: []string{"curl", "wine32:i386"}}
	}
	for class, path := range map[string]string{"apt": aptJobFile(), "side": sideJobPath()} {
		kind := map[string]string{"apt": "all", "side": "side"}[class]
		for name, change := range map[string]func(j *aptJob){
			"log leaves the folder": func(j *aptJob) { j.Log = hostJobDir + "/../../etc/passwd" },
			"rc leaves the folder":  func(j *aptJob) { j.RC = hostJobDir + "/../../etc/shadow" },
			"other file inside":     func(j *aptJob) { j.Log = hostJobDir + "/other.log" },
			"option as unit":        func(j *aptJob) { j.Unit = "--root=/x" },
			"other unit":            func(j *aptJob) { j.Unit = "ssh" },
			"wrong class": func(j *aptJob) {
				j.Unit = "ubuntu-update-" + map[string]string{"apt": "side", "side": "apt"}[class] + "-" + id
			},
			"unknown kind":      func(j *aptJob) { j.Kind = "x" },
			"option as package": func(j *aptJob) { j.Names = []string{"-o"} },
			"odd target":        func(j *aptJob) { j.Target = "a b" },
		} {
			j := good(class, kind)
			change(&j)
			_ = saveJSON(path, j)
			if loadJob(path, class) != nil {
				t.Errorf("%s, %s: accepted", class, name)
			}
			if _, err := os.Stat(path); err == nil {
				t.Errorf("%s, %s: the file stays", class, name)
			}
		}
		_ = saveJSON(path, good(class, kind))
		if loadJob(path, class) == nil {
			t.Errorf("%s: a good job was refused", class)
		}
		_ = os.Remove(path)
	}
}

func useHostMode(t *testing.T) {
	t.Helper()
	old := hostMode
	hostMode = true
	t.Cleanup(func() { hostMode = old })
	waitForJobs(t)
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(time.Minute); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out: " + what)
		}
	}
}

// With both files the side job was forgotten until the next restart.
func TestBothJobsAreResumed(t *testing.T) {
	useJobDir(t, true)
	useHostMode(t)
	useReboot(t, "true")
	fakeTools(t, map[string]string{"nsenter": `while [ "$1" != -- ]; do shift; done; shift; exec "$@"`, "systemctl": "echo active"})
	for class, id := range map[string]string{"apt": "aaaaaaaaaaaa", "side": "bbbbbbbbbbbb"} {
		j := aptJob{Unit: "ubuntu-update-" + class + "-" + id, Log: hostJobDir + "/" + id + ".log", RC: hostJobDir + "/" + id + ".rc",
			Kind: map[string]string{"apt": "repair", "side": "side"}[class], Started: time.Now().Unix()}
		_ = os.WriteFile(j.Log, []byte("output of "+class+"\n"), 0600)
		_ = os.WriteFile(j.RC, []byte("0\n"), 0600)
		_ = saveJSON(map[string]string{"apt": aptJobFile(), "side": sideJobPath()}[class], j)
	}
	clearLog()
	resumeJobs()
	waitFor(t, "both jobs followed", func() bool {
		s := logText()
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(s, "output of apt") && strings.Contains(s, "output of side") && !state.Updating && !state.Checking
	})
	left, _ := filepath.Glob(hostJobDir + "/*")
	if len(left) > 0 || loadSideJob() != nil || loadAptJob() != nil {
		t.Errorf("left behind: %v", left)
	}
}

// The log of a job lies on a tmpfs, in the host's memory.
func TestJobLogDoesNotFillMemory(t *testing.T) {
	useJobDir(t, true)
	oldPiece, oldKeep := logPiece, logKeep
	logPiece, logKeep = 64<<10, 128<<10
	defer func() { logPiece, logKeep = oldPiece, oldKeep }()
	dir := t.TempDir()
	fakeTools(t, map[string]string{
		"systemctl": "echo active",
		// How much memory the log holds when the job ends.
		"sizeoflog": `du -k ` + hostJobDir + `/*.log | cut -f1 >` + dir + `/size`,
	})
	const lines = 30000
	var got, wrong int
	job := []string{"sh", "-c", fmt.Sprintf(`i=0; while [ $i -lt %d ]; do i=$((i+1)); echo "line $i of a very noisy maintainer script"; [ $((i%%6000)) = 0 ] && sleep 0.5; done; sleep 1; sizeoflog; exit 0`, lines)}
	j := &aptJob{Unit: "none", Log: hostJobDir + "/a.log", RC: hostJobDir + "/a.rc", Started: time.Now().Unix()}
	c := exec.Command("sh", append([]string{"-c", `"$@" >` + j.Log + ` 2>&1; echo $? >` + j.RC, "sh"}, job...)...)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Wait()
	rc := followJob(j, func(l string) {
		got++
		if l != fmt.Sprintf("line %d of a very noisy maintainer script", got) {
			wrong++
		}
	})
	if rc != 0 || got != lines || wrong > 0 {
		t.Errorf("rc %d, %d lines, %d wrong", rc, got, wrong)
	}
	var kb int
	b, _ := os.ReadFile(dir + "/size")
	fmt.Sscan(string(b), &kb)
	if kb == 0 || kb > 700 { // 1.4 MB were written
		t.Errorf("the log still holds %d KB", kb)
	}
}

// tmpfs hands out the same inode after a reboot: the wait seemed to go on, and
// the seven-day warning came right after the reboot.
func TestRebootSinceEndsWithTheReboot(t *testing.T) {
	now := time.Now().Unix()
	fakeTools(t, map[string]string{"stat": fmt.Sprintf("echo %d 7", now)})
	defer clearRebootSince()
	boot := now - readUptimeSecs()
	writeRebootSince(boot-8*86400, 7)
	if got := rebootSinceUnix(); got != now {
		t.Errorf("waiting since %d, want %d", got, now)
	}
	if up := now - boot; up > 5 {
		writeRebootSince(boot+up/2, 7)
		if got := rebootSinceUnix(); got != boot+up/2 {
			t.Errorf("same boot: %d, want %d", got, boot+up/2)
		}
	}
	if _, err := os.Stat("/var/run/reboot-required"); err == nil {
		t.Skip("this machine needs a reboot itself")
	}
	getSystemInfo()
	if _, err := os.Stat("data/reboot-since"); err == nil {
		t.Error("no reboot is needed, but the old time is kept")
	}
}

// Output of apt 2.8.4 with libdemo for both architectures and winedemo for i386 only.
const (
	twoArchList = `Listing...
docdemo/noble-updates 2.0 all [upgradable from: 1.0]
libdemo/noble-security 2.0 i386 [upgradable from: 1.0]
libdemo/noble-security 2.0 amd64 [upgradable from: 1.0]
winedemo/noble-security 2.0 i386 [upgradable from: 1.0]
`
	twoArchSim = `Inst docdemo [1.0] (2.0 Ubuntu:24.04/noble-updates [all])
Inst libdemo [1.0] (2.0 Ubuntu:24.04/noble-security [amd64]) [libdemo:amd64 on libdemo:i386] [libdemo:i386 on libdemo:amd64] [libdemo:i386 ]
Inst libdemo:i386 [1.0] (2.0 Ubuntu:24.04/noble-security [i386])
Inst winedemo:i386 [1.0] (2.0 Ubuntu:24.04/noble-security [i386])
`
)

func TestSecondArchitecture(t *testing.T) {
	names := func(pkgs []Package) (out []string) {
		for _, p := range pkgs {
			out = append(out, p.Name)
		}
		return out
	}
	pkgs := parseUpgradable(twoArchList, "amd64")
	if got := names(pkgs); !slices.Equal(got, []string{"docdemo", "libdemo", "winedemo:i386"}) {
		t.Fatalf("listed: %q", got)
	}
	if got := names(parseUpgradable(twoArchList, "")); !slices.Equal(got, []string{"docdemo", "libdemo", "winedemo"}) {
		t.Errorf("architecture unknown: %q", got)
	}
	if from := parseInstOrigins(twoArchSim); from["libdemo"] != from["libdemo:i386"] || from["libdemo"] == "" {
		t.Errorf("origins: %q", from)
	}
	for _, p := range pkgs {
		if !pkgRe.MatchString(p.Name) {
			t.Errorf("%s cannot be updated or held", p.Name)
		}
	}
	useSettings(t, Settings{Exclude: []string{"winedemo"}})
	if !isExcluded("winedemo:i386") || isExcluded("libdemo") {
		t.Error("exclude")
	}
	mu.Lock()
	oldPkgs, oldHeld := state.Packages, state.Held
	state.Packages, state.Held = pkgs, []string{"libdemo:i386"}
	mu.Unlock()
	defer func() { mu.Lock(); state.Packages, state.Held = oldPkgs, oldHeld; mu.Unlock() }()
	if got := upgradeNames("all", ""); !slices.Equal(got, []string{"docdemo", "winedemo:i386"}) {
		t.Errorf("to install with libdemo:i386 held: %q", got)
	}

	row := func(name, arch string) string { return name + "\t1.0\tii \t10\tlibs\t" + arch + "\tx\n" }
	var inst []string
	for _, p := range parseDpkgQuery(row("libdemo", "i386")+row("libdemo", "amd64")+row("winedemo", "i386")+row("docdemo", "all"), "amd64") {
		inst = append(inst, p.Name+"/"+p.Arch)
	}
	if !slices.Equal(inst, []string{"docdemo/all", "libdemo/amd64", "winedemo:i386/i386"}) {
		t.Errorf("installed: %q", inst)
	}
}

// Patches were installed from old lists right after "apt-get update" failed.
func TestNoAutoInstallAfterAFailedCheck(t *testing.T) {
	useAccount(t, authConfig{Username: "admin"})
	useReboot(t, "true")
	resetNotify(t)
	dir := fakeTools(t, map[string]string{
		"apt-get": `case "$*" in *" update") exit 100;; *" -s "*) ;; *install*) touch "$(dirname "$0")/installed";; esac`,
		"apt":     `echo 'openssl/noble-security 3.0.2 amd64 [upgradable from: 3.0.1]'`,
	})
	useSettings(t, Settings{AutoSecurity: true})
	mu.Lock()
	lastAutoFail = time.Time{}
	mu.Unlock()
	if doCheck() {
		t.Error("a failed check counts as good")
	}
	mu.Lock()
	busy, usable := state.Updating, lastCheckUsable
	mu.Unlock()
	if _, err := os.Stat(dir + "/installed"); err == nil || busy || usable {
		t.Errorf("installed %v, updating %v, usable %v", err == nil, busy, usable)
	}
	now := time.Now()
	for _, c := range []struct {
		hours  int
		ago    time.Duration
		usable bool
		want   bool
	}{{0, 99 * time.Hour, false, false}, {24, time.Hour, false, true}, {24, 10 * time.Minute, false, false}, {24, time.Hour, true, false}, {24, 24 * time.Hour, true, true}} {
		if got := checkDue(c.hours, now.Add(-c.ago), c.usable, now); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// autoremove and old snaps were looked up again when cleaning: whatever had
// been added since the scan was removed too.
func TestCleanOnlyWhatWasScanned(t *testing.T) {
	useAccount(t, authConfig{Username: "admin"})
	useReboot(t, "true")
	useJobDir(t, false)
	dir := fakeTools(t, map[string]string{
		"apt-get": `d=$(dirname "$0"); case "$*" in *--dry-run*) cat "$d/unused";; *autoremove*) echo "$*" >>"$d/did";; esac`,
		"snap":    `d=$(dirname "$0"); case "$1" in list) cat "$d/snaps";; remove) echo "$*" >>"$d/did";; esac`,
		"find":    "exit 0", // never look at, or delete from, the real folders
		"du":      "exit 0",
	})
	put := func(name, s string) { _ = os.WriteFile(filepath.Join(dir, name), []byte(s), 0600) }
	did := func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "did"))
		_ = os.Remove(filepath.Join(dir, "did"))
		return string(b)
	}
	const snapHead = "Name Version Rev Tracking Publisher Notes\n"
	run := func() (*httptest.ResponseRecorder, cleanerJob) {
		w := call(handleCleanerRun, http.MethodPost, `{"ids":["apt_autoremove","snap_old"]}`)
		waitFor(t, "clean-up", func() bool { jobMu.Lock(); defer jobMu.Unlock(); return !job.Running })
		jobMu.Lock()
		defer jobMu.Unlock()
		return w, job
	}
	put("unused", "Remv liba [1]\n")
	put("snaps", snapHead+"core 1 10 - - disabled\n")
	jobMu.Lock()
	lastReport = nil
	jobMu.Unlock()
	if w, _ := run(); errorCode(w) != "scan_first" || did() != "" {
		t.Errorf("without a scan: %d %s", w.Code, w.Body)
	}
	if w := call(handleCleanerScan, http.MethodGet, ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("scan by GET: %d", w.Code)
	}
	if w := call(handleCleanerScan, http.MethodPost, ""); w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"names"`) {
		t.Fatalf("scan: %d %s", w.Code, w.Body)
	}
	put("unused", "Remv liba [1]\nRemv important [1]\n")
	put("snaps", snapHead+"core 1 10 - - disabled\ncore 1 11 - - disabled\n")
	if _, j := run(); !slices.Equal(j.Changed, []string{"apt_autoremove"}) {
		t.Errorf("changed: %+v", j)
	}
	if s := did(); s != "remove core --revision=10\n" {
		t.Errorf("removed %q, want only the scanned snap", s)
	}
	// The job scanned again, so the user has now been shown the new list.
	if _, j := run(); len(j.Failed) > 0 {
		t.Errorf("second run: %+v", j)
	}
	if s := did(); !strings.Contains(s, "autoremove --purge") || !strings.Contains(s, "--revision=11") {
		t.Errorf("second run did %q", s)
	}
}

func TestOldLogsStayOnOneFileSystem(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(sourceDir, "cleaner.go"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "find /var/log -xdev "); n != 2 || strings.Count(string(b), "`find /var/log ") != n {
		t.Error("the scan or the clean-up of /var/log follows other file systems mounted below it")
	}
}

// Two snapshots in one second got the same name, and the second one failed.
func TestSnapshotNamesDiffer(t *testing.T) {
	if a, b := snapshotStamp(), snapshotStamp(); a == b {
		t.Errorf("twice %s", a)
	}
}

func TestOldSnapshotsAreDeletedOnlyWhenAsked(t *testing.T) {
	all := []string{"uu-20260103-000000", "uu-20260101-000000", "daily", "uu-20260102-000000", "uu-20260102-000000-mine", "uu-20260104-000000", "../etc"}
	const latest = "uu-20260104-000000"
	for keep, want := range map[int][]string{0: nil, 1: {"uu-20260101-000000", "uu-20260102-000000", "uu-20260103-000000"}, 3: {"uu-20260101-000000"}, 4: nil, 9: nil} {
		if got := oldSnapshots(all, latest, keep); !slices.Equal(got, want) {
			t.Errorf("keep %d: %q, want %q", keep, got, want)
		}
	}
	// The clock was set back: the new one has the oldest name.
	if got := oldSnapshots([]string{"uu-20200101-000000", "uu-20260101-000000"}, "uu-20200101-000000", 1); !slices.Equal(got, []string{"uu-20260101-000000"}) {
		t.Errorf("clock set back: %q", got)
	}

	useJobDir(t, false)
	dir := fakeTools(t, map[string]string{
		"findmnt": "echo rpool/ROOT/ubuntu",
		"zfs": `d=$(dirname "$0"); case "$1" in
snapshot) echo "$2" >>"$d/snaps";;
list) cat "$d/snaps";;
destroy) echo "$2" >>"$d/gone";; esac`,
		"btrfs": `d=$(dirname "$0"); case "$2" in snapshot) mkdir "$5";; delete) rmdir "$3"; echo "$3" >>"$d/gone";; esac`,
	})
	_ = os.WriteFile(dir+"/snaps", []byte("rpool/ROOT/ubuntu@uu-20260101-000000\nrpool/ROOT/ubuntu@mine\nrpool/ROOT/ubuntu@uu-20260102-000000\n"), 0600)
	target := t.TempDir()
	for _, n := range []string{"uu-20260101-000000", "uu-20260102-000000", "mine"} {
		_ = os.Mkdir(filepath.Join(target, n), 0700)
	}
	for method, want := range map[string]string{"zfs": "rpool/ROOT/ubuntu@uu-20260101-000000\n", "btrfs": target + "/uu-20260101-000000\n"} {
		for keep, want := range map[int]string{0: "", 2: want} {
			_ = os.Remove(dir + "/gone")
			if keep == 2 {
				// The run that kept everything left one more: start again from three.
				_ = os.WriteFile(dir+"/snaps", []byte("rpool/ROOT/ubuntu@uu-20260101-000000\nrpool/ROOT/ubuntu@mine\nrpool/ROOT/ubuntu@uu-20260102-000000\n"), 0600)
				left, _ := filepath.Glob(target + "/uu-*")
				for _, l := range left {
					if !strings.Contains(l, "uu-2026010") {
						_ = os.Remove(l)
					}
				}
			}
			useSettings(t, Settings{Snapshot: Snapshot{Enabled: true, Method: method, Target: target, Keep: keep}})
			if err := createSnapshot(); err != nil {
				t.Fatalf("%s: %v", method, err)
			}
			gone, _ := os.ReadFile(dir + "/gone")
			if string(gone) != want {
				t.Errorf("%s, keep %d: deleted %q, want %q", method, keep, gone, want)
			}
			_ = os.MkdirAll(filepath.Join(target, "uu-20260101-000000"), 0700)
		}
	}
}

// Saving one channel while another was deleted wrote to the old position.
func TestSaveChannelWhileAnotherIsDeleted(t *testing.T) {
	useAccount(t, authConfig{Username: "admin"})
	resetNotify(t)
	lost := 0
	for range 400 {
		ntMu.Lock()
		nt.Channels = []NotifyChannel{
			{ID: "aaaaaa", Type: "webhook", Fields: map[string]string{"url": "https://a.example"}},
			{ID: "bbbbbb", Type: "gotify", Name: "old", Fields: map[string]string{"url": "http://localhost", "token": "T"}},
			{ID: "cccccc", Type: "webhook", Name: "other", Fields: map[string]string{"url": "https://c.example"}},
		}
		ntMu.Unlock()
		var wg sync.WaitGroup
		wg.Go(func() {
			call(handleNotify, http.MethodPost, `{"action":"save","channel":{"id":"bbbbbb","type":"gotify","name":"new","fields":{"url":"http://localhost"}}}`)
		})
		wg.Go(func() { call(handleNotify, http.MethodPost, `{"action":"delete","channel":{"id":"aaaaaa"}}`) })
		wg.Wait()
		ntMu.Lock()
		if len(nt.Channels) != 2 || nt.Channels[0].Name != "new" || nt.Channels[0].Fields["token"] != "T" || nt.Channels[1].Name != "other" {
			lost++
		}
		ntMu.Unlock()
	}
	if lost > 0 {
		t.Errorf("%d of 400 times the wrong channel was written", lost)
	}
}

// A message was marked as sent before sending, and never tried again.
func TestNotificationIsTriedAgain(t *testing.T) {
	resetNotify(t)
	old := notifyRetry
	notifyRetry = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond, 10 * time.Millisecond}
	defer func() { notifyRetry = old }()
	var hits, fails atomic.Int32
	var code atomic.Int32
	var onHit func()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) <= fails.Load() {
			w.WriteHeader(int(code.Load()))
		}
		if onHit != nil {
			onHit()
		}
	}))
	defer srv.Close()
	c := NotifyChannel{ID: "abcdef", Type: "webhook", Enabled: true, Events: []string{"security_new"}, Fields: map[string]string{"url": srv.URL}}
	set := func(cs ...NotifyChannel) { ntMu.Lock(); nt.Channels = cs; ntMu.Unlock() }
	for _, x := range []struct {
		name              string
		code, fails, want int32
		onHit             func()
	}{
		{"service down for a while", 503, 2, 3, nil},
		{"down for good", 503, 99, 4, nil},
		{"wrong token", 401, 99, 1, nil},
		{"channel deleted meanwhile", 503, 99, 1, func() { set() }},
	} {
		set(c)
		hits.Store(0)
		code.Store(x.code)
		fails.Store(x.fails)
		onHit = x.onHit
		deliver(c, "security_new", "t", "b")
		if hits.Load() != x.want {
			t.Errorf("%s: sent %d times, want %d", x.name, hits.Load(), x.want)
		}
	}
}

func TestWebPushDevices(t *testing.T) {
	useAccount(t, authConfig{Username: "admin"})
	resetNotify(t)
	body := func(key, auth string) string {
		return `{"endpoint":"https://push.example/1","keys":{"p256dh":"` + key + `","auth":"` + auth + `"}}`
	}
	subs := func() int { ntMu.Lock(); defer ntMu.Unlock(); return len(nt.Subs) }
	if w := call(handleWebPushSubscribe, http.MethodPost, body(testPushKey, testPushAuth)); w.Code != http.StatusOK || subs() != 1 {
		t.Fatalf("subscribe: %d %s", w.Code, w.Body)
	}
	for name, b := range map[string]string{"key": body("AAAA", testPushAuth), "auth": body(testPushKey, "AAAA")} {
		if w := call(handleWebPushSubscribe, http.MethodPost, b); w.Code != http.StatusBadRequest || subs() != 1 {
			t.Errorf("bad %s: %d, %d devices left", name, w.Code, subs())
		}
	}
	// One device after the other took up to 12 seconds each.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		if r.URL.Path == "/3" {
			w.WriteHeader(http.StatusGone)
		}
	}))
	defer srv.Close()
	oldOut := httpOut
	httpOut = srv.Client()
	defer func() { httpOut = oldOut }()
	ntMu.Lock()
	nt.Subs = nil
	for i := range 30 {
		nt.Subs = append(nt.Subs, PushSub{Endpoint: fmt.Sprint(srv.URL, "/", i), P256dh: testPushKey, Auth: testPushAuth})
	}
	ntMu.Unlock()
	start := time.Now()
	if err := webPushSendAll("t", "b"); err != nil {
		t.Error(err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("30 devices took %s", d)
	}
	if subs() != 29 {
		t.Errorf("%d devices, want the gone one removed", subs())
	}
}

// Failed sign-ins pushed everything else out of the history.
func TestFailedSignInsDoNotFloodTheAudit(t *testing.T) {
	auditMu.Lock()
	loadAuditLocked()
	old := auditLog
	auditLog = nil
	for i := range 300 {
		auditLog = append(auditLog, AuditEntry{Action: "upgrade_all", Target: fmt.Sprint(i)})
	}
	auditMu.Unlock()
	defer func() { auditMu.Lock(); auditLog = old; _ = saveJSON(auditFile(), auditLog); auditMu.Unlock() }()
	for range 260 {
		audit("x", "login_failed", "", "203.0.113.1")
	}
	auditMu.Lock()
	defer auditMu.Unlock()
	real, failed := 0, 0
	for _, e := range auditLog {
		if e.Action == "login_failed" {
			failed++
		} else {
			real++
		}
	}
	if real != 300 || failed != maxFailedEntries {
		t.Errorf("%d real entries and %d failures", real, failed)
	}
}

// Other sessions stayed signed in after a new username or after turning on 2FA.
func TestOtherSessionsEndWithTheOldCredentials(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, me []*http.Cookie) *httptest.ResponseRecorder{
		"username": func(_ *testing.T, me []*http.Cookie) *httptest.ResponseRecorder {
			return call(requireAPIAuth(handleAuthCredentials), http.MethodPost, `{"current_password":"`+testPass+`","new_username":"boss"}`, me...)
		},
		"2FA": func(t *testing.T, me []*http.Cookie) *httptest.ResponseRecorder {
			w := call(requireAPIAuth(handleOTPSetup), http.MethodPost, `{"current_password":"`+testPass+`"}`, me...)
			credMu.Lock()
			sec := pendingSetup
			credMu.Unlock()
			if sec == "" {
				t.Fatalf("setup: %d %s", w.Code, w.Body)
			}
			code, _ := totpAt(sec, time.Now().Unix()/30)
			return call(requireAPIAuth(handleOTPEnable), http.MethodPost, `{"code":"`+code+`","current_password":"`+testPass+`"}`, me...)
		},
	} {
		t.Run(name, func(t *testing.T) {
			useAccount(t, authConfig{Username: "admin", PasswordHash: cheapHash(testPass)})
			me, other := signIn(t, ""), signIn(t, "")
			if w := change(t, me); w.Code != http.StatusOK {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			if !signedIn(me) || signedIn(other) {
				t.Errorf("own session %v, other session %v", signedIn(me), signedIn(other))
			}
		})
	}
}

func TestHomeosTicketTimesAndUser(t *testing.T) {
	resetHomeos(t, homeosLink{Enabled: true, Secret: "hos_s"})
	now := time.Now()
	ticket := func(nonce string, iat, exp int64) string {
		return signTicket("hos_s", map[string]any{"iss": "homeos", "user": "lan", "iat": now.Unix() + iat, "exp": now.Unix() + exp, "nonce": nonce + "-0123456789abcdef"})
	}
	if _, err := readTicket(ticket("a", 20, 10), now); err == nil {
		t.Error("a ticket that ends before it starts was accepted")
	}
	if user, err := readTicket(ticket("b", 0, 60), now); err != nil || user != "lan" {
		t.Errorf("user %q, %v", user, err)
	}
}

// apt prints a package's whole history, and a read-only token can ask for the
// package list again and again.
func TestHostQueriesAreLimited(t *testing.T) {
	dir := fakeTools(t, map[string]string{
		"apt-get":    `echo 'demo (2.0) noble; urgency=medium'; echo; echo '  * x'; yes '  * more'`,
		"dpkg-query": `case "$*" in *Installed-Size*) echo x >>"$(dirname "$0")/runs";; esac; printf 'demo\t1\tii \t1\ta\tamd64\tx\n'`,
	})
	within(t, 15*time.Second, "changelog", func() {
		r := httptest.NewRequest(http.MethodGet, "/api/changelog/demo", nil)
		w := httptest.NewRecorder()
		handleChangelog(w, r)
		var d struct{ Entries []ChangelogEntry }
		if _ = json.Unmarshal(w.Body.Bytes(), &d); w.Code != http.StatusOK || len(d.Entries) != 1 {
			t.Errorf("%d %.200s", w.Code, w.Body)
		}
	})
	instMu.Lock()
	instCache, instAt = nil, time.Time{}
	instMu.Unlock()
	defer dropInstalledCache()
	for range 5 {
		installedPackages(true)
	}
	if b, _ := os.ReadFile(dir + "/runs"); len(b) != 2 {
		t.Errorf("the host was asked %d times", len(b)/2)
	}
}
