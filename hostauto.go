package main

// What the host's own unattended-upgrades will install. Read-only: this app
// never rewrites /etc/apt. The Settings switch "include phased updates" only
// changes apt commands this app runs.

import (
	"fmt"
	"os"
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
	Patterns      []string `json:"patterns"`      // Origins-Pattern lines, expanded
	OriginsKnown  bool     `json:"origins_known"` // false: allow list was not read, do not label packages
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
	auto := HostAuto{Origins: []string{}, Patterns: []string{}, Risky: []string{}, Codename: codename}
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
		auto.OriginsKnown = true
		for _, it := range items {
			auto.Origins = append(auto.Origins, expandOrigin(it, distroID, codename))
		}
	}
	if items, ok := lastBlock(text, "Unattended-Upgrade::Origins-Pattern"); ok {
		auto.Present = true
		parsed := 0
		for _, it := range items {
			exp := expandOrigin(it, distroID, codename)
			if _, ok := compileOriginPat(exp); !ok {
				continue
			}
			auto.Patterns = append(auto.Patterns, exp)
			parsed++
		}
		if parsed > 0 {
			auto.OriginsKnown = true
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
	auto.CoversUpdates = coversUpdates(auto.Origins) || patternsCoverUpdates(auto.Patterns)
	auto.Risky = riskyOrigins(auto.Origins)
	for _, raw := range auto.Patterns {
		p, ok := compileOriginPat(raw)
		if ok && patternIsRisky(p) {
			auto.Risky = append(auto.Risky, raw)
		}
	}
	if auto.Risky == nil {
		auto.Risky = []string{}
	}
	return auto
}

func expandOrigin(s, id, codename string) string {
	s = strings.ReplaceAll(s, "${distro_id}", id)
	s = strings.ReplaceAll(s, "${distro_codename}", codename)
	return s
}

func stripAptComments(s string) string {
	var b strings.Builder
	inBlock := false
	for _, line := range strings.Split(s, "\n") {
		var out strings.Builder
		for i := 0; i < len(line); {
			if inBlock {
				if j := strings.Index(line[i:], "*/"); j >= 0 {
					inBlock = false
					i += j + 2
					continue
				}
				break
			}
			if strings.HasPrefix(line[i:], "/*") {
				inBlock = true
				i += 2
				continue
			}
			if strings.HasPrefix(line[i:], "//") {
				break
			}
			out.WriteByte(line[i])
			i++
		}
		t := strings.TrimSpace(out.String())
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		b.WriteString(out.String())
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

// originPat is one Origins-Pattern entry. Unattended-upgrades matches each
// key as a Python regex. Keys we cannot see on an apt line (label, site) are
// ignored, so a match here can only fail open.
type originPat struct {
	originRe   *regexp.Regexp
	archiveRe  *regexp.Regexp
	originRaw  string
	archiveRaw string
}

func compileOriginPat(s string) (originPat, bool) {
	var p originPat
	got := false
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		re, err := regexp.Compile(`(?i)\A(?:` + v + `)\z`)
		if err != nil {
			return originPat{}, false
		}
		switch k {
		case "origin", "o":
			p.originRe, p.originRaw, got = re, v, true
		case "archive", "a":
			p.archiveRe, p.archiveRaw, got = re, v, true
		case "codename", "n":
			if p.archiveRaw == "" {
				p.archiveRe, p.archiveRaw, got = re, v, true
			}
		}
	}
	if !got {
		return originPat{}, false
	}
	return p, true
}

func patternAllows(have string, patterns []string) bool {
	ho, ha, ok := splitOrigin(have)
	if !ok {
		return false
	}
	if i := strings.LastIndex(ha, "/"); i >= 0 {
		ha = ha[i+1:]
	}
	for _, raw := range patterns {
		p, ok := compileOriginPat(raw)
		if !ok {
			continue
		}
		if p.originRe != nil && !p.originRe.MatchString(ho) {
			continue
		}
		if p.archiveRe != nil && !p.archiveRe.MatchString(ha) {
			continue
		}
		return true
	}
	return false
}

func patternsCoverUpdates(patterns []string) bool {
	for _, raw := range patterns {
		p, ok := compileOriginPat(raw)
		if ok && (p.archiveRaw == "" || strings.Contains(strings.ToLower(p.archiveRaw), "updates")) {
			return true
		}
	}
	return false
}

func patternIsRisky(p originPat) bool {
	if p.archiveRaw == "" || strings.Contains(strings.ToLower(p.archiveRaw), "updates") {
		return true
	}
	o := strings.ToLower(p.originRaw)
	return o != "" && o != "ubuntu" && o != "ubuntuesm" && o != "ubuntuesmapps"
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

var instLineRe = regexp.MustCompile(`^Inst\s+(\S+)\s+\[[^\]]*\]\s+\(([^\[]*)\[`) // more [..] follow for libc6 + libc6:i386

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
	known := auto.OriginsKnown || len(auto.Origins) > 0 || len(auto.Patterns) > 0
	got := parseInstOrigins(sim)
	for i := range pkgs {
		if !auto.Enabled {
			pkgs[i].HostSkip = true
			continue
		}
		if !known {
			continue
		}
		if oa, ok := got[pkgs[i].Name]; ok {
			pkgs[i].HostSkip = !originAllowed(oa, auto.Origins) && !patternAllows(oa, auto.Patterns)
			continue
		}
		if restartsDocker(bareName(pkgs[i].Name)) {
			pkgs[i].HostSkip = true
			continue
		}
		suite := strings.ToLower(pkgs[i].Origin)
		if strings.Contains(suite, "security") {
			pkgs[i].HostSkip = !securityAllowed(auto)
			continue
		}
		if strings.Contains(suite, "-updates") && !auto.CoversUpdates {
			pkgs[i].HostSkip = true
		}
	}
}

func securityAllowed(auto HostAuto) bool {
	if hasSecurityOrigin(auto.Origins) {
		return true
	}
	for _, raw := range auto.Patterns {
		p, ok := compileOriginPat(raw)
		if !ok {
			continue
		}
		if strings.Contains(strings.ToLower(p.archiveRaw), "security") || p.archiveRaw == "" {
			return true
		}
	}
	return false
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

// rebootSinceUnix is the first moment this reboot request started, not the
// last time a package touched the flag. The inode tells a new file (after a
// reboot, /var/run is empty) apart from a later touch of the same file.
func rebootSinceUnix() int64 {
	mtime, inode, ok := rebootFileStat()
	if !ok {
		clearRebootSince()
		return 0
	}
	stored, storedInode := readRebootSince()
	if up := readUptimeSecs(); up >= 0 && stored < time.Now().Unix()-up {
		stored = 0 // from before the last boot: tmpfs hands out the same inodes again
	}
	since := pickRebootSince(mtime, inode, stored, storedInode)
	if since != stored || inode != storedInode {
		writeRebootSince(since, inode)
	}
	return since
}

func clearRebootSince() { _ = os.Remove("data/reboot-since") }

func rebootFileStat() (int64, uint64, bool) {
	out := strings.TrimSpace(runOutput([]string{"stat", "-c", "%Y %i", "/var/run/reboot-required"}))
	var mtime, inode uint64
	if _, err := fmt.Sscanf(out, "%d %d", &mtime, &inode); err != nil || mtime == 0 {
		return 0, 0, false
	}
	return int64(mtime), inode, true
}

func pickRebootSince(mtime int64, inode uint64, storedSince int64, storedInode uint64) int64 {
	if mtime <= 0 {
		return 0
	}
	if storedSince > 0 && storedInode == inode && storedSince <= mtime {
		return storedSince
	}
	return mtime
}

func readRebootSince() (int64, uint64) {
	b, err := os.ReadFile("data/reboot-since")
	if err != nil {
		return 0, 0
	}
	var since, inode uint64
	fmt.Sscanf(string(b), "%d %d", &since, &inode)
	return int64(since), inode
}

func writeRebootSince(since int64, inode uint64) {
	_ = saveFile("data/reboot-since", func() ([]byte, error) {
		return []byte(fmt.Sprintf("%d %d\n", since, inode)), nil
	})
}
