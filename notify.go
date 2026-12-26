package main

// Notifications (plan v0.6.0 item 3): ntfy, Telegram, Gotify, Webhook and Web
// Push, like AppManager Pro notify.py / webpush.py. Channels and secrets live in
// data/notify.json and are never part of /api/status; secret fields are never
// sent back to the browser (an empty value on save keeps the stored one).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

var notifyEvents = []string{"security_new", "upgrade_done", "upgrade_failed", "reboot_required", "disk_low", "app_update", "reboot_auto"}

var channelFields = map[string][]string{
	"ntfy":     {"url", "topic", "token"},
	"telegram": {"bot_token", "chat_id"},
	"gotify":   {"url", "token"},
	"webhook":  {"url"},
	"webpush":  {},
}

var secretFields = map[string]bool{"token": true, "bot_token": true}

type NotifyChannel struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	Name    string            `json:"name"`
	Enabled bool              `json:"enabled"`
	Events  []string          `json:"events"`
	Fields  map[string]string `json:"fields"`
}

type notifyStore struct {
	Channels []NotifyChannel `json:"channels"`
	// Web Push
	VAPIDKey string    `json:"vapid_key,omitempty"` // PKCS#8 / raw private key, base64url
	Subs     []PushSub `json:"subs"`
	// What was already announced (no repeats)
	SentSecurity    []string `json:"sent_security"`
	SentReboot      bool     `json:"sent_reboot"`
	SentRebootStale bool     `json:"sent_reboot_stale"`
	SentDiskLow     bool     `json:"sent_disk_low"`
	SentAppVer      string   `json:"sent_app_version"`
}

var (
	ntMu     sync.Mutex
	nt       = notifyStore{Channels: []NotifyChannel{}, Subs: []PushSub{}, SentSecurity: []string{}}
	ntReady  bool
	chanIDRe = regexp.MustCompile(`^[a-z0-9]{6,32}$`)
	httpOut  = notifyClient()
)

func notifyFile() string { return filepath.Join("data", "notify.json") }

func loadNotify() {
	ntMu.Lock()
	defer ntMu.Unlock()
	if ntReady {
		return
	}
	ntReady = true
	var s notifyStore
	if loadJSON(notifyFile(), &s) {
		nt = s
	}
	if nt.Channels == nil {
		nt.Channels = []NotifyChannel{}
	}
	if nt.Subs == nil {
		nt.Subs = []PushSub{}
	}
	if nt.SentSecurity == nil {
		nt.SentSecurity = []string{}
	}
}

// saveNotifyLocked writes data/notify.json; ntMu must be held.
func saveNotifyLocked() {
	_ = saveJSON(notifyFile(), nt)
}

// ---------- messages ----------

var notifyText = map[string]map[string][2]string{ // lang -> event -> {title, body}
	"vi": {
		"security_new":    {"Có bản vá bảo mật mới", "{n} bản vá bảo mật mới trên {host}: {pkgs}"},
		"upgrade_done":    {"Cập nhật xong", "Đã cập nhật {n} gói trên {host}."},
		"upgrade_failed":  {"Cập nhật lỗi", "Cập nhật trên {host} bị lỗi: {error}"},
		"reboot_required": {"Cần khởi động lại", "{host} cần khởi động lại để áp dụng bản cập nhật ({pkgs})."},
		"reboot_stale":    {"Cần khởi động lại — đã chờ lâu", "{host} cần khởi động lại từ {days} ngày trước ({pkgs}). Kernel cũ vẫn đang chạy."},
		"disk_low":        {"Ổ đĩa sắp đầy", "Ổ đĩa gốc của {host} chỉ còn {free} trống."},
		"app_update":      {"Có Ubuntu Update mới", "Đã có Ubuntu Update {version} (đang dùng {current})."},
		"reboot_auto":     {"Tự khởi động lại", "{host} đang tự khởi động lại trong khung giờ cho phép."},
		"test":            {"Thử thông báo", "Kênh này đã hoạt động — Ubuntu Update trên {host}."},
	},
	"en": {
		"security_new":    {"New security patches", "{n} new security patch(es) on {host}: {pkgs}"},
		"upgrade_done":    {"Update finished", "Updated {n} package(s) on {host}."},
		"upgrade_failed":  {"Update failed", "The update on {host} failed: {error}"},
		"reboot_required": {"Reboot required", "{host} needs a reboot to apply updates ({pkgs})."},
		"reboot_stale":    {"Reboot still waiting", "{host} has needed a reboot for {days} days ({pkgs}). The old kernel is still running."},
		"disk_low":        {"Disk almost full", "The root disk of {host} has only {free} free."},
		"app_update":      {"New Ubuntu Update version", "Ubuntu Update {version} is available (running {current})."},
		"reboot_auto":     {"Automatic reboot", "{host} is rebooting inside the allowed window."},
		"test":            {"Test notification", "This channel works — Ubuntu Update on {host}."},
	},
}

func hostShort() string {
	mu.Lock()
	h := state.Host
	mu.Unlock()
	if i := strings.Index(h, " — "); i > 0 {
		return h[:i]
	}
	if h == "" {
		return "Ubuntu"
	}
	return h
}

func renderNotify(event string, vars map[string]string) (string, string) {
	mu.Lock()
	lang := state.Settings.Language
	mu.Unlock()
	tbl := notifyText[lang]
	if tbl == nil {
		tbl = notifyText["en"]
	}
	pair, ok := tbl[event]
	if !ok {
		pair = [2]string{event, ""}
	}
	if vars == nil {
		vars = map[string]string{}
	}
	if vars["host"] == "" {
		vars["host"] = hostShort()
	}
	body := pair[1]
	for k, v := range vars {
		body = strings.ReplaceAll(body, "{"+k+"}", v)
	}
	return pair[0], body
}

func shortList(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:n], ", ") + fmt.Sprintf(" +%d", len(names)-n)
}

// ---------- sending ----------

func channelWants(c NotifyChannel, event string) bool {
	if !c.Enabled {
		return false
	}
	for _, e := range c.Events {
		if e == event || (event == "reboot_stale" && e == "reboot_required") {
			return true
		}
	}
	return false
}

// notifyEvent sends an event to every channel that has it switched on.
func notifyEvent(event string, vars map[string]string) {
	loadNotify()
	ntMu.Lock()
	chans := append([]NotifyChannel(nil), nt.Channels...)
	ntMu.Unlock()
	title, body := renderNotify(event, vars)
	for _, c := range chans {
		if channelWants(c, event) {
			go deliver(c, event, title, body)
		}
	}
}

var notifyRetry = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

// deliver sends one message and tries again later when the network or the
// service was down: the event is already marked as announced.
func deliver(c NotifyChannel, event, title, body string) {
	for try := 0; ; try++ {
		err := sendChannel(c, event, title, body)
		if err == nil {
			return
		}
		again := try < len(notifyRetry) && worthRetry(err)
		if try == 0 || !again {
			addLog("Notification via " + c.Type + " failed: " + err.Error())
		}
		if !again {
			return
		}
		time.Sleep(notifyRetry[try])
		// The channel may have been corrected, switched off or deleted since.
		ntMu.Lock()
		i := channelIndexLocked(c.ID)
		if i >= 0 {
			c = nt.Channels[i]
		}
		ntMu.Unlock()
		if i < 0 || !channelWants(c, event) {
			return
		}
	}
}

// worthRetry: not when the service answered that the request itself is wrong.
func worthRetry(err error) bool {
	var he httpError
	if errors.As(err, &he) {
		return he.code >= 500 || he.code == http.StatusTooManyRequests || he.code == http.StatusRequestTimeout
	}
	return true
}

// channelIndexLocked finds a channel, -1 when it is gone; ntMu must be held.
func channelIndexLocked(id string) int {
	return slices.IndexFunc(nt.Channels, func(c NotifyChannel) bool { return c.ID == id })
}

// sendChannel sends one message. Its error is safe to log and to show.
func sendChannel(c NotifyChannel, event, title, body string) error {
	return hideSecrets(sendRaw(c, event, title, body), c)
}

func sendRaw(c NotifyChannel, event, title, body string) error {
	f := c.Fields
	full := "Ubuntu Update · " + title
	switch c.Type {
	case "ntfy":
		base := strings.TrimRight(f["url"], "/")
		if base == "" {
			base = "https://ntfy.sh"
		}
		req, err := http.NewRequest(http.MethodPost, base+"/"+url.PathEscape(f["topic"]), strings.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Title", full)
		req.Header.Set("Tags", "package")
		if event == "security_new" || event == "upgrade_failed" || event == "disk_low" || event == "reboot_stale" {
			req.Header.Set("Priority", "high")
		}
		if f["token"] != "" {
			req.Header.Set("Authorization", "Bearer "+f["token"])
		}
		return doSend(req)
	case "telegram":
		payload, _ := json.Marshal(map[string]any{"chat_id": f["chat_id"], "text": "*" + escMD(full) + "*\n" + escMD(body), "parse_mode": "MarkdownV2"})
		req, err := http.NewRequest(http.MethodPost, "https://api.telegram.org/bot"+f["bot_token"]+"/sendMessage", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		return doSend(req)
	case "gotify":
		payload, _ := json.Marshal(map[string]any{"title": full, "message": body, "priority": 5})
		req, err := http.NewRequest(http.MethodPost, strings.TrimRight(f["url"], "/")+"/message", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Gotify-Key", f["token"])
		return doSend(req)
	case "webhook":
		payload, _ := json.Marshal(map[string]any{"app": "ubuntu-update", "event": event, "title": title, "message": body, "host": hostShort(), "time": time.Now().Format(time.RFC3339)})
		req, err := http.NewRequest(http.MethodPost, f["url"], bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		return doSend(req)
	case "webpush":
		return webPushSendAll(title, body)
	}
	return fmt.Errorf("unknown channel type")
}

func escMD(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`_*[]()~`+"`"+`>#+-=|{}.!\`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func doSend(req *http.Request) error {
	if req == nil || req.URL == nil || hostIsLinkLocal(req.URL.Host) {
		return fmt.Errorf("blocked link-local address")
	}
	req.Header.Set("User-Agent", "ubuntu-update")
	resp, err := httpOut.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return statusError("", resp.StatusCode)
}

// ---------- events ----------

// notifyAfterCheck announces security patches that were not announced before.
func notifyAfterCheck(pkgs []Package) {
	loadNotify()
	var sec []string
	for _, p := range pkgs {
		if p.Security {
			sec = append(sec, p.Name+" "+p.New)
		}
	}
	sort.Strings(sec)
	ntMu.Lock()
	sent := map[string]bool{}
	for _, s := range nt.SentSecurity {
		sent[s] = true
	}
	var fresh []string
	for _, s := range sec {
		if !sent[s] {
			fresh = append(fresh, strings.SplitN(s, " ", 2)[0])
		}
	}
	nt.SentSecurity = sec
	if nt.SentSecurity == nil {
		nt.SentSecurity = []string{}
	}
	saveNotifyLocked()
	ntMu.Unlock()
	if len(fresh) > 0 {
		notifyEvent("security_new", map[string]string{"n": fmt.Sprint(len(fresh)), "pkgs": shortList(fresh, 5)})
	}
}

func notifyUpgradeResult(kind string, res UpgradeResult, names []string) {
	if res.OK {
		if len(names) > 0 {
			notifyEvent("upgrade_done", map[string]string{"n": fmt.Sprint(res.Upgraded)})
		}
		return
	}
	msg := res.ErrorLine
	if msg == "" {
		msg = res.ErrorCode
	}
	notifyEvent("upgrade_failed", map[string]string{"error": msg})
}

// notifySystemState checks reboot / disk / app version after getSystemInfo.
func notifySystemState() {
	loadNotify()
	mu.Lock()
	reboot, rpkgs := state.RebootRequired, append([]string(nil), state.RebootPkgs...)
	since, now := state.RebootSince, state.Now
	free := state.DiskFreeBytes
	freeStr := state.DiskFree
	total := state.Boot.RootTotal
	latest, cur, avail := state.LatestVersion, state.AppVersion, state.AppUpdateAvail
	mu.Unlock()
	low := free > 0 && (free < 2e9 || (total > 0 && float64(free)/float64(total) < 0.08))

	if now == 0 {
		now = time.Now().Unix()
	}
	stale := rebootIsStale(reboot, since, now)
	days := 0
	if since > 0 && now > since {
		days = int((now - since) / 86400)
	}
	pkgs := shortList(rpkgs, 3)
	if pkgs == "" {
		pkgs = "—"
	}

	var events []func()
	ntMu.Lock()
	if reboot && !nt.SentReboot && !stale {
		events = append(events, func() { notifyEvent("reboot_required", map[string]string{"pkgs": pkgs}) })
	}
	nt.SentReboot = reboot
	if stale && !nt.SentRebootStale {
		events = append(events, func() { notifyEvent("reboot_stale", map[string]string{"pkgs": pkgs, "days": fmt.Sprint(days)}) })
	}
	nt.SentRebootStale = stale
	if low && !nt.SentDiskLow {
		events = append(events, func() { notifyEvent("disk_low", map[string]string{"free": freeStr}) })
	}
	nt.SentDiskLow = low
	if avail && latest != "" && nt.SentAppVer != latest {
		nt.SentAppVer = latest
		events = append(events, func() { notifyEvent("app_update", map[string]string{"version": latest, "current": cur}) })
	}
	saveNotifyLocked()
	ntMu.Unlock()
	for _, f := range events {
		f()
	}
}

// ---------- API ----------

func publicChannel(c NotifyChannel) map[string]any {
	fields := map[string]string{}
	has := map[string]bool{}
	for _, k := range channelFields[c.Type] {
		if secretFields[k] {
			has[k] = c.Fields[k] != ""
			fields[k] = ""
		} else {
			fields[k] = c.Fields[k]
		}
	}
	return map[string]any{"id": c.ID, "type": c.Type, "name": c.Name, "enabled": c.Enabled, "events": c.Events, "fields": fields, "has": has}
}

func handleNotify(w http.ResponseWriter, r *http.Request) {
	loadNotify()
	if r.Method == http.MethodGet {
		ntMu.Lock()
		out := make([]map[string]any, 0, len(nt.Channels))
		for _, c := range nt.Channels {
			out = append(out, publicChannel(c))
		}
		subs := len(nt.Subs)
		ntMu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "channels": out, "events": notifyEvents, "push_devices": subs, "vapid_public": vapidPublic()})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	var in struct {
		Action          string        `json:"action"` // save | delete | test
		Channel         NotifyChannel `json:"channel"`
		CurrentPassword string        `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	// Saving or testing with a new address sends the stored token there.
	if !confirmPassword(w, r, in.CurrentPassword) {
		return
	}
	c := in.Channel
	switch in.Action {
	case "delete":
		ntMu.Lock()
		kept := nt.Channels[:0]
		for _, x := range nt.Channels {
			if x.ID != c.ID {
				kept = append(kept, x)
			}
		}
		nt.Channels = kept
		saveNotifyLocked()
		ntMu.Unlock()
		audit(sessionUser(r), "notify_delete", c.ID, clientIP(r))
		writeJSON(w, map[string]any{"ok": true})
		return
	case "save", "test":
	default:
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_action"})
		return
	}
	fieldsOK, ok := channelFields[c.Type]
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_type"})
		return
	}
	// Merge with the stored channel: empty secrets keep the stored value.
	ntMu.Lock()
	var stored map[string]string
	i := channelIndexLocked(c.ID)
	if i >= 0 {
		stored = nt.Channels[i].Fields
	}
	existed := i >= 0
	clean := map[string]string{}
	for _, k := range fieldsOK {
		v := strings.TrimSpace(c.Fields[k])
		if len(v) > 512 {
			v = v[:512]
		}
		if v == "" && secretFields[k] {
			v = stored[k]
		}
		clean[k] = v
	}
	ntMu.Unlock()
	c.Fields = clean
	if err := validateChannel(c); err != "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": err})
		return
	}
	if in.Action == "test" {
		title, body := renderNotify("test", nil)
		if err := sendChannel(c, "test", title, body); err != nil {
			w.WriteHeader(http.StatusBadGateway)
			writeJSON(w, map[string]any{"ok": false, "error": "send_failed", "detail": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	evs := []string{}
	for _, e := range c.Events {
		for _, k := range notifyEvents {
			if e == k {
				evs = append(evs, e)
			}
		}
	}
	c.Events = evs
	c.Name = strings.TrimSpace(c.Name)
	if len(c.Name) > 60 {
		c.Name = c.Name[:60]
	}
	ntMu.Lock()
	// Looked up again: another request may have deleted a channel meanwhile, and
	// the old position would now be a different one.
	i = channelIndexLocked(c.ID)
	if existed && i < 0 {
		ntMu.Unlock()
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": "channel_gone"})
		return
	}
	if !chanIDRe.MatchString(c.ID) || i < 0 {
		if len(nt.Channels) >= 20 {
			ntMu.Unlock()
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"ok": false, "error": "too_many"})
			return
		}
		c.ID = randomToken(6)
		nt.Channels = append(nt.Channels, c)
	} else {
		nt.Channels[i] = c
	}
	saveNotifyLocked()
	ntMu.Unlock()
	audit(sessionUser(r), "notify_save", c.Type, clientIP(r))
	writeJSON(w, map[string]any{"ok": true, "channel": publicChannel(c)})
}

func validateChannel(c NotifyChannel) string {
	f := c.Fields
	isURL := func(s string) bool {
		u, err := url.Parse(s)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
	}
	switch c.Type {
	case "ntfy":
		if f["topic"] == "" || strings.ContainsAny(f["topic"], "/?#") {
			return "missing_topic"
		}
		if f["url"] != "" && !isURL(f["url"]) {
			return "bad_url"
		}
		if f["url"] != "" && urlIsLinkLocal(f["url"]) {
			return "blocked_host"
		}
	case "telegram":
		if f["bot_token"] == "" || f["chat_id"] == "" || strings.ContainsAny(f["bot_token"], "/?#") {
			return "missing_fields"
		}
	case "gotify":
		if !isURL(f["url"]) || urlIsLinkLocal(f["url"]) {
			if urlIsLinkLocal(f["url"]) {
				return "blocked_host"
			}
			return "bad_url"
		}
		if f["token"] == "" {
			return "missing_fields"
		}
	case "webhook":
		if !isURL(f["url"]) {
			return "bad_url"
		}
		if urlIsLinkLocal(f["url"]) {
			return "blocked_host"
		}
	}
	return ""
}
