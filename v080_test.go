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

func TestParseProWarning(t *testing.T) {
	raw := `{"attached":true,"services":[
		{"name":"livepatch","status":"warning","status_details":"The current kernel (7.0.0-48-generic) is not covered by livepatch."},
		{"name":"esm-infra","status":"enabled","status_details":"should not show"},
		{"name":"esm-apps","status":"warning","status-details":"Check-in failed"},
		{"name":"fips","status":"warning","warning":{"message":"ignored"}}
	]}`
	p := parseProStatus(raw)
	if len(p.Services) != 3 {
		t.Fatalf("%+v", p.Services)
	}
	if p.Services[0].Detail != "The current kernel (7.0.0-48-generic) is not covered by livepatch." {
		t.Fatalf("livepatch detail %q", p.Services[0].Detail)
	}
	if p.Services[1].Detail != "" {
		t.Fatalf("enabled detail leaked %q", p.Services[1].Detail)
	}
	if p.Services[2].Detail != "Check-in failed" {
		t.Fatalf("hyphen detail %q", p.Services[2].Detail)
	}
	over := `{"attached":true,"services":[{"name":"livepatch","status":"warning","status_details":"","description_override":"Current kernel is not supported","warning":{"code":"livepatch-kernel-not-supported","message":"The current kernel (7.0.0-48-generic) is not covered by livepatch."}}]}`
	if d := parseProStatus(over).Services[0].Detail; !strings.Contains(d, "7.0.0-48-generic") {
		t.Fatalf("override/warning detail %q", d)
	}
	secret := `{"attached":true,"services":[{"name":"livepatch","status":"warning","warning":{"message":"machine token supersecretvalue1234567890abcdefghij"}}]}`
	if d := parseProStatus(secret).Services[0].Detail; d != "" {
		t.Fatalf("secret detail %q", d)
	}
}

func TestPickLoginUser(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\nnobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\nubuntu:x:1000:1000:Ubuntu:/home/ubuntu:/bin/bash\nminh:x:1001:1001:Minh:/home/minh:/bin/bash\nguest:x:1002:1002:Guest:/home/guest:/usr/sbin/nologin\n"
	a, ok := pickLoginUser(passwd, "sudo:x:27:minh\nadmin:x:120:\n")
	if !ok || a.Name != "minh" || a.GID != "1001" {
		t.Fatalf("%+v %v", a, ok)
	}
	a, ok = pickLoginUser(passwd, "")
	if !ok || a.Name != "ubuntu" {
		t.Fatalf("fallback %+v", a)
	}
	if _, ok = pickLoginUser("root:x:0:0:root:/root:/bin/bash\n", ""); ok {
		t.Fatal("root only")
	}
}

func TestShellPlan(t *testing.T) {
	argv, login, root, code := shellPlan(false, hostAcct{Name: "minh", GID: "1001"}, true)
	joined := strings.Join(argv, " ")
	if code != "" || root || login != "minh" || !strings.Contains(joined, "setpriv") || !strings.Contains(joined, "--reuid=minh") {
		t.Fatalf("%v %s root=%v %s", argv, login, root, code)
	}
	if strings.Contains(joined, "sh -c") {
		t.Fatal("shell")
	}
	_, _, root, code = shellPlan(false, hostAcct{}, false)
	if code != "no_user" || root {
		t.Fatalf("code %s", code)
	}
	_, _, _, code = shellPlan(false, hostAcct{Name: "minh;id", GID: "1001"}, true)
	if code != "no_user" {
		t.Fatal(code)
	}
	argv, login, root, code = shellPlan(true, hostAcct{}, false)
	if code != "" || !root || login != "root" || strings.Contains(strings.Join(argv, " "), "setpriv") {
		t.Fatalf("root plan %v %s %v %s", argv, login, root, code)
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
	none := "patch state: no live kernel patches available for kernel 7.0.0-48-generic\n"
	if got := parseLivepatchInfo(none); got.PatchState != "none" || !strings.Contains(got.Detail, "no live") {
		t.Fatalf("no patches: %+v", got)
	}
	covered := "kernel: 7.0.0-48-generic\nkernel state: ✗ kernel 7.0.0-48-generic is not covered by Livepatch\npatch state: ✓ no live kernel patches available for kernel 7.0.0-48-generic\nserver check-in: succeeded\nlast check: 2 minutes ago\n"
	if got := parseLivepatchInfo(covered); got.Kernel != "7.0.0-48-generic" || got.PatchState != "unsupported" || got.Check != "succeeded" || got.Checked != "2 minutes ago" || !strings.Contains(got.KernelNote, "not covered") {
		t.Fatalf("not covered: %+v", got)
	}
	yaml := "patchState: nothing-to-apply\nversion: \"\"\n"
	if got := parseLivepatchInfo(yaml); got.PatchState != "none" {
		t.Fatalf("patchState: %+v", got)
	}
	wait := "patch state: live kernel patches are downloaded, but the kernel module is not yet inserted\n"
	if got := parseLivepatchInfo(wait); got.PatchState != "available" {
		t.Fatalf("downloaded: %+v", got)
	}
	js2 := `{"status":[{"kernel":"7.0.0-48-generic","livepatch":{"patchState":"nothing-to-apply","checkState":"checked","version":""}}]}`
	if got := parseLivepatchInfo(js2); got.PatchState != "none" || got.Check != "succeeded" || got.Kernel != "7.0.0-48-generic" {
		t.Fatalf("patchState json: %+v", got)
	}
	human := "last check: 15 minutes ago\nkernel: 7.0.0-48-generic\nserver check-in: succeeded\nkernel state: ✗ kernel is not covered by Livepatch\npatch state: ✓ no livepatches available for kernel 7.0.0-48-generic\nmachine id: ec2secretvalue1234567890abcdefghij\n"
	if got := parseLivepatchInfo(human); got.Kernel != "7.0.0-48-generic" || got.PatchState != "unsupported" || got.Check != "succeeded" || got.Checked != "15 minutes ago" || !strings.Contains(got.KernelNote, "not covered") || !strings.Contains(got.Detail, "no livepatches") {
		t.Fatalf("human not covered: %+v", got)
	}
	facts := livepatchFacts(human)
	if len(facts) < 4 {
		t.Fatalf("facts: %v", facts)
	}
	for _, f := range facts {
		if strings.Contains(strings.ToLower(f), "secret") || strings.Contains(f, "machine id") {
			t.Fatalf("secret fact: %q", f)
		}
	}
	jsCovered := `{"last-check":"2026-12-21T07:00:00Z","status":[{"kernel":"7.0.0-48-generic","supported":"unsupported","livepatch":{"checkState":"checked","patchState":"nothing-to-apply","version":""}}]}`
	if got := parseLivepatchInfo(jsCovered); got.PatchState != "unsupported" || got.Check != "succeeded" || got.Kernel != "7.0.0-48-generic" || got.KernelNote == "" {
		t.Fatalf("json unsupported: %+v", got)
	}
	codeOnly := `{"attached":true,"services":[{"name":"livepatch","status":"warning","warning":{"code":"livepatch-kernel-not-supported"}}]}`
	if p := parseProStatus(codeOnly); len(p.Services) != 1 || !strings.Contains(p.Services[0].Detail, "not covered") {
		t.Fatalf("warning code: %+v", p.Services)
	}
	both := "last check: 2 minutes ago\nkernel: 7.0.0-48-generic\nkernel state: ✗ kernel is not covered by Livepatch\npatch state: ✓ no live kernel patches available for kernel 7.0.0-48-generic\n---UU-JSON---\n{\"status\":[{\"kernel\":\"7.0.0-48-generic\",\"supported\":\"unsupported\",\"livepatch\":{\"state\":\"nothing-to-apply\",\"checkState\":\"checked\"}}]}\n"
	if got := parseLivepatchInfo(both); got.PatchState != "unsupported" || got.Kernel != "7.0.0-48-generic" || got.Checked != "2 minutes ago" || !strings.Contains(got.KernelNote, "not covered") || !strings.Contains(got.Detail, "no live") {
		t.Fatalf("humane+json: %+v", got)
	}
	bare := "Livepatch is not available for kernel 7.0.0-48-generic\n"
	if got := parseLivepatchInfo(bare); got.Detail == "" || got.PatchState != "none" {
		t.Fatalf("excerpt: %+v", got)
	}
	quoted := "\"kernel\": \"7.0.0-48-generic\"\n\"patchState\": \"nothing-to-apply\"\n"
	if got := parseLivepatchInfo(quoted); got.Kernel != "7.0.0-48-generic" || got.PatchState != "none" {
		t.Fatalf("quoted json lines: %+v", got)
	}
	idle := "[10:00:00] Before refresh:\nfully-patched: true\nversion: \"\"\n[10:00:01] After refresh:\nfully-patched: true\nversion: \"\"\n"
	if got := classifyRefreshOutput(idle); got != "none" {
		t.Fatalf("idle refresh: %s", got)
	}
	applied := "Before refresh:\nfully-patched: false\nversion: \"\"\nAfter refresh:\nfully-patched: true\nversion: \"113.1\"\n"
	if got := classifyRefreshOutput(applied); got != "applied" {
		t.Fatalf("applied refresh: %s", got)
	}
	ready := "After refresh:\npatch state: live kernel patches are downloaded, but the kernel module is not yet inserted\n"
	if got := classifyRefreshOutput(ready); got != "available" {
		t.Fatalf("ready refresh: %s", got)
	}
	chk, errc := livepatchCommand("check", true, "on")
	if errc != "" || len(chk) != 4 || chk[3] != "status" {
		t.Fatalf("check: %v %s", chk, errc)
	}
	if _, errc = livepatchCommand("check", true, "off"); errc != "livepatch_off" {
		t.Fatalf("check off: %s", errc)
	}
}
