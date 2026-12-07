package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ---------- Types ----------

type Package struct {
	Name     string `json:"name"`
	Current  string `json:"current"`
	New      string `json:"new"`
	Security bool   `json:"security"`
	Origin   string `json:"origin"`
}

type Settings struct {
	CheckIntervalHours   int      `json:"check_interval_hours"` // 0 = off, 1/2/6/12/24
	AutoSecurity         bool     `json:"auto_security"`        // auto-install security patches after scanning
	ConfirmBeforeUpgrade bool     `json:"confirm_before_upgrade"`
	Theme                string   `json:"theme"` // system | light | dark
	Exclude              []string `json:"exclude"`
	NotifyReboot         bool     `json:"notify_reboot"`
	SoftMode             bool     `json:"soft_mode"`       // soft mode: turn off glaring color blobs, denser glass
	CornerStyle          string   `json:"corner_style"`    // rounded | sharp | squircle | pill
	Language             string   `json:"language"`        // vi | en
	ThemeColor           string   `json:"theme_color"`     // pink | blue | purple | green | orange
	TextSize             string   `json:"text_size"`       // small | default | large | huge
	GlassBlur            int      `json:"glass_blur"`      // px, 0-60
	SurfaceOpacity       int      `json:"surface_opacity"` // %, 0-100
}

type HistoryEntry struct {
	Time     string   `json:"time"`
	Action   string   `json:"action"`
	Result   string   `json:"result"`
	Packages []string `json:"packages"`
}

type State struct {
	Mode           string         `json:"mode"`
	ModeCode       string         `json:"mode_code"`
	MessageCode    string         `json:"message_code"`
	MessageN       int            `json:"message_n"`
	MessageSec     int            `json:"message_sec"`
	Host           string         `json:"host"`
	LastCheck      string         `json:"last_check"`
	LastCheckOK    bool           `json:"last_check_ok"`
	Packages       []Package      `json:"packages"`
	SecurityCount  int            `json:"security_count"`
	ExcludedCount  int            `json:"excluded_count"`
	Checking       bool           `json:"checking"`
	Updating       bool           `json:"updating"`
	UpdatingPkg    string         `json:"updating_pkg"`
	Log            []string       `json:"log"`
	Message        string         `json:"message"`
	Kernel         string         `json:"kernel"`
	Uptime         string         `json:"uptime"`
	DiskFree       string         `json:"disk_free"`
	DiskFreeBytes  int64          `json:"disk_free_bytes"`
	RebootRequired bool           `json:"reboot_required"`
	RebootPkgs     []string       `json:"reboot_pkgs"`
	Held           []string       `json:"held"`
	History        []HistoryEntry `json:"history"`
	Settings       Settings       `json:"settings"`
}

var (
	hostMode    = os.Getenv("HOST_MODE") == "1"
	password    = os.Getenv("UPDATE_GUI_PASSWORD")
	nsenter     = []string{"nsenter", "--target", "1", "--mount", "--uts", "--ipc", "--net", "--pid", "--"}
	mu          sync.Mutex
	lastCheckAt time.Time
	state       = State{
		Packages:    []Package{},
		Log:         []string{},
		Message:     "Chưa kiểm tra lần nào. Bấm nút Kiểm tra cập nhật.",
		MessageCode: "initial",
		Settings:    Settings{CheckIntervalHours: 6, ConfirmBeforeUpgrade: true, Theme: "system", Exclude: []string{}, NotifyReboot: true, SoftMode: true, CornerStyle: "rounded", Language: "vi", ThemeColor: "pink", TextSize: "default", GlassBlur: 20, SurfaceOpacity: 85},
		History:     []HistoryEntry{},
	}
	tmpl = template.Must(template.ParseFiles("templates/index.html"))
)

func init() {
	if hostMode {
		state.Mode = "HOST — máy Ubuntu Server thật"
		state.ModeCode = "host"
	} else {
		state.Mode = "CONTAINER — chỉ trong container"
		state.ModeCode = "container"
	}
}

// setMessage sets the status line: the Vietnamese text (kept for the log and
// for old clients) plus a language-neutral code the frontend translates
// (message_code + counts), so switching language translates this line too.
func setMessage(code string, n, sec int) {
	switch code {
	case "checking_host":
		state.Message = "Đang kiểm tra cập nhật trên HOST..."
	case "check_failed":
		state.Message = "apt-get update trên host bị lỗi — xem log. Kiểm tra container có privileged + pid: host chưa."
	case "found_n":
		state.Message = fmt.Sprintf("Tìm thấy %d gói có bản mới trên HOST (%d bảo mật).", n, sec)
	case "uptodate":
		state.Message = "HOST đã cập nhật mới nhất. Không có gói nào cần cập nhật."
	case "upgrade_done":
		state.Message = "Cập nhật HOST xong."
	case "upgrade_failed":
		state.Message = "Cập nhật HOST có lỗi, xem log bên dưới."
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
	full := hostCmd(cmd)
	out, err := exec.Command(full[0], full[1:]...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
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
	_ = os.MkdirAll("data", 0755)
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(stateFile(), b, 0644)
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
	state = s
	state.Mode, state.Host, state.Settings = mode, host, settings
	if state.ModeCode == "" {
		state.ModeCode = "host"
		if !hostMode {
			state.ModeCode = "container"
		}
	}
	if state.MessageCode == "" {
		state.MessageCode = "initial"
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

func addHistory(action, result string, pkgs []string) {
	mu.Lock()
	defer mu.Unlock()
	state.History = append([]HistoryEntry{{Time: time.Now().Format("02/01/2006 15:04"), Action: action, Result: result, Packages: pkgs}}, state.History...)
	if len(state.History) > 50 {
		state.History = state.History[:50]
	}
}
