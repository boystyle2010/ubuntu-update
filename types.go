package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Package struct {
	Name     string `json:"name"`
	Current  string `json:"current"`
	New      string `json:"new"`
	Security bool   `json:"security"`
	Origin   string `json:"origin"`
	// Phased: Ubuntu rolls this update out to a share of machines at a time
	// and holds it back on this one for now ("deferred due to phasing").
	Phased bool `json:"phased,omitempty"`
	// HostSkip: the host's unattended-upgrades will not install this package.
	HostSkip bool `json:"host_skip,omitempty"`
}

type Settings struct {
	CheckIntervalHours   int      `json:"check_interval_hours"`
	AutoSecurity         bool     `json:"auto_security"`
	ConfirmBeforeUpgrade bool     `json:"confirm_before_upgrade"`
	Theme                string   `json:"theme"`
	Exclude              []string `json:"exclude"`
	NotifyReboot         bool     `json:"notify_reboot"`
	CornerStyle          string   `json:"corner_style"`
	Language             string   `json:"language"`
	ThemeColor           string   `json:"theme_color"`
	TextSize             string   `json:"text_size"`
	GlassBlur            int      `json:"glass_blur"`
	SurfaceOpacity       int      `json:"surface_opacity"`
	Wallpaper            string   `json:"wallpaper"`
	Splash               string   `json:"splash"`   // "on" (default) / "off": animated screen when the app opens
	PwaZoom              string   `json:"pwa_zoom"` // "off" (default) / "on": the home-screen app may pinch-zoom
	Schedule             Schedule `json:"schedule"`
	IncludePhased        bool     `json:"include_phased"` // also install updates Ubuntu still holds back (phased rollout)
	Snapshot             Snapshot `json:"snapshot"`       // optional snapshot before an upgrade
}

// Schedule = automatic updates on chosen days at a fixed time (plan v0.6.0 item 2).
type Schedule struct {
	Enabled      bool   `json:"enabled"`
	SecurityOnly bool   `json:"security_only"`
	Days         []int  `json:"days"` // 0 = Monday … 6 = Sunday
	Time         string `json:"time"` // "03:00"
	AutoReboot   bool   `json:"auto_reboot"`
	RebootFrom   string `json:"reboot_from"` // reboot window, e.g. "03:00"
	RebootTo     string `json:"reboot_to"`   // e.g. "05:00"
}

// Snapshot is an optional copy of the system taken before an upgrade.
// Method is auto (pick timeshift, else the filesystem of /), timeshift, btrfs
// or zfs. Target is the directory a btrfs snapshot is written under.
type Snapshot struct {
	Enabled bool   `json:"enabled"`
	Method  string `json:"method"`
	Target  string `json:"target"`
}

var hexColorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Accent presets (same as Home OS). Old named colours map to their hex value.
var legacyAccents = map[string]string{
	"blue": "#38bdf8", "purple": "#8b5cf6", "pink": "#ec4899", "green": "#10b981", "orange": "#f59e0b",
}

var wallpapers = map[string]bool{"aurora": true, "midnight": true, "sunset": true, "forest": true, "graphite": true}

// normalizeSettings clamps every appearance value to what the UI offers, so a
// stored or posted value can never inject anything into the pages.
func normalizeSettings(s *Settings) {
	if s.Theme != "system" && s.Theme != "light" && s.Theme != "dark" {
		s.Theme = "system"
	}
	if s.CornerStyle == "pill" {
		s.CornerStyle = "rounded"
	}
	if s.CornerStyle != "rounded" && s.CornerStyle != "sharp" && s.CornerStyle != "squircle" {
		s.CornerStyle = "rounded"
	}
	if s.Language != "vi" && s.Language != "en" {
		s.Language = "vi"
	}
	c := strings.ToLower(strings.TrimSpace(s.ThemeColor))
	if v, ok := legacyAccents[c]; ok {
		c = v
	}
	if !hexColorRe.MatchString(c) {
		c = "#38bdf8"
	}
	s.ThemeColor = c
	if s.TextSize != "small" && s.TextSize != "default" && s.TextSize != "large" && s.TextSize != "huge" {
		s.TextSize = "default"
	}
	if s.GlassBlur < 0 || s.GlassBlur > 64 {
		s.GlassBlur = 40
	}
	if s.SurfaceOpacity < 4 || s.SurfaceOpacity > 30 {
		s.SurfaceOpacity = 10
	}
	if s.Splash != "off" {
		s.Splash = "on"
	}
	if s.PwaZoom != "on" {
		s.PwaZoom = "off"
	}
	if !wallpapers[s.Wallpaper] {
		s.Wallpaper = "aurora"
	}
	normalizeSnapshot(&s.Snapshot)
	if s.CheckIntervalHours < 0 || s.CheckIntervalHours > 24 {
		s.CheckIntervalHours = 6
	}
	if s.Exclude == nil {
		s.Exclude = []string{}
	}
	normalizeSchedule(&s.Schedule)
}

type HistoryEntry struct {
	Time       string   `json:"time"`
	Action     string   `json:"action"`
	ActionCode string   `json:"action_code,omitempty"`
	Target     string   `json:"target,omitempty"`
	Result     string   `json:"result"`
	ResultCode string   `json:"result_code,omitempty"`
	Packages   []string `json:"packages"`
}

type State struct {
	Mode            string         `json:"mode"`
	ModeCode        string         `json:"mode_code"`
	AuthEnabled     bool           `json:"auth_enabled"`
	AppVersion      string         `json:"app_version"`
	LatestVersion   string         `json:"latest_version"`
	LatestURL       string         `json:"latest_release_url"`
	AppUpdateAvail  bool           `json:"app_update_avail"`
	DefaultPassword bool           `json:"default_password"`
	LatestNotes     string         `json:"latest_notes"`
	LatestPublished string         `json:"latest_published"`
	AppCheckedAt    string         `json:"app_checked_at"`
	MessageCode     string         `json:"message_code"`
	MessageN        int            `json:"message_n"`
	MessageSec      int            `json:"message_sec"`
	Host            string         `json:"host"`
	LastCheck       string         `json:"last_check"`
	LastCheckUnix   int64          `json:"last_check_unix"` // unix seconds; the page formats this for the UI language
	LastCheckOK     bool           `json:"last_check_ok"`
	Packages        []Package      `json:"packages"`
	SecurityCount   int            `json:"security_count"`
	ExcludedCount   int            `json:"excluded_count"`
	Checking        bool           `json:"checking"`
	Updating        bool           `json:"updating"`
	UpdatingPkg     string         `json:"updating_pkg"`
	Log             []string       `json:"log"`
	Message         string         `json:"message"`
	Kernel          string         `json:"kernel"`
	Uptime          string         `json:"uptime"`
	UptimeSecs      int64          `json:"uptime_secs"` // /proc/uptime, not the locale text; -1 if unreadable
	DiskFree        string         `json:"disk_free"`
	DiskFreeBytes   int64          `json:"disk_free_bytes"`
	RebootRequired  bool           `json:"reboot_required"`
	RebootSince     int64          `json:"reboot_since"` // unix time the reboot flag was first seen, 0 if none
	RebootPkgs      []string       `json:"reboot_pkgs"`
	Held            []string       `json:"held"`
	History         []HistoryEntry `json:"history"`
	Settings        Settings       `json:"settings"`
	Progress        *Progress      `json:"progress"`
	Now             int64          `json:"now"`              // server clock (unix), for elapsed times
	LastAutoRun     string         `json:"last_auto_run"`    // date (2006-01-02) of the last scheduled update
	LastAutoReboot  string         `json:"last_auto_reboot"` // date of the last automatic reboot
	NextAutoRun     string         `json:"next_auto_run"`
	Boot            BootInfo       `json:"boot"`
	ReleaseUpgrade  string         `json:"release_upgrade"` // new Ubuntu release offered by do-release-upgrade
	DpkgBroken      bool           `json:"dpkg_broken"`     // dpkg was interrupted: needs dpkg --configure -a
	Services        []string       `json:"services"`        // units needrestart says should be restarted
	Needrestart     bool           `json:"needrestart"`     // needrestart is installed on the host
	Snaps           []SnapPending  `json:"snaps"`           // snaps with a refresh waiting
	HostAuto        HostAuto       `json:"host_auto"`       // host unattended-upgrades, read only
}

var (
	appVersion   = "dev"
	assetVersion = ""
	hostMode     = os.Getenv("HOST_MODE") == "1"
	password     = os.Getenv("UPDATE_GUI_PASSWORD")
	nsenter      = []string{"nsenter", "--target", "1", "--mount", "--uts", "--ipc", "--net", "--pid", "--"}
	mu           sync.Mutex
	aptMu        sync.Mutex
	lastCheckAt  time.Time // guarded by mu
	lastAutoFail time.Time // guarded by mu
	state        = State{
		Packages:    []Package{},
		Log:         []string{},
		Message:     "Chưa kiểm tra lần nào. Bấm nút Kiểm tra cập nhật.",
		MessageCode: "initial",
		AuthEnabled: password != "",
		Settings: Settings{
			CheckIntervalHours:   6,
			ConfirmBeforeUpgrade: true,
			Theme:                "system",
			Exclude:              []string{},
			NotifyReboot:         true,
			CornerStyle:          "rounded",
			Language:             "vi",
			ThemeColor:           "#38bdf8",
			TextSize:             "default",
			GlassBlur:            40,
			SurfaceOpacity:       10,
			Wallpaper:            "aurora",
			Splash:               "on",
			PwaZoom:              "off",
			Schedule:             defaultSchedule(),
		},
		History: []HistoryEntry{},
	}
	tmplIndex = template.Must(template.ParseFiles("templates/index.html"))
	tmplLogin = template.Must(template.ParseFiles("templates/login.html"))
)

func init() {
	if appVersion == "" || appVersion == "dev" {
		assetVersion = fmt.Sprintf("dev-%d", time.Now().Unix())
		state.AppVersion = "dev" // <-- THÊM
	} else {
		assetVersion = appVersion
		if strings.HasPrefix(appVersion, "sha-") && len(appVersion) > 11 { // <-- THÊM (5 dòng)
			state.AppVersion = appVersion[:11]
		} else {
			state.AppVersion = appVersion
		}
	}
	if hostMode {
		state.Mode = "HOST — máy Ubuntu Server thật"
		state.ModeCode = "host"
	} else {
		state.Mode = "CONTAINER — chỉ trong container"
		state.ModeCode = "container"
	}
}

func setMessage(code string, n, sec int) {
	switch code {
	case "checking_host":
		state.Message = "Checking for updates on HOST..."
	case "check_failed":
		state.Message = "apt-get update failed on host — check Terminal Log."
	case "found_n":
		state.Message = fmt.Sprintf("Found %d upgradable packages on HOST (%d security).", n, sec)
	case "uptodate":
		state.Message = "HOST is fully up to date. No packages need updating."
	case "upgrade_done":
		state.Message = "HOST update completed."
	case "upgrade_failed":
		state.Message = "HOST update failed — check Terminal Log."
	}
	state.MessageCode = code
	state.MessageN = n
	state.MessageSec = sec
}

func hostCmd(cmd []string) []string {
	if hostMode {
		out := make([]string, 0, len(nsenter)+len(cmd))
		out = append(out, nsenter...)
		out = append(out, cmd...)
		return out
	}
	return cmd
}

func runOutput(cmd []string) string {
	return runOutputEnv(cmd, nil)
}

func runOutputEnv(cmd, extra []string) string {
	full := hostCmd(cmd)
	c := exec.Command(full[0], full[1:]...)
	if len(extra) > 0 {
		c.Env = append(os.Environ(), extra...)
	}
	out, err := c.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// readUptimeSecs reads the host clock from /proc/uptime. The container uses
// the host PID namespace, so this is the host, and it does not depend on locale.
func readUptimeSecs() int64 {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return -1
	}
	var sec float64
	if _, err := fmt.Sscanf(string(b), "%f", &sec); err != nil || sec < 0 {
		return -1
	}
	return int64(sec)
}

func stateFile() string { return filepath.Join("data", "state.json") }

func saveState() {
	snap := func() State {
		mu.Lock()
		defer mu.Unlock()
		s := state
		s.Checking, s.Updating = false, false
		return s
	}()
	_ = os.MkdirAll("data", 0700)
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(stateFile(), b, 0600)
}

func loadState() {
	b, err := os.ReadFile(stateFile())
	if err != nil {
		return
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	mode, host := state.Mode, state.Host
	settings := state.Settings
	if s.Settings.CheckIntervalHours != 0 || s.Settings.Theme != "" {
		settings = s.Settings
	}
	appVer := state.AppVersion
	state = s
	state.Mode, state.Host, state.Settings = mode, host, settings
	normalizeSettings(&state.Settings)
	state.AuthEnabled = password != ""
	state.AppVersion = appVer
	state.LatestVersion, state.LatestURL, state.AppUpdateAvail = "", "", false
	state.LatestNotes, state.LatestPublished, state.AppCheckedAt = "", "", ""
	state.LatestNotes, state.LatestPublished, state.AppCheckedAt = "", "", ""
	if state.ModeCode == "" {
		state.ModeCode = "host"
		if !hostMode {
			state.ModeCode = "container"
		}
	}
	if state.MessageCode == "" {
		state.MessageCode = "initial"
	}
	if state.Progress != nil && state.Progress.Active {
		// The app stopped while apt was running: show it as interrupted.
		state.Progress.Active = false
		state.Progress.Stage = "failed"
		state.Progress.Result = &UpgradeResult{ErrorCode: "interrupted", Failed: []string{}}
	}
	if state.Packages == nil {
		state.Packages = []Package{}
	}
	if state.Log == nil {
		state.Log = []string{}
	}
	if state.History == nil {
		state.History = []HistoryEntry{}
	}
	if state.Settings.Exclude == nil {
		state.Settings.Exclude = []string{}
	}
}

func addLog(line string) {
	mu.Lock()
	defer mu.Unlock()
	state.Log = append(state.Log, fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line))
	if len(state.Log) > 300 {
		state.Log = state.Log[len(state.Log)-300:]
	}
}

func recentLogText() string {
	mu.Lock()
	defer mu.Unlock()
	n := len(state.Log)
	start := n - 40
	if start < 0 {
		start = 0
	}
	return strings.Join(state.Log[start:], "\n")
}

func addHistory(actionCode, target, resultCode string, pkgs []string) {
	actionLabel := actionCode
	switch actionCode {
	case "upgrade_all":
		actionLabel = "Cập nhật tất cả"
	case "upgrade_one":
		actionLabel = "Cập nhật " + target
	case "auto_security":
		actionLabel = "Tự cài bảo mật"
	case "auto_update":
		actionLabel = "Tự cập nhật theo lịch"
	case "auto_reboot":
		actionLabel = "Tự khởi động lại"
	case "reboot":
		actionLabel = "Khởi động lại"
	case "cleanup":
		actionLabel = "Dọn rác (" + target + ")"
	case "snap_refresh":
		actionLabel = "Làm mới snap"
	case "restart_services":
		actionLabel = "Khởi động lại dịch vụ"
	case "livepatch_refresh":
		actionLabel = "Áp bản vá Livepatch"
	case "livepatch_enable":
		actionLabel = "Bật Livepatch"
	}
	resLabel := "Xong"
	if resultCode != "ok" {
		resLabel = "Lỗi"
	}
	mu.Lock()
	defer mu.Unlock()
	entry := HistoryEntry{
		Time:       time.Now().Format("02/01/2006 15:04"),
		Action:     actionLabel,
		ActionCode: actionCode,
		Target:     target,
		Result:     resLabel,
		ResultCode: resultCode,
		Packages:   pkgs,
	}
	state.History = append([]HistoryEntry{entry}, state.History...)
	if len(state.History) > 50 {
		state.History = state.History[:50]
	}
}
