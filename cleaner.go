package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type DiskStats struct {
	TotalBytes  int64   `json:"total_bytes"`
	UsedBytes   int64   `json:"used_bytes"`
	FreeBytes   int64   `json:"free_bytes"`
	UsedPercent float64 `json:"used_percent"`
	Total       string  `json:"total"`
	Used        string  `json:"used"`
	Free        string  `json:"free"`
}

type JunkItem struct {
	ID      string   `json:"id"`
	Bytes   int64    `json:"bytes"`
	Size    string   `json:"size"`
	Count   int      `json:"count,omitempty"`
	Details []string `json:"details,omitempty"` // e.g. packages autoremove would remove
	Risk    string   `json:"risk"`              // safe | review
}

type CleanerReport struct {
	Disk           DiskStats  `json:"disk"`
	Items          []JunkItem `json:"items"`
	TotalJunkBytes int64      `json:"total_junk_bytes"`
	TotalJunk      string     `json:"total_junk"`
	ScannedAt      string     `json:"scanned_at"`
}

// cleanerJob is the background clean-up run. The HTTP request only starts it:
// apt-get autoremove or snap removals can take minutes, longer than the
// server's write timeout.
type cleanerJob struct {
	Running    bool           `json:"running"`
	Step       string         `json:"step"`
	StepIndex  int            `json:"step_index"`
	StepTotal  int            `json:"step_total"`
	Done       []string       `json:"done"`
	Failed     []string       `json:"failed"`
	FreedBytes int64          `json:"freed_bytes"`
	Freed      string         `json:"freed"`
	StartedAt  string         `json:"started_at"`
	FinishedAt string         `json:"finished_at"`
	Report     *CleanerReport `json:"report,omitempty"`
}

var (
	cleanerMu  sync.Mutex // one scan / run at a time
	jobMu      sync.Mutex
	job        cleanerJob
	lastReport *CleanerReport
)

// Order shown in the UI.
var junkIDs = []string{"apt_cache", "apt_autoremove", "journal", "old_logs", "tmp_files", "crash_reports", "snap_old"}

func validJunkID(id string) bool {
	for _, v := range junkIDs {
		if v == id {
			return true
		}
	}
	return false
}

func formatBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	const (
		kb = 1024.0
		mb = kb * 1024
		gb = mb * 1024
	)
	fb := float64(b)
	switch {
	case fb >= gb:
		return fmt.Sprintf("%.2f GB", fb/gb)
	case fb >= mb:
		return fmt.Sprintf("%.1f MB", fb/mb)
	case fb >= kb:
		return fmt.Sprintf("%.1f KB", fb/kb)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func getDiskStats() DiskStats {
	out := runOutput([]string{"df", "-B1", "--output=size,used,avail", "/"})
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var ds DiskStats
	if len(lines) >= 2 {
		fields := strings.Fields(lines[1])
		if len(fields) >= 3 {
			ds.TotalBytes, _ = strconv.ParseInt(fields[0], 10, 64)
			ds.UsedBytes, _ = strconv.ParseInt(fields[1], 10, 64)
			ds.FreeBytes, _ = strconv.ParseInt(fields[2], 10, 64)
		}
	}
	if ds.TotalBytes > 0 {
		ds.UsedPercent = float64(ds.UsedBytes) * 100.0 / float64(ds.TotalBytes)
	}
	ds.Total = formatBytes(ds.TotalBytes)
	ds.Used = formatBytes(ds.UsedBytes)
	ds.Free = formatBytes(ds.FreeBytes)
	return ds
}

// sumShellBytes runs a fixed (never user-supplied) script on the host.
func sumShellBytes(shScript string) int64 {
	out := runOutputFor(queryTimeout, []string{"sh", "-c", shScript}) // a full disk takes long to walk
	v, _ := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if v < 0 {
		return 0
	}
	return v
}

var freedRe = regexp.MustCompile(`After this operation,\s*([0-9.,]+)\s*([kMG]?B)\s*disk space will be freed`)
var remvRe = regexp.MustCompile(`^Remv (\S+)`)

func scanAutoremove() (int64, int, []string) {
	out, _ := combinedFor(queryTimeout, []string{"env", "LANG=C", "apt-get", "--dry-run", "-o", "Debug::NoLocking=1", "autoremove"})
	text := string(out)

	var names []string
	for _, line := range strings.Split(text, "\n") {
		if m := remvRe.FindStringSubmatch(line); m != nil {
			names = append(names, m[1])
		}
	}
	var bytes int64
	if m := freedRe.FindStringSubmatch(text); m != nil {
		numStr := strings.ReplaceAll(m[1], ",", "")
		val, _ := strconv.ParseFloat(numStr, 64)
		switch m[2] {
		case "GB":
			bytes = int64(val * 1000 * 1000 * 1000)
		case "MB":
			bytes = int64(val * 1000 * 1000)
		case "kB":
			bytes = int64(val * 1000)
		default:
			bytes = int64(val)
		}
	}
	count := len(names)
	if len(names) > 40 {
		names = append(names[:40], fmt.Sprintf("… +%d", count-40))
	}
	return bytes, count, names
}

type snapRev struct{ Name, Rev string }

var snapNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
var snapRevRe = regexp.MustCompile(`^[0-9]{1,12}$`)

// disabledSnaps lists old snap revisions kept after refreshes (snapd keeps 2-3
// per snap). Removing them is what "snap refresh" would do later anyway.
func disabledSnaps() []snapRev {
	out := runOutput([]string{"env", "LANG=C", "snap", "list", "--all"})
	var revs []snapRev
	for i, line := range strings.Split(out, "\n") {
		if i == 0 {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 || !strings.Contains(line, "disabled") {
			continue
		}
		if snapNameRe.MatchString(f[0]) && snapRevRe.MatchString(f[2]) {
			revs = append(revs, snapRev{f[0], f[2]})
		}
	}
	return revs
}

func scanSnaps() (int64, int, []string) {
	revs := disabledSnaps()
	if len(revs) == 0 {
		return 0, 0, nil
	}
	var total int64
	var details []string
	for _, r := range revs {
		// Names / revisions are validated above, so this path is safe to quote.
		sz := sumShellBytes(fmt.Sprintf(`stat -c %%s '/var/lib/snapd/snaps/%s_%s.snap' 2>/dev/null || echo 0`, r.Name, r.Rev))
		total += sz
		details = append(details, fmt.Sprintf("%s (rev %s) · %s", r.Name, r.Rev, formatBytes(sz)))
	}
	return total, len(revs), details
}

func scanCleaner() CleanerReport {
	var (
		wg                           sync.WaitGroup
		disk                         DiskStats
		aptCache, journal, oldLogs   int64
		tmp, crash                   int64
		autoBytes, snapBytes         int64
		autoCount, snapCount, crashN int
		autoNames, snapNames         []string
	)
	run := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }

	run(func() { disk = getDiskStats() })
	// 1. APT package cache (.deb files)
	run(func() {
		aptCache = sumShellBytes(`find /var/cache/apt/archives -maxdepth 2 -type f -name '*.deb' -printf "%s\n" 2>/dev/null | awk '{s+=$1} END {print s+0}'`)
	})
	// 2. Unused APT packages (autoremove)
	run(func() { autoBytes, autoCount, autoNames = scanAutoremove() })
	// 3. Systemd journal (reclaimable above 50 MB)
	run(func() {
		total := sumShellBytes(`du -sb /var/log/journal /run/log/journal 2>/dev/null | awk '{s+=$1} END {print s+0}'`)
		journal = total - 50*1024*1024
		if journal < 0 {
			journal = 0
		}
	})
	// 4. Old rotated logs (*.gz, *.old, *.1)
	run(func() {
		oldLogs = sumShellBytes(`find /var/log -type f \( -name "*.gz" -o -name "*.old" -o -name "*.[0-9]" \) -printf "%s\n" 2>/dev/null | awk '{s+=$1} END {print s+0}'`)
	})
	// 5. Temporary files older than 3 days
	run(func() {
		tmp = sumShellBytes(`find /tmp /var/tmp -xdev -type f -mtime +3 -printf "%s\n" 2>/dev/null | awk '{s+=$1} END {print s+0}'`)
	})
	// 6. Crash reports
	run(func() {
		out := runOutput([]string{"sh", "-c", `find /var/crash -maxdepth 1 -type f -name '*.crash' -printf "%s\n" 2>/dev/null | awk '{s+=$1; n++} END {print s+0, n+0}'`})
		f := strings.Fields(out)
		if len(f) == 2 {
			crash, _ = strconv.ParseInt(f[0], 10, 64)
			crashN, _ = strconv.Atoi(f[1])
		}
	})
	// 7. Old (disabled) snap revisions
	run(func() { snapBytes, snapCount, snapNames = scanSnaps() })
	wg.Wait()

	items := []JunkItem{
		{ID: "apt_cache", Bytes: aptCache, Risk: "safe"},
		{ID: "apt_autoremove", Bytes: autoBytes, Count: autoCount, Details: autoNames, Risk: "review"},
		{ID: "journal", Bytes: journal, Risk: "safe"},
		{ID: "old_logs", Bytes: oldLogs, Risk: "review"},
		{ID: "tmp_files", Bytes: tmp, Risk: "review"},
		{ID: "crash_reports", Bytes: crash, Count: crashN, Risk: "safe"},
		{ID: "snap_old", Bytes: snapBytes, Count: snapCount, Details: snapNames, Risk: "safe"},
	}
	var total int64
	for i := range items {
		items[i].Size = formatBytes(items[i].Bytes)
		total += items[i].Bytes
	}
	return CleanerReport{
		Disk:           disk,
		Items:          items,
		TotalJunkBytes: total,
		TotalJunk:      formatBytes(total),
		ScannedAt:      time.Now().Format("15:04:05"),
	}
}

func cleanItem(id string) int {
	switch id {
	case "apt_cache":
		return runHostSurviving(jobTimeout, []string{"apt-get", "-o", "DPkg::Lock::Timeout=" + aptLockWait, "clean"}, "apt-get clean")
	case "apt_autoremove":
		return runHostSurviving(jobTimeout, []string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "-o", "DPkg::Lock::Timeout=" + aptLockWait, "autoremove", "--purge", "-y"}, "apt-get autoremove --purge")
	case "journal":
		return runHostSurviving(sideTimeout, []string{"journalctl", "--vacuum-size=50M"}, "journalctl --vacuum-size=50M")
	case "old_logs":
		return runHostSurviving(sideTimeout, []string{"sh", "-c", `find /var/log -type f \( -name "*.gz" -o -name "*.old" -o -name "*.[0-9]" \) -delete`}, "find /var/log … -delete")
	case "tmp_files":
		return runHostSurviving(sideTimeout, []string{"sh", "-c", `find /tmp /var/tmp -xdev -type f -mtime +3 -delete`}, "find /tmp /var/tmp … -delete")
	case "crash_reports":
		return runHostSurviving(sideTimeout, []string{"sh", "-c", `find /var/crash -maxdepth 1 -type f -name '*.crash' -delete`}, "find /var/crash … -delete")
	case "snap_old":
		rc := 0
		for _, r := range disabledSnaps() {
			if c := runHostSurviving(sideTimeout, []string{"snap", "remove", r.Name, "--revision=" + r.Rev}, "snap remove "+r.Name+" --revision="+r.Rev); c != 0 {
				rc = c
			}
		}
		return rc
	}
	return 1
}

func handleCleanerScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	jobMu.Lock()
	running := job.Running
	jobMu.Unlock()
	if running {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": "busy"})
		return
	}
	cleanerMu.Lock()
	rep := scanCleaner()
	cleanerMu.Unlock()
	jobMu.Lock()
	lastReport = &rep
	jobMu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "report": rep})
}

func handleCleanerStatus(w http.ResponseWriter, r *http.Request) {
	jobMu.Lock()
	defer jobMu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "job": job, "report": lastReport})
}

func handleCleanerRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	var ids []string
	seen := map[string]bool{}
	for _, id := range junkIDs { // keep the canonical order, drop unknown ids
		for _, want := range req.IDs {
			if want == id && !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
	}
	if len(ids) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "empty_selection"})
		return
	}
	if rejectIfDefaultPassword(w) {
		return
	}

	jobMu.Lock()
	if job.Running || rebootPending() {
		jobMu.Unlock()
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": "busy"})
		return
	}
	job = cleanerJob{Running: true, Step: "scan", StepTotal: len(ids), Done: []string{}, Failed: []string{},
		StartedAt: time.Now().Format("15:04:05")}
	jobMu.Unlock()

	audit(sessionUser(r), "cleanup", strings.Join(ids, ", "), clientIP(r))
	go runCleanerJob(ids)
	writeJSON(w, map[string]any{"ok": true, "started": true})
}

func runCleanerJob(ids []string) {
	cleanerMu.Lock()
	defer cleanerMu.Unlock()
	addLog(fmt.Sprintf("Junk cleaner started (%s).", strings.Join(ids, ", ")))
	before := getDiskStats()

	aptMu.Lock() // never clean while apt is installing updates
	for i, id := range ids {
		jobMu.Lock()
		job.Step, job.StepIndex = id, i+1
		jobMu.Unlock()
		rc := cleanItem(id)
		jobMu.Lock()
		if rc == 0 {
			job.Done = append(job.Done, id)
		} else {
			job.Failed = append(job.Failed, id)
		}
		jobMu.Unlock()
	}
	aptMu.Unlock()

	jobMu.Lock()
	job.Step = "rescan"
	jobMu.Unlock()
	after := scanCleaner()
	freed := after.Disk.FreeBytes - before.FreeBytes
	if freed < 0 {
		freed = 0
	}

	jobMu.Lock()
	job.Running = false
	job.Step = "done"
	job.FreedBytes = freed
	job.Freed = formatBytes(freed)
	job.FinishedAt = time.Now().Format("15:04:05")
	job.Report = &after
	lastReport = &after
	failed := len(job.Failed)
	jobMu.Unlock()

	addLog(fmt.Sprintf("Junk cleaner finished. Freed %s.", formatBytes(freed)))
	res := "ok"
	if failed > 0 {
		res = "failed"
	}
	addHistory("cleanup", formatBytes(freed), res, ids)
	saveState()
	go getSystemInfo()
}
