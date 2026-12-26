package main

// Host extras that are not apt upgrades:
//   - services needrestart says should be restarted (no full reboot)
//   - pending snap refreshes
//   - Ubuntu Pro service status (esm-infra, esm-apps, livepatch)
//   - an optional snapshot before an upgrade (timeshift / btrfs / zfs)

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

type SnapPending struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Rev       string `json:"rev"`
	Publisher string `json:"publisher,omitempty"`
}

type ProSvc struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"` // pro's own warning text, never a secret
}

type ProStatus struct {
	Installed bool     `json:"installed"`
	Attached  bool     `json:"attached"`
	Services  []ProSvc `json:"services"`
}

var (
	unitRe     = regexp.MustCompile(`^[a-zA-Z0-9:_@.-]{1,128}$`)
	zfsNameRe  = regexp.MustCompile(`^[A-Za-z0-9_.:/-]{1,200}$`)
	snapPathRe = regexp.MustCompile(`^/[A-Za-z0-9._+/-]{1,180}$`)
)

func parseNeedrestart(out string) (installed bool, units []string) {
	units = []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "NEEDRESTART-VER:") {
			installed = true
			continue
		}
		const p = "NEEDRESTART-SVC:"
		if !strings.HasPrefix(line, p) {
			continue
		}
		u := strings.TrimSpace(line[len(p):])
		if !unitRe.MatchString(u) || seen[u] {
			continue
		}
		seen[u] = true
		installed = true
		units = append(units, u)
	}
	return installed, units
}

func parseSnapRefreshList(out string) []SnapPending {
	var res []SnapPending
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.EqualFold(f[0], "Name") || strings.EqualFold(f[0], "All") {
			continue
		}
		if !snapNameRe.MatchString(f[0]) || !snapRevRe.MatchString(f[2]) {
			continue
		}
		p := SnapPending{Name: f[0], Version: f[1], Rev: f[2]}
		if len(f) >= 5 {
			p.Publisher = strings.TrimRight(f[4], "*")
		}
		res = append(res, p)
	}
	if res == nil {
		res = []SnapPending{}
	}
	return res
}

func parseProStatus(raw string) ProStatus {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "{") {
		return ProStatus{Services: []ProSvc{}}
	}
	var pro struct {
		Attached bool              `json:"attached"`
		Services []json.RawMessage `json:"services"`
	}
	if json.Unmarshal([]byte(raw), &pro) != nil {
		return ProStatus{Services: []ProSvc{}}
	}
	want := map[string]bool{"esm-infra": true, "esm-apps": true, "livepatch": true}
	out := ProStatus{Installed: true, Attached: pro.Attached, Services: []ProSvc{}}
	for _, rawSvc := range pro.Services {
		var s struct {
			Name     string          `json:"name"`
			Status   string          `json:"status"`
			Details  string          `json:"status_details"`
			DetailsH string          `json:"status-details"`
			DetailsC string          `json:"statusDetails"`
			Override string          `json:"description_override"`
			Warning  json.RawMessage `json:"warning"`
		}
		if json.Unmarshal(rawSvc, &s) != nil || !want[s.Name] {
			continue
		}
		st := s.Status
		if st == "" {
			st = "disabled"
		}
		svc := ProSvc{Name: s.Name, Status: st}
		if st == "warning" {
			best := ""
			for _, c := range []string{warningText(s.Warning), s.Override, s.Details, s.DetailsH, s.DetailsC} {
				c = cleanProDetail(c)
				if len([]rune(c)) > len([]rune(best)) {
					best = c
				}
			}
			svc.Detail = best
		}
		out.Services = append(out.Services, svc)
	}
	return out
}

func warningText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &o) == nil {
		if o.Message != "" {
			return o.Message
		}
		switch o.Code {
		case "livepatch-kernel-not-supported", "livepatch-kernel-unsupported":
			return "Current kernel is not covered by livepatch."
		}
	}
	return ""
}

// cleanProDetail keeps a short status sentence. Anything that looks like a
// token or a machine key is dropped rather than shown in the UI.
func cleanProDetail(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" || lpSecretRe.MatchString(s) || lpBlobRe.MatchString(s) {
		return ""
	}
	r := []rune(s)
	if len(r) > 180 {
		return string(r[:180]) + "…"
	}
	return s
}

func proStatusRaw() string {
	return runOutput([]string{"sh", "-c", "PATH=$PATH:/snap/bin; command -v pro >/dev/null 2>&1 && pro status --format json 2>/dev/null || true"})
}

func livepatchRaw() string {
	// Humane text has the sentences. JSON has the codes. A non-zero exit
	// (kernel not covered) still prints both; `|| true` keeps them.
	return runOutput([]string{"sh", "-c", `PATH=$PATH:/snap/bin
command -v canonical-livepatch >/dev/null 2>&1 || exit 0
canonical-livepatch status --format humane 2>&1 | head -c 4000 || true
printf '\n---UU-JSON---\n'
canonical-livepatch status --format json 2>&1 | head -c 12000 || true`})
}

func collectNeedrestart() (bool, []string) {
	out, _ := outputFor(25*time.Second, []string{"sh", "-c", "command -v needrestart >/dev/null 2>&1 && needrestart -b -r l || true"})
	return parseNeedrestart(string(out))
}

func collectSnaps() []SnapPending {
	out, _ := outputFor(20*time.Second, []string{"sh", "-c", "PATH=$PATH:/snap/bin; command -v snap >/dev/null 2>&1 && snap refresh --list || true"})
	return parseSnapRefreshList(string(out))
}

// finishSideJob runs cmd on the host (systemd-run when possible) and clears
// the upgrade flag startUpgrade already set.
func finishSideJob(kind, history string, cmd []string) {
	aptMu.Lock()
	rc := runHostSurviving(sideTimeout, cmd, strings.Join(cmd, " "))
	aptMu.Unlock()
	recordSideJob(kind, history, rc)
}

// recordSideJob records how a side job ended, also one that was reattached.
// Without a result the panel showed "failed" for a job that had worked.
func recordSideJob(kind, history string, rc int) {
	outcome := ""
	if rc == 0 && kind == "livepatch_refresh" {
		outcome = classifyRefreshOutput(recentLogText())
	}

	mu.Lock()
	if p := state.Progress; p != nil {
		p.Active = false
		p.FinishedAt = time.Now().Unix()
		if rc == 0 {
			p.Stage, p.Percent = "done", 100
			p.Result = &UpgradeResult{OK: true, Failed: []string{}, Outcome: outcome}
		} else {
			p.Stage = "failed"
			p.Result = &UpgradeResult{OK: false, ErrorCode: failureCode(rc, ""), Failed: []string{}}
		}
	}
	state.Updating = false
	state.UpdatingPkg = ""
	mu.Unlock()
	code := "ok"
	if rc != 0 {
		code = "failed"
	}
	addHistory(kind, history, code, nil)
	saveState()
	background(getSystemInfo)
}

func handleSnapRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if rejectIfDefaultPassword(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var in struct {
		Name string `json:"name"`
	}
	if r.ContentLength > 0 {
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
			return
		}
	}
	name := strings.TrimSpace(in.Name)
	cmd := []string{"env", "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin", "snap", "refresh"}
	label := "all snaps"
	if name != "" {
		if !snapNameRe.MatchString(name) {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"ok": false, "error": "invalid_package"})
			return
		}
		cmd = append(cmd, name)
		label = name
	}
	if !startUpgrade("snaps", label, 1) {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": "busy"})
		return
	}
	markSideRunning()
	audit(sessionUser(r), "snap_refresh", label, clientIP(r))
	background(func() { finishSideJob("snap_refresh", label, cmd) })
	writeJSON(w, map[string]any{"ok": true})
}

func handleRestartServices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if rejectIfDefaultPassword(w) {
		return
	}
	_, units := collectNeedrestart()
	if len(units) == 0 {
		writeJSON(w, map[string]any{"ok": true, "restarted": 0})
		return
	}
	if !startUpgrade("services", "services", len(units)) {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": "busy"})
		return
	}
	markServiceRestart(units)
	cmd := append([]string{"systemctl", "restart", "--"}, units...)
	audit(sessionUser(r), "restart_services", fmt.Sprintf("%d", len(units)), clientIP(r))
	background(func() { finishSideJob("restart_services", fmt.Sprintf("%d", len(units)), cmd) })
	writeJSON(w, map[string]any{"ok": true, "restarted": len(units)})
}

// markSideRunning moves a snap job off the "prepare" step. There is
// no apt status pipe for these commands.
func markSideRunning() {
	mu.Lock()
	if p := state.Progress; p != nil {
		p.Stage = "install"
		if p.Percent < 35 {
			p.Percent = 35
		}
	}
	mu.Unlock()
}

// markServiceRestart records the units systemctl is about to restart.
// The panel lists those services. It does not pretend to download or install.
func markServiceRestart(units []string) {
	mu.Lock()
	defer mu.Unlock()
	if p := state.Progress; p != nil {
		p.Units = append([]string(nil), units...)
		p.Stage = "restart"
		p.Total = len(units)
		p.Count = len(units)
		if p.Percent < 40 {
			p.Percent = 40
		}
	}
}

// ---------- snapshot before an upgrade ----------

func validSnapTarget(p string) bool {
	if strings.Contains(p, "..") || strings.Contains(p, "//") {
		return false
	}
	return snapPathRe.MatchString(p)
}

func normalizeSnapshot(s *Snapshot) {
	switch s.Method {
	case "timeshift", "btrfs", "zfs", "auto":
	default:
		s.Method = "auto"
	}
	s.Keep = min(max(s.Keep, 0), 50)
	s.Target = strings.TrimSpace(s.Target)
	if s.Target != "" && !validSnapTarget(s.Target) {
		s.Target = ""
	}
}

func detectSnapshotMethod() string {
	if runOutput([]string{"sh", "-c", "command -v timeshift >/dev/null && echo yes"}) == "yes" {
		return "timeshift"
	}
	switch runOutput([]string{"findmnt", "-n", "-o", "FSTYPE", "/"}) {
	case "btrfs":
		return "btrfs"
	case "zfs":
		return "zfs"
	}
	return ""
}

var lastStamp string // guarded by aptMu, which every update holds

// snapshotStamp names a snapshot by its time. Two in one second would get the
// same name; the second would fail and stop its update, so it waits instead.
func snapshotStamp() string {
	for {
		ts := time.Now().Format("20060102-150405")
		if ts != lastStamp {
			lastStamp = ts
			return ts
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// createSnapshot runs the configured pre-upgrade snapshot.
// A disabled setting is a no-op. A failure is returned so the upgrade does not
// continue without the snapshot the user asked for.
func createSnapshot() error {
	mu.Lock()
	s := state.Settings.Snapshot
	mu.Unlock()
	if !s.Enabled {
		return nil
	}
	method := s.Method
	if method == "" || method == "auto" {
		method = detectSnapshotMethod()
	}
	ts := snapshotStamp()
	var cmd []string
	zfsRoot := ""
	switch method {
	case "timeshift":
		if runOutput([]string{"sh", "-c", "command -v timeshift >/dev/null && echo yes"}) != "yes" {
			return fmt.Errorf("timeshift is not installed")
		}
		cmd = []string{"timeshift", "--create", "--scripted", "--comments", "ubuntu-update", "--tags", "D"}
	case "btrfs":
		if !validSnapTarget(s.Target) {
			return fmt.Errorf("set a btrfs snapshot directory in Settings")
		}
		dest := strings.TrimRight(s.Target, "/") + "/uu-" + ts
		cmd = []string{"btrfs", "subvolume", "snapshot", "-r", "/", dest}
	case "zfs":
		src := runOutput([]string{"findmnt", "-n", "-o", "SOURCE", "/"})
		if i := strings.IndexByte(src, ' '); i >= 0 {
			src = src[:i]
		}
		src = strings.TrimSpace(src)
		if !zfsNameRe.MatchString(src) || strings.Contains(src, "@") {
			return fmt.Errorf("could not find the zfs dataset for /")
		}
		zfsRoot = src
		cmd = []string{"zfs", "snapshot", src + "@uu-" + ts}
	default:
		return fmt.Errorf("no snapshot tool found (timeshift, btrfs or zfs)")
	}
	addLog("Creating a snapshot before the update (" + method + ")...")
	if rc := runHostSurviving(jobTimeout, cmd, strings.Join(cmd, " ")); rc != 0 {
		return fmt.Errorf("%s snapshot failed (exit %d)", method, rc)
	}
	addLog("Snapshot created.")
	pruneSnapshots(method, strings.TrimRight(s.Target, "/"), zfsRoot, "uu-"+ts, s.Keep)
	return nil
}

var ownSnapRe = regexp.MustCompile(`^uu-[0-9]{8}-[0-9]{6}$`)

// oldSnapshots picks what to delete: this app's own snapshots beyond the newest
// keep, never the one just made (the clock may have been set back).
func oldSnapshots(names []string, latest string, keep int) []string {
	var own []string
	for _, n := range names {
		if n = strings.TrimSpace(n); ownSnapRe.MatchString(n) && n != latest {
			own = append(own, n)
		}
	}
	if keep <= 0 || len(own) < keep {
		return nil
	}
	slices.Sort(own) // the name is the time
	return own[:len(own)-(keep-1)]
}

// pruneSnapshots deletes old btrfs / zfs snapshots of this app. Timeshift has
// its own limits. A failure is logged and does not stop the update.
func pruneSnapshots(method, dir, dataset, latest string, keep int) {
	if keep <= 0 {
		return
	}
	var names []string
	var del func(name string) []string
	switch method {
	case "btrfs":
		names = strings.Split(runOutput([]string{"find", dir, "-mindepth", "1", "-maxdepth", "1", "-name", "uu-*", "-printf", `%f\n`}), "\n")
		del = func(n string) []string { return []string{"btrfs", "subvolume", "delete", dir + "/" + n} }
	case "zfs":
		for _, l := range strings.Split(runOutput([]string{"zfs", "list", "-H", "-t", "snapshot", "-o", "name", "-d", "1", dataset}), "\n") {
			if n, ok := strings.CutPrefix(l, dataset+"@"); ok {
				names = append(names, n)
			}
		}
		del = func(n string) []string { return []string{"zfs", "destroy", dataset + "@" + n} }
	default:
		return
	}
	for _, n := range oldSnapshots(names, latest, keep) {
		cmd := del(n)
		if rc := runHostSurviving(sideTimeout, cmd, strings.Join(cmd, " ")); rc != 0 {
			addLog("The old snapshot " + n + " could not be deleted.")
		}
	}
}
