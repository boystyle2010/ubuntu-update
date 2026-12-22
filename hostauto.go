package main

// What the host's own unattended-upgrades will install. Read-only: this app
// never rewrites /etc/apt. The Settings switch "include phased updates" only
// changes apt commands this app runs.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// HostAuto is the host's unattended-upgrades setup, for display.
type HostAuto struct {
	Present       bool     `json:"present"`
	Enabled       bool     `json:"enabled"`
	Lists         bool     `json:"lists"`
	Origins       []string `json:"origins"`
	CoversUpdates bool     `json:"covers_updates"`
	Blacklist     int      `json:"blacklist"`
	LastUnix      int64    `json:"last_unix"`
	Codename      string   `json:"codename"`
	AutoReboot    bool     `json:"auto_reboot"`
	RebootTime    string   `json:"reboot_time"`
	Risky         []string `json:"risky"` // origins that skip Ubuntu phasing, or are not Ubuntu
}

func collectHostAuto() HostAuto {
	id, code := distroFacts()
	files := map[string]string{}
	for _, name := range strings.Fields(runOutput([]string{"sh", "-c", "ls -1 /etc/apt/apt.conf.d 2>/dev/null"})) {
		if name == "" || strings.Contains(name, "/") {
			continue
		}
		body := runOutput([]string{"cat", "/etc/apt/apt.conf.d/" + name})
		if body != "" {
			files[name] = body
		}
	}
	auto := parseHostAuto(files, id, code)
	auto.LastUnix = parseUULogTime(runOutput([]string{"tail", "-n", "40", "/var/log/unattended-upgrades/unattended-upgrades.log"}))
	return auto
}

func distroFacts() (id, codename string) {
	id = "Ubuntu"
	for _, line := range strings.Split(runOutput([]string{"cat", "/etc/os-release"}), "\n") {
		if strings.HasPrefix(line, "ID=") {
			v := strings.Trim(strings.TrimPrefix(line, "ID="), `"`)
			if v != "" {
				id = strings.ToUpper(v[:1]) + v[1:]
			}
		}
		if strings.HasPrefix(line, "VERSION_CODENAME=") {
			codename = strings.Trim(strings.TrimPrefix(line, "VERSION_CODENAME="), `"`)
		}
	}
	return id, codename
}

func parseHostAuto(files map[string]string, distroID, codename string) HostAuto {
	auto := HostAuto{Origins: []string{}, Risky: []string{}, Codename: codename}
	if len(files) == 0 {
		return auto
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var text string
	for _, n := range names {
		text += stripAptComments(files[n]) + "\n"
	}
	if v, ok := lastQuoted(text, "APT::Periodic::Unattended-Upgrade"); ok {
		auto.Present = true
		auto.Enabled = v == "1"
	}
	if v, ok := lastQuoted(text, "APT::Periodic::Update-Package-Lists"); ok {
		auto.Present = true
		auto.Lists = v == "1"
	}
	if items, ok := lastBlock(text, "Unattended-Upgrade::Allowed-Origins"); ok {
		auto.Present = true
		for _, it := range items {
			auto.Origins = append(auto.Origins, expandOrigin(it, distroID, codename))
		}
	}
	if items, ok := lastBlock(text, "Unattended-Upgrade::Package-Blacklist"); ok {
		auto.Present = true
		auto.Blacklist = len(items)
	}
	if v, ok := lastQuoted(text, "Unattended-Upgrade::Automatic-Reboot"); ok {
		auto.Present = true
		auto.AutoReboot = strings.EqualFold(v, "true")
	}
	if v, ok := lastQuoted(text, "Unattended-Upgrade::Automatic-Reboot-Time"); ok {
		auto.RebootTime = v
	}
	auto.CoversUpdates = coversUpdates(auto.Origins)
	auto.Risky = riskyOrigins(auto.Origins)
	return auto
}

func expandOrigin(s, id, codename string) string {
	s = strings.ReplaceAll(s, "${distro_id}", id)
	s = strings.ReplaceAll(s, "${distro_codename}", codename)
	return s
}

func stripAptComments(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") {
			continue
		}
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func lastQuoted(text, key string) (string, bool) {
	re := regexp.MustCompile(regexp.QuoteMeta(key) + `\s+"([^"]*)"`)
	all := re.FindAllStringSubmatch(text, -1)
	if len(all) == 0 {
		return "", false
	}
	return all[len(all)-1][1], true
}

// lastBlock returns the items of the last `key { "a"; "b"; };` in text.
func lastBlock(text, key string) ([]string, bool) {
	var items []string
	found := false
	in := false
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if !in {
			if strings.HasPrefix(t, key) && strings.Contains(t, "{") {
				in = true
				found = true
				items = nil
				after := t[strings.Index(t, "{")+1:]
				if v, ok := quotedItem(after); ok {
					items = append(items, v)
				}
				if strings.Contains(after, "}") {
					in = false
				}
			}
			continue
		}
		if strings.HasPrefix(t, "}") {
			in = false
			continue
		}
		if v, ok := quotedItem(t); ok {
			items = append(items, v)
		}
	}
	return items, found
}

func quotedItem(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 2 || (s[0] != '"' && s[0] != '\'') {
		return "", false
	}
	end := strings.IndexByte(s[1:], s[0])
	if end < 0 {
		return "", false
	}
	return s[1 : 1+end], true
}

func coversUpdates(origins []string) bool {
	for _, o := range origins {
		_, archive, ok := splitOrigin(o)
		if ok && strings.HasSuffix(strings.ToLower(archive), "-updates") {
			return true
		}
	}
	return false
}

// riskyOrigins are pockets the host may install earlier than this app would:
// the regular updates pocket (unattended-upgrades does not apply phasing) and
// any origin that is not Ubuntu or ESM.
func riskyOrigins(origins []string) []string {
	var out []string
	for _, o := range origins {
		origin, archive, ok := splitOrigin(o)
		if !ok {
			continue
		}
		lowO := strings.ToLower(origin)
		third := lowO != "ubuntu" && lowO != "ubuntuesm" && lowO != "ubuntuesmapps"
		if third || strings.HasSuffix(strings.ToLower(archive), "-updates") {
			out = append(out, o)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// rebootIsStale is true once a reboot has been waiting at least 7 days.
func rebootIsStale(required bool, since, now int64) bool {
	return required && since > 0 && now-since >= 7*24*3600
}

func splitOrigin(s string) (origin, archive string, ok bool) {
	i := strings.IndexByte(s, ':')
	if i <= 0 || i == len(s)-1 {
		return "", "", false
	}
	return s[:i], s[i+1:], true
}

// originAllowed reports whether an apt "Origin:archive" token is in the host
// allow list. Apt sometimes prints "Ubuntu:26.04/resolute-security".
func originAllowed(have string, allowed []string) bool {
	ho, ha, ok := splitOrigin(have)
	if !ok {
		return false
	}
	if i := strings.LastIndex(ha, "/"); i >= 0 {
		ha = ha[i+1:]
	}
	for _, a := range allowed {
		ao, aa, ok := splitOrigin(a)
		if ok && strings.EqualFold(ho, ao) && strings.EqualFold(ha, aa) {
			return true
		}
	}
	return false
}

var instLineRe = regexp.MustCompile(`^Inst\s+(\S+)\s+\[[^\]]*\]\s+\((.*)\[`)

func parseInstOrigins(sim string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(sim, "\n") {
		m := instLineRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		fields := strings.Fields(strings.TrimSpace(m[2]))
		if len(fields) == 0 {
			continue
		}
		out[m[1]] = fields[len(fields)-1]
	}
	return out
}

// markHostSkip sets HostSkip when unattended-upgrades will not install the
// package. Unknown cases stay unmarked rather than showing a wrong badge.
func markHostSkip(pkgs []Package, sim string, auto HostAuto) {
	if !auto.Present {
		return
	}
	got := parseInstOrigins(sim)
	for i := range pkgs {
		if !auto.Enabled {
			pkgs[i].HostSkip = true
			continue
		}
		if oa, ok := got[pkgs[i].Name]; ok {
			pkgs[i].HostSkip = !originAllowed(oa, auto.Origins)
			continue
		}
		if restartsDocker(pkgs[i].Name) {
			pkgs[i].HostSkip = true
			continue
		}
		suite := strings.ToLower(pkgs[i].Origin)
		if strings.Contains(suite, "security") {
			pkgs[i].HostSkip = !hasSecurityOrigin(auto.Origins)
			continue
		}
		if strings.Contains(suite, "-updates") && !auto.CoversUpdates {
			pkgs[i].HostSkip = true
		}
	}
}

func hasSecurityOrigin(origins []string) bool {
	for _, o := range origins {
		if strings.Contains(strings.ToLower(o), "security") {
			return true
		}
	}
	return false
}

var uuLogTimeRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})`)

func parseUULogTime(tail string) int64 {
	var last int64
	for _, line := range strings.Split(tail, "\n") {
		m := uuLogTimeRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", m[1], time.Local)
		if err == nil && t.Unix() > last {
			last = t.Unix()
		}
	}
	return last
}

func rebootSinceUnix() int64 {
	var n int64
	fmt.Sscanf(strings.TrimSpace(runOutput([]string{"stat", "-c", "%Y", "/var/run/reboot-required"})), "%d", &n)
	return n
}
