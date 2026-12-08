package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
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
	ID    string `json:"id"`
	Bytes int64  `json:"bytes"`
	Size  string `json:"size"`
	Count int    `json:"count,omitempty"`
}

type CleanerReport struct {
	Disk           DiskStats  `json:"disk"`
	Items          []JunkItem `json:"items"`
	TotalJunkBytes int64      `json:"total_junk_bytes"`
	TotalJunk      string     `json:"total_junk"`
	ScannedAt      string     `json:"scanned_at"`
}

var cleanerMu sync.Mutex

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

func sumShellBytes(shScript string) int64 {
	out := runOutput([]string{"sh", "-c", shScript})
	v, _ := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if v < 0 {
		return 0
	}
	return v
}

var freedRe = regexp.MustCompile(`After this operation,\s*([0-9.,]+)\s*([kMG]?B)\s*disk space will be freed`)

func scanAutoremove() (int64, int) {
	full := hostCmd([]string{"env", "LANG=C", "apt-get", "--dry-run", "autoremove"})
	out, _ := exec.Command(full[0], full[1:]...).CombinedOutput()
	text := string(out)

	count := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "Remv ") {
			count++
		}
	}
	var bytes int64
	if m := freedRe.FindStringSubmatch(text); m != nil {
		numStr := strings.ReplaceAll(m[1], ",", "")
		val, _ := strconv.ParseFloat(numStr, 64)
		switch m[2] {
		case "GB":
			bytes = int64(val * 1024 * 1024 * 1024)
		case "MB":
			bytes = int64(val * 1024 * 1024)
		case "kB":
			bytes = int64(val * 1024)
		default:
			bytes = int64(val)
		}
	}
	return bytes, count
}

func scanCleaner() CleanerReport {
	disk := getDiskStats()

	// 1. APT package cache (.deb files)
	aptCacheBytes := sumShellBytes(`du -sb /var/cache/apt/archives 2>/dev/null | awk '{print $1}'`)
	// 2. Unused APT packages (autoremove)
	autoBytes, autoCount := scanAutoremove()
	// 3. Systemd journal logs (reclaimable above 50 MB)
	journalTotal := sumShellBytes(`du -sb /var/log/journal /run/log/journal 2>/dev/null | awk '{s+=$1} END {print s+0}'`)
	const keepJournal int64 = 50 * 1024 * 1024
	journalReclaim := journalTotal - keepJournal
	if journalReclaim < 0 {
		journalReclaim = 0
	}
	// 4. Old rotated logs (*.gz, *.old, *.1)
	oldLogsBytes := sumShellBytes(`find /var/log -type f \( -name "*.gz" -o -name "*.old" -o -name "*.1" \) -printf "%s\n" 2>/dev/null | awk '{s+=$1} END {print s+0}'`)
	// 5. Stale temporary files older than 3 days
	tmpBytes := sumShellBytes(`find /tmp /var/tmp -type f -mtime +3 -printf "%s\n" 2>/dev/null | awk '{s+=$1} END {print s+0}'`)

	items := []JunkItem{
		{ID: "apt_cache", Bytes: aptCacheBytes, Size: formatBytes(aptCacheBytes)},
		{ID: "apt_autoremove", Bytes: autoBytes, Size: formatBytes(autoBytes), Count: autoCount},
		{ID: "journal", Bytes: journalReclaim, Size: formatBytes(journalReclaim)},
		{ID: "old_logs", Bytes: oldLogsBytes, Size: formatBytes(oldLogsBytes)},
		{ID: "tmp_files", Bytes: tmpBytes, Size: formatBytes(tmpBytes)},
	}
	var total int64
	for _, it := range items {
		total += it.Bytes
	}
	return CleanerReport{
		Disk:           disk,
		Items:          items,
		TotalJunkBytes: total,
		TotalJunk:      formatBytes(total),
		ScannedAt:      time.Now().Format("15:04:05"),
	}
}

func handleCleanerScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cleanerMu.Lock()
	defer cleanerMu.Unlock()
	rep := scanCleaner()
	writeJSON(w, map[string]any{"ok": true, "report": rep})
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
	if len(req.IDs) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "empty_selection"})
		return
	}

	cleanerMu.Lock()
	defer cleanerMu.Unlock()

	beforeRep := scanCleaner()
	aptMu.Lock()
	for _, id := range req.IDs {
		switch id {
		case "apt_cache":
			_ = runCmd([]string{"apt-get", "clean"})
		case "apt_autoremove":
			_ = runCmd([]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "autoremove", "-y"})
		case "journal":
			_ = runCmd([]string{"journalctl", "--vacuum-size=50M"})
		case "old_logs":
			_ = runCmd([]string{"sh", "-c", `find /var/log -type f \( -name "*.gz" -o -name "*.old" -o -name "*.1" \) -delete 2>/dev/null || true`})
		case "tmp_files":
			_ = runCmd([]string{"sh", "-c", `find /tmp /var/tmp -type f -mtime +3 -delete 2>/dev/null || true`})
		}
	}
	aptMu.Unlock()

	afterRep := scanCleaner()
	freed := afterRep.Disk.FreeBytes - beforeRep.Disk.FreeBytes
	if freed < 0 {
		// Fallback if background process wrote to disk during cleanup
		if diff := beforeRep.TotalJunkBytes - afterRep.TotalJunkBytes; diff > 0 {
			freed = diff
		} else {
			freed = 0
		}
	}
	addLog(fmt.Sprintf("Junk cleaner finished. Freed %s.", formatBytes(freed)))
	go getSystemInfo()

	writeJSON(w, map[string]any{
		"ok":          true,
		"freed_bytes": freed,
		"freed":       formatBytes(freed),
		"report":      afterRep,
	})
}
