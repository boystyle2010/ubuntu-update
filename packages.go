package main

// Installed packages ("All packages" list) and per-package changelogs (plan
// v0.6.0 item 5: shown in the confirm dialog before an update).

import (
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type InstalledPkg struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Size    int64  `json:"size"` // KiB (dpkg Installed-Size)
	Section string `json:"section,omitempty"`
	Summary string `json:"summary,omitempty"`
	Arch    string `json:"arch,omitempty"`
	Auto    bool   `json:"auto,omitempty"` // installed as a dependency
}

var (
	instMu    sync.Mutex
	instCache []InstalledPkg
	instAt    time.Time
)

func parseDpkgQuery(out, native string) []InstalledPkg {
	pkgs := []InstalledPkg{}
	at := map[string]int{} // bare name -> index in pkgs
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 7 || !strings.HasPrefix(f[2], "ii") {
			continue
		}
		size, _ := strconv.ParseInt(strings.TrimSpace(f[3]), 10, 64)
		p := InstalledPkg{Name: f[0], Version: f[1], Size: size, Section: f[4], Arch: f[5], Summary: f[6]}
		if len(p.Summary) > 160 {
			p.Summary = p.Summary[:160]
		}
		// The same package for two architectures (multiarch) is listed once. One
		// installed only for another architecture is named as apt needs it.
		other := native != "" && p.Arch != native && p.Arch != "all"
		if other {
			p.Name += ":" + p.Arch
		}
		if i, ok := at[f[0]]; ok {
			if !other {
				pkgs[i] = p
			}
			continue
		}
		at[f[0]] = len(pkgs)
		pkgs = append(pkgs, p)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Name < pkgs[j].Name })
	return pkgs
}

func installedPackages(force bool) []InstalledPkg {
	instMu.Lock()
	defer instMu.Unlock()
	// A forced refresh is limited too: a read-only API token can ask for it.
	keep := 2 * time.Minute
	if force {
		keep = 10 * time.Second
	}
	if instCache != nil && time.Since(instAt) < keep {
		return instCache
	}
	out := runOutput([]string{"dpkg-query", "-W", "-f=${Package}\t${Version}\t${db:Status-Abbrev}\t${Installed-Size}\t${Section}\t${Architecture}\t${binary:Summary}\n"})
	pkgs := parseDpkgQuery(out, hostArch())
	auto := map[string]bool{}
	for _, n := range strings.Split(runOutput([]string{"apt-mark", "showauto"}), "\n") {
		auto[strings.SplitN(strings.TrimSpace(n), ":", 2)[0]] = true
	}
	for i := range pkgs {
		pkgs[i].Auto = auto[bareName(pkgs[i].Name)]
	}
	instCache, instAt = pkgs, time.Now()
	return pkgs
}

func dropInstalledCache() {
	instMu.Lock()
	instAt = time.Time{}
	instMu.Unlock()
}

func handleInstalled(w http.ResponseWriter, r *http.Request) {
	pkgs := installedPackages(r.URL.Query().Get("refresh") == "1")
	var total int64
	for _, p := range pkgs {
		total += p.Size
	}
	writeJSON(w, map[string]any{"ok": true, "packages": pkgs, "count": len(pkgs), "total_kib": total})
}

// ---------- changelog ----------

var (
	clHeadRe = regexp.MustCompile(`^([a-z0-9][a-z0-9.+\-]*) \(([^)]+)\) ([^;]*);`)
	cveRe    = regexp.MustCompile(`CVE-\d{4}-\d{4,7}`)
	usnRe    = regexp.MustCompile(`(?i)\bUSN-\d{3,5}-\d{1,2}\b`)
)

type ChangelogEntry struct {
	Version string   `json:"version"`
	Dist    string   `json:"dist"`
	Date    string   `json:"date,omitempty"`
	Lines   []string `json:"lines"`
}

// parseChangelog keeps the entries newer than the installed version (at most 15).
func parseChangelog(text, installed string) ([]ChangelogEntry, []string) {
	var out []ChangelogEntry
	var cur *ChangelogEntry
	cves := []string{}
	seenCVE := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if m := clHeadRe.FindStringSubmatch(line); m != nil {
			if installed != "" && m[2] == installed {
				break
			}
			if len(out) >= 15 {
				break
			}
			out = append(out, ChangelogEntry{Version: m[2], Dist: strings.TrimSpace(m[3]), Lines: []string{}})
			cur = &out[len(out)-1]
			continue
		}
		if cur == nil {
			continue
		}
		t := strings.TrimRight(line, " \t")
		if strings.HasPrefix(t, " -- ") {
			if i := strings.LastIndex(t, ">"); i > 0 {
				cur.Date = strings.TrimSpace(t[i+1:])
			}
			continue
		}
		if strings.TrimSpace(t) == "" || len(cur.Lines) >= 40 {
			continue
		}
		if len(t) > 300 {
			t = t[:300]
		}
		cur.Lines = append(cur.Lines, strings.TrimPrefix(t, "  "))
		for _, c := range append(cveRe.FindAllString(t, -1), usnRe.FindAllString(t, -1)...) {
			c = strings.ToUpper(c)
			if !seenCVE[c] && len(cves) < 40 {
				seenCVE[c] = true
				cves = append(cves, c)
			}
		}
	}
	if out == nil {
		out = []ChangelogEntry{}
	}
	return out, cves
}

var (
	clMu    sync.Mutex
	clCache = map[string]map[string]any{} // pkg|new version -> answer
	clSlots = make(chan struct{}, 3)
)

// handleChangelog: GET /api/changelog/<pkg> — entries between the installed and the new version.
func handleChangelog(w http.ResponseWriter, r *http.Request) {
	pkg := strings.TrimPrefix(r.URL.Path, "/api/changelog/")
	if !pkgRe.MatchString(pkg) {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "invalid_package"})
		return
	}
	mu.Lock()
	var p Package
	for _, x := range state.Packages {
		if x.Name == pkg {
			p = x
		}
	}
	mu.Unlock()
	key := pkg + "|" + p.New
	clMu.Lock()
	if v, ok := clCache[key]; ok {
		clMu.Unlock()
		writeJSON(w, v)
		return
	}
	clMu.Unlock()

	target := pkg
	if p.New != "" {
		target = pkg + "=" + p.New
	}
	select { // each one is a download on the host
	case clSlots <- struct{}{}:
		defer func() { <-clSlots }()
	case <-r.Context().Done():
		return
	}
	// head: apt prints the whole history, which can be many megabytes.
	raw, _ := outputFor(25*time.Second, []string{"sh", "-c", `LC_ALL=C apt-get changelog -qq -- "$1" | head -c 2097152`, "sh", target})
	entries, cves := parseChangelog(string(raw), p.Current)
	if len(raw) == 0 {
		w.WriteHeader(http.StatusBadGateway)
		writeJSON(w, map[string]any{"ok": false, "error": "changelog_unavailable"})
		return
	}
	out := map[string]any{"ok": true, "package": pkg, "current": p.Current, "new": p.New, "security": p.Security, "entries": entries, "cves": cves}
	clMu.Lock()
	if len(clCache) > 200 {
		clCache = map[string]map[string]any{}
	}
	clCache[key] = out
	clMu.Unlock()
	writeJSON(w, out)
}
