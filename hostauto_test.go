package main

import "testing"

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
