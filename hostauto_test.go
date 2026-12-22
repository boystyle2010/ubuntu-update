package main

import (
	"strings"
	"testing"
)

func TestParseHostAutoStock(t *testing.T) {
	files := map[string]string{
		"20auto-upgrades": `
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
`,
		"50unattended-upgrades": `
// "${distro_id}:${distro_codename}-updates";
Unattended-Upgrade::Allowed-Origins {
    "${distro_id}:${distro_codename}";
    "${distro_id}:${distro_codename}-security";
    "${distro_id}ESMApps:${distro_codename}-apps-security";
    "${distro_id}ESM:${distro_codename}-infra-security";
};
Unattended-Upgrade::Package-Blacklist {
};
`,
	}
	a := parseHostAuto(files, "Ubuntu", "resolute")
	if !a.Present || !a.Enabled || !a.Lists || a.CoversUpdates || a.Blacklist != 0 {
		t.Fatalf("flags: %+v", a)
	}
	if len(a.Origins) != 4 || a.Origins[1] != "Ubuntu:resolute-security" {
		t.Fatalf("origins: %v", a.Origins)
	}
	if !a.OriginsKnown {
		t.Fatal("stock Allowed-Origins should be known")
	}
	if a.AutoReboot || len(a.Risky) != 0 {
		t.Fatalf("stock should not reboot or bypass phasing: %+v", a)
	}
}

func TestRiskyOriginsAndAutoReboot(t *testing.T) {
	files := map[string]string{
		"50unattended-upgrades": `
Unattended-Upgrade::Allowed-Origins {
    "${distro_id}:${distro_codename}-security";
    "${distro_id}:${distro_codename}-updates";
    "Docker:stable";
};
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "03:00";
`,
	}
	a := parseHostAuto(files, "Ubuntu", "resolute")
	if !a.AutoReboot || a.RebootTime != "03:00" {
		t.Fatalf("reboot: %+v", a)
	}
	if len(a.Risky) != 2 || a.Risky[0] != "Ubuntu:resolute-updates" || a.Risky[1] != "Docker:stable" {
		t.Fatalf("risky: %v", a.Risky)
	}
}

func TestRebootIsStale(t *testing.T) {
	const day = int64(24 * 3600)
	if rebootIsStale(true, 100, 100+6*day) {
		t.Fatal("6 days is not stale")
	}
	if !rebootIsStale(true, 100, 100+7*day) {
		t.Fatal("7 days is stale")
	}
	if rebootIsStale(false, 100, 100+14*day) {
		t.Fatal("no flag")
	}
}

func TestParseHostAutoLaterFileWins(t *testing.T) {
	files := map[string]string{
		"20auto-upgrades": `APT::Periodic::Unattended-Upgrade "1";`,
		"52local":         `APT::Periodic::Unattended-Upgrade "0";`,
	}
	a := parseHostAuto(files, "Ubuntu", "resolute")
	if a.Enabled {
		t.Fatal("later file should turn it off")
	}
}

func TestOriginAllowed(t *testing.T) {
	allowed := []string{"Ubuntu:resolute", "Ubuntu:resolute-security"}
	if !originAllowed("Ubuntu:26.04/resolute-security", allowed) {
		t.Fatal("security pocket should match")
	}
	if originAllowed("Docker:resolute", allowed) {
		t.Fatal("docker origin must not match the Ubuntu release pocket")
	}
	if originAllowed("Ubuntu:resolute-updates", allowed) {
		t.Fatal("updates pocket is not allowed")
	}
}

func TestMarkHostSkip(t *testing.T) {
	auto := HostAuto{
		Present: true, Enabled: true,
		Origins: []string{"Ubuntu:resolute", "Ubuntu:resolute-security"},
	}
	sim := "" +
		"Inst openssl [1] (2 Ubuntu:26.04/resolute-security [amd64])\n" +
		"Inst docker-ce [1] (2 Docker:resolute [amd64])\n" +
		"Inst vim [1] (2 Ubuntu:resolute-updates [amd64])\n"
	pkgs := []Package{
		{Name: "openssl", Origin: "resolute-security", Security: true},
		{Name: "docker-ce", Origin: "resolute"},
		{Name: "vim", Origin: "resolute-updates"},
		{Name: "curl", Origin: "resolute-security"},
	}
	markHostSkip(pkgs, sim, auto)
	if pkgs[0].HostSkip || !pkgs[1].HostSkip || !pkgs[2].HostSkip || pkgs[3].HostSkip {
		t.Fatalf("skip flags: %+v", pkgs)
	}
}

func TestParseUULogTime(t *testing.T) {
	tail := "noise\n2026-12-22 06:15:01,123 INFO Starting\n2026-12-22 06:16:02,9 INFO done\n"
	if parseUULogTime(tail) == 0 {
		t.Fatal("expected a timestamp")
	}
}

func TestBlockCommentIsNotAnOrigin(t *testing.T) {
	files := map[string]string{
		"20auto-upgrades": `APT::Periodic::Unattended-Upgrade "1";`,
		"50unattended-upgrades": `
/*
Unattended-Upgrade::Allowed-Origins {
    "${distro_id}:${distro_codename}-security";
};
*/
`,
	}
	a := parseHostAuto(files, "Ubuntu", "resolute")
	if a.OriginsKnown || len(a.Origins) != 0 {
		t.Fatalf("commented block was read as live: %+v", a)
	}
	pkgs := []Package{{Name: "openssl", Origin: "resolute-security", Security: true}}
	markHostSkip(pkgs, "Inst openssl [1] (2 Ubuntu:resolute-security [amd64])\n", a)
	if pkgs[0].HostSkip {
		t.Fatal("unknown allow list must not be labeled")
	}
}

func TestOriginsPattern(t *testing.T) {
	files := map[string]string{
		"20auto-upgrades": `APT::Periodic::Unattended-Upgrade "1";`,
		"50unattended-upgrades": `
Unattended-Upgrade::Origins-Pattern {
    "origin=Ubuntu,archive=${distro_codename}-security";
    "origin=Docker,codename=${distro_codename}";
};
`,
	}
	a := parseHostAuto(files, "Ubuntu", "resolute")
	if !a.OriginsKnown || len(a.Origins) != 0 || len(a.Patterns) != 2 {
		t.Fatalf("patterns: %+v", a)
	}
	if a.CoversUpdates {
		t.Fatal("these patterns do not cover -updates")
	}
	if len(a.Risky) != 1 || !strings.Contains(a.Risky[0], "Docker") {
		t.Fatalf("risky: %v", a.Risky)
	}
	if !patternAllows("Ubuntu:26.04/resolute-security", a.Patterns) || patternAllows("Ubuntu:resolute-updates", a.Patterns) {
		t.Fatal("pattern match")
	}
	pkgs := []Package{
		{Name: "openssl", Origin: "resolute-security"},
		{Name: "docker-ce", Origin: "resolute"},
		{Name: "vim", Origin: "resolute-updates"},
	}
	sim := "Inst openssl [1] (2 Ubuntu:resolute-security [amd64])\n" +
		"Inst docker-ce [1] (2 Docker:resolute [amd64])\n" +
		"Inst vim [1] (2 Ubuntu:resolute-updates [amd64])\n"
	markHostSkip(pkgs, sim, a)
	if pkgs[0].HostSkip || pkgs[1].HostSkip || !pkgs[2].HostSkip {
		t.Fatalf("skip: %+v", pkgs)
	}
}

func TestEmptyAllowedOriginsStillLabels(t *testing.T) {
	files := map[string]string{
		"20auto-upgrades":       `APT::Periodic::Unattended-Upgrade "1";`,
		"50unattended-upgrades": "Unattended-Upgrade::Allowed-Origins {\n};\n",
	}
	a := parseHostAuto(files, "Ubuntu", "resolute")
	if !a.OriginsKnown || len(a.Origins) != 0 {
		t.Fatalf("empty block is known: %+v", a)
	}
	pkgs := []Package{{Name: "openssl", Origin: "resolute-security"}}
	markHostSkip(pkgs, "Inst openssl [1] (2 Ubuntu:resolute-security [amd64])\n", a)
	if !pkgs[0].HostSkip {
		t.Fatal("an empty allow list installs nothing")
	}
}

func TestPickRebootSince(t *testing.T) {
	if got := pickRebootSince(500, 7, 100, 7); got != 100 {
		t.Fatalf("same file keeps the first sighting, got %d", got)
	}
	if got := pickRebootSince(500, 9, 100, 7); got != 500 {
		t.Fatalf("new inode starts over, got %d", got)
	}
	if got := pickRebootSince(500, 7, 0, 0); got != 500 {
		t.Fatalf("first sighting uses the file time, got %d", got)
	}
	if got := pickRebootSince(80, 7, 100, 7); got != 80 {
		t.Fatalf("stored time after the file is a new cycle, got %d", got)
	}
}
