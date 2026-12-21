package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestHostIsLinkLocal(t *testing.T) {
	yes := []string{
		"169.254.169.254",
		"169.254.1.1:80",
		"169.254.169.254.",
		"[fe80::1]:443",
		"fe80::1",
		"ff02::1",
	}
	for _, h := range yes {
		if !hostIsLinkLocal(h) {
			t.Errorf("want link-local: %q", h)
		}
	}
	no := []string{"", "127.0.0.1", "10.1.2.3", "192.168.1.1", "8.8.8.8", "[::1]:80", "172.16.0.5:8080"}
	for _, h := range no {
		if hostIsLinkLocal(h) {
			t.Errorf("not link-local: %q", h)
		}
	}
	if !urlIsLinkLocal("http://169.254.169.254/latest/meta-data") {
		t.Fatal("metadata URL")
	}
	if urlIsLinkLocal("http://10.0.0.5:8080/gotify") || urlIsLinkLocal("not a url") || urlIsLinkLocal("") {
		t.Fatal("private LAN and junk URLs stay allowed")
	}
}

func TestParseNeedrestart(t *testing.T) {
	out := "NEEDRESTART-VER: 3.7\nNEEDRESTART-KCUR: 6.8.0-1\nNEEDRESTART-SVC: ssh.service\nNEEDRESTART-SVC: docker.service\nNEEDRESTART-SVC: ../evil\nNEEDRESTART-SVC: ssh.service\nNEEDRESTART-SVC: not a unit\n"
	ok, units := parseNeedrestart(out)
	if !ok || strings.Join(units, ",") != "ssh.service,docker.service" {
		t.Fatalf("got %v %v", ok, units)
	}
	ok, units = parseNeedrestart("nothing here\n")
	if ok || len(units) != 0 {
		t.Fatalf("missing tool: %v %v", ok, units)
	}
}

func TestParseSnapRefreshList(t *testing.T) {
	out := "Name                       Version  Rev   Size   Publisher    Notes\nfirefox                    133.0.3  5600  245MB  mozilla**    -\ncore22                     20241119 999   50MB   canonical*   -\nAll snaps up to date.\nNot-A-Snap                 1        xx\n"
	got := parseSnapRefreshList(out)
	if len(got) != 2 || got[0].Name != "firefox" || got[0].Rev != "5600" || got[0].Publisher != "mozilla" {
		t.Fatalf("%+v", got)
	}
	if got[1].Publisher != "canonical" {
		t.Fatalf("publisher %q", got[1].Publisher)
	}
	if len(parseSnapRefreshList("")) != 0 {
		t.Fatal("empty")
	}
}

func TestParseProStatus(t *testing.T) {
	raw := `{"attached":true,"services":[{"name":"esm-infra","status":"enabled"},{"name":"esm-apps","status":"disabled"},{"name":"livepatch","status":""},{"name":"fips","status":"n/a"}]}`
	p := parseProStatus(raw)
	if !p.Installed || !p.Attached || len(p.Services) != 3 {
		t.Fatalf("%+v", p)
	}
	if p.Services[0].Name != "esm-infra" || p.Services[2].Name != "livepatch" || p.Services[2].Status != "disabled" {
		t.Fatalf("%+v", p.Services)
	}
	empty := parseProStatus("")
	if empty.Installed || len(empty.Services) != 0 {
		t.Fatalf("empty %+v", empty)
	}
	if parseProStatus("not-json").Installed {
		t.Fatal("junk")
	}
}

func TestValidSnapTarget(t *testing.T) {
	if !validSnapTarget("/timeshift") || !validSnapTarget("/mnt/btrfs/snaps") {
		t.Fatal("good paths")
	}
	for _, bad := range []string{"", "timeshift", "/tmp/../etc", "/tmp//x", "/etc/passwd;rm"} {
		if validSnapTarget(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
	s := Snapshot{Enabled: true, Method: "nope", Target: "/tmp/../etc"}
	normalizeSnapshot(&s)
	if s.Method != "auto" || s.Target != "" {
		t.Fatalf("%+v", s)
	}
}

func TestAuthCookiesSameSiteStrict(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	setAuthCookies(rr, req, "sid", "csrf", 3600)
	var saw int
	for _, line := range rr.Header().Values("Set-Cookie") {
		if !strings.Contains(line, "SameSite=Strict") {
			t.Fatalf("cookie %q", line)
		}
		saw++
	}
	if saw != 2 {
		t.Fatalf("cookies %d", saw)
	}
}

func TestClearHomeosLink(t *testing.T) {
	path := homeosFile()
	orig, err := os.ReadFile(path)
	had := err == nil
	t.Cleanup(func() {
		if had {
			_ = os.WriteFile(path, orig, 0600)
		} else {
			_ = os.Remove(path)
		}
		hlMu.Lock()
		hl = homeosLink{}
		hlInit = false
		hlMu.Unlock()
	})
	hlMu.Lock()
	hl = homeosLink{Enabled: true, Secret: "hos_testsecret", Created: "now"}
	hlInit = true
	hlMu.Unlock()
	if !clearHomeosLink() {
		t.Fatal("expected a clear")
	}
	hlMu.Lock()
	secret, on := hl.Secret, hl.Enabled
	hlMu.Unlock()
	if secret != "" || on {
		t.Fatalf("still set %q %v", secret, on)
	}
	b, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(b), "hos_testsecret") {
		t.Fatalf("file %v %s", err, b)
	}
	if clearHomeosLink() {
		t.Fatal("second clear should be a no-op")
	}
}

func TestPBKDF2Iterations(t *testing.T) {
	if pbkdf2Iterations < 600000 {
		t.Fatalf("iterations %d", pbkdf2Iterations)
	}
}

func TestLivepatchCommandAndStatus(t *testing.T) {
	cmd, errc := livepatchCommand("refresh", true, "on")
	if errc != "" || len(cmd) != 4 || cmd[2] != "canonical-livepatch" || cmd[3] != "refresh" {
		t.Fatalf("refresh: %v %s", cmd, errc)
	}
	if _, errc = livepatchCommand("refresh", false, "off"); errc != "livepatch_off" {
		t.Fatalf("refresh off: %s", errc)
	}
	if _, errc = livepatchCommand("enable", false, "off"); errc != "not_attached" {
		t.Fatalf("enable detached: %s", errc)
	}
	if _, errc = livepatchCommand("enable", true, ""); errc != "not_installed" {
		t.Fatalf("enable missing: %s", errc)
	}
	if _, errc = livepatchCommand("enable", true, "on"); errc != "already_on" {
		t.Fatalf("enable on: %s", errc)
	}
	cmd, errc = livepatchCommand("enable", true, "off")
	if errc != "" || len(cmd) != 6 || cmd[2] != "pro" || cmd[3] != "enable" || cmd[4] != "--assume-yes" || cmd[5] != "livepatch" {
		t.Fatalf("enable: %v %s", cmd, errc)
	}
	if _, errc = livepatchCommand("attach", true, "off"); errc != "bad_action" {
		t.Fatalf("attach: %s", errc)
	}
	for _, c := range cmd {
		if strings.Contains(strings.ToLower(c), "token") {
			t.Fatalf("token in argv: %q", c)
		}
	}

	text := "kernel: 6.8.0-50.51-generic\nmachine-token: supersecretvalue1234567890\npatch state: all applicable livepatch modules inserted\nserver check-in: succeeded\npatch version: 87.1\n"
	info := parseLivepatchInfo(text)
	if info.Kernel != "6.8.0-50.51-generic" || info.PatchState != "applied" || info.Version != "87.1" || info.Check != "succeeded" {
		t.Fatalf("text info: %+v", info)
	}
	if strings.Contains(info.Kernel+info.Version+info.PatchState, "secret") {
		t.Fatal("secret leaked into info")
	}
	js := `{"status":[{"kernel":"6.8.0-50-generic","livepatch":{"state":"nothing-to-apply","version":"88.2"},"machineToken":"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcd"}]}`
	info = parseLivepatchInfo(js)
	if info.Kernel != "6.8.0-50-generic" || info.PatchState != "none" || info.Version != "88.2" {
		t.Fatalf("json info: %+v", info)
	}
	if redactSecrets("patch state: applied") != "patch state: applied" {
		t.Fatal("clean line redacted")
	}
	if redactSecrets("machine token: abc") != "[redacted]" {
		t.Fatal("token line kept")
	}
	if !cmdNeedsRedact([]string{"env", livepatchPath, "canonical-livepatch", "refresh"}) {
		t.Fatal("refresh should redact")
	}
	if cmdNeedsRedact([]string{"apt-get", "upgrade"}) {
		t.Fatal("apt should not redact")
	}
}
