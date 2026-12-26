package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseLivepatch(t *testing.T) {
	pro := `{"services":[{"name":"esm-apps","status":"enabled"},{"name":"livepatch","status":"enabled"}]}`
	if got := parseLivepatch(pro, ""); got != "on" {
		t.Fatalf("pro enabled: %q", got)
	}
	proOff := `{"services":[{"name":"livepatch","status":"disabled"}]}`
	if got := parseLivepatch(proOff, ""); got != "off" {
		t.Fatalf("pro disabled: %q", got)
	}
	if got := parseLivepatch("", ""); got != "" {
		t.Fatalf("nothing installed: %q", got)
	}
	// canonical-livepatch only (snap, no Ubuntu Pro json)
	lp := "last check: 5 minutes ago\nkernel: 6.8.0-50.51-generic\nserver check-in: succeeded\npatch state: applied\n"
	if got := parseLivepatch("", lp); got != "on" {
		t.Fatalf("lp applied: %q", got)
	}
	if got := parseLivepatch("", "Machine is not enabled. Please run 'canonical-livepatch enable'"); got != "off" {
		t.Fatalf("lp not enabled: %q", got)
	}
	// pro says disabled but livepatch client reports applied -> on
	if got := parseLivepatch(proOff, lp); got != "on" {
		t.Fatalf("mixed: %q", got)
	}
}

func TestAptJobValidation(t *testing.T) {
	_ = os.MkdirAll("data", 0700)
	defer clearAptJob()
	saveAptJob(&aptJob{Unit: "x", Log: "/etc/passwd", RC: "/run/ubuntu-update/a.rc"})
	if loadAptJob() != nil {
		t.Fatal("a job outside /run/ubuntu-update must be refused")
	}
	saveAptJob(&aptJob{Unit: "ubuntu-update-apt-dnu6onpqjw2b", Log: hostJobDir + "/dnu6onpqjw2b.log", RC: hostJobDir + "/dnu6onpqjw2b.rc", Kind: "all", Names: []string{"curl"}})
	j := loadAptJob()
	if j == nil || j.Kind != "all" || len(j.Names) != 1 {
		t.Fatalf("job not loaded: %+v", j)
	}
}

func TestRepairWithoutDetach(t *testing.T) {
	// Not host mode: the command runs directly and its output feeds the tracker.
	p := &Progress{Active: true}
	tr := newTracker(p)
	rc := runHostTracked([]string{"sh", "-c", "echo 'Setting up foo (1.0) ...'; echo 'E: dpkg was interrupted, you must manually run'; exit 3"}, "test", tr, &aptJob{Kind: "repair"})
	if rc != 3 {
		t.Fatalf("rc = %d", rc)
	}
	if tr.res.ErrorCode != "dpkg_interrupted" {
		t.Fatalf("error code = %q", tr.res.ErrorCode)
	}
}

func TestTerminalPTY(t *testing.T) {
	if _, err := os.Stat("/dev/ptmx"); err != nil {
		t.Skip("no /dev/ptmx")
	}
	s, err := startTerminal("", "tester", 80, 24, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.kill()
	if _, err := s.ptmx.Write([]byte("echo UU_$((40+2))_OK; stty size\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		out := string(s.buf)
		s.mu.Unlock()
		if strings.Contains(out, "UU_42_OK") && strings.Contains(out, "24 80") {
			setWinsize(s.ptmx, 100, 30)
			_, _ = s.ptmx.Write([]byte("stty size; exit\n"))
			for time.Now().Before(deadline) {
				if s.isExited() {
					s.mu.Lock()
					out = string(s.buf)
					s.mu.Unlock()
					if !strings.Contains(out, "30 100") {
						t.Fatalf("resize not applied: %q", out)
					}
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			t.Fatal("shell did not exit")
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.Fatalf("no output: %q", string(s.buf))
}

func TestFollowDetachedJob(t *testing.T) {
	dir := t.TempDir()
	j := &aptJob{Unit: "none", Log: dir + "/j.log", RC: dir + "/j.rc"}
	_ = os.WriteFile(j.Log, []byte("Reading package lists...\npmstatus:docker-ce:50:Unpacking docker-ce\n"), 0600)
	go func() {
		time.Sleep(600 * time.Millisecond)
		f, _ := os.OpenFile(j.Log, os.O_APPEND|os.O_WRONLY, 0600)
		f.WriteString("Setting up docker-ce (5:29.1) ...\n1 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\npartial line without newline")
		f.Close()
		_ = os.WriteFile(j.RC, []byte("0\n"), 0600)
	}()
	p := &Progress{Active: true}
	tr := newTracker(p)
	rc := followJob(j, tr.take)
	if rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if tr.res.Upgraded != 1 || p.Pkg != "docker-ce" {
		t.Fatalf("tracker: upgraded=%d pkg=%q", tr.res.Upgraded, p.Pkg)
	}
	if _, err := os.Stat(j.Log); err == nil {
		t.Fatal("log file not removed")
	}
	mu.Lock()
	last := state.Log[len(state.Log)-1]
	mu.Unlock()
	if !strings.HasSuffix(last, "partial line without newline") {
		t.Fatalf("last log line = %q", last)
	}
}
