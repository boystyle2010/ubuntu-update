package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

var pkgRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.+\-]{0,127}$`)

func isNewerSemver(latest, current string) bool {
	if !strings.HasPrefix(latest, "v") || !strings.HasPrefix(current, "v") {
		return false
	}
	lp := strings.Split(strings.TrimPrefix(latest, "v"), ".")
	cp := strings.Split(strings.TrimPrefix(current, "v"), ".")
	for i := 0; i < 3; i++ {
		var lv, cv int
		if i < len(lp) {
			lv, _ = strconv.Atoi(strings.SplitN(lp[i], "-", 2)[0])
		}
		if i < len(cp) {
			cv, _ = strconv.Atoi(strings.SplitN(cp[i], "-", 2)[0])
		}
		if lv != cv {
			return lv > cv
		}
	}
	return false
}

func checkAppUpdate() (string, string, bool, error) {
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/boystyle2010/ubuntu-update/releases/latest", nil)
	if err != nil {
		return "", "", false, err
	}
	req.Header.Set("User-Agent", "ubuntu-update-gui")
	req.Header.Set("Accept", "application/vnd.github+json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", false, http.ErrNotSupported
	}
	var rel struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return "", "", false, err
	}
	if !strings.HasPrefix(rel.HTMLURL, "https://github.com/boystyle2010/ubuntu-update/") {
		rel.HTMLURL = "https://github.com/boystyle2010/ubuntu-update/releases"
	}
	if len(rel.TagName) > 40 {
		rel.TagName = rel.TagName[:40]
	}
	mu.Lock()
	cur := state.AppVersion
	avail := isNewerSemver(rel.TagName, cur)
	state.LatestVersion = rel.TagName
	state.LatestURL = rel.HTMLURL
	state.AppUpdateAvail = avail
	if len(rel.Body) > 6000 {
		rel.Body = rel.Body[:6000] + "\n…"
	}
	state.LatestNotes = rel.Body // rendered as plain text by the UI (escaped)
	state.LatestPublished = ""
	if t, err := time.Parse(time.RFC3339, rel.PublishedAt); err == nil {
		state.LatestPublished = t.Format("2006-01-02")
	}
	state.AppCheckedAt = time.Now().Format("02/01/2006 15:04")
	mu.Unlock()
	return rel.TagName, rel.HTMLURL, avail, nil
}

// sessionOnly refuses API tokens (secrets, account data).
func sessionOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isSessionRequest(r) {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, map[string]any{"ok": false, "error": "session_only"})
			return
		}
		next(w, r)
	}
}

// hostPolicyChanged: the schedule, the snapshot or the excluded packages differ.
// They decide what later runs on the host without anyone present, so changing
// them needs the password. Appearance and the other settings do not.
func hostPolicyChanged(old, s Settings) bool {
	normalizeSettings(&old)
	a, b := slices.Clone(old.Exclude), slices.Clone(s.Exclude)
	slices.Sort(a)
	slices.Sort(b)
	return old.Snapshot != s.Snapshot || !reflect.DeepEqual(old.Schedule, s.Schedule) || !slices.Equal(a, b)
}

func handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		mu.Lock()
		defer mu.Unlock()
		writeJSON(w, state.Settings)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	var in struct {
		Settings
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	s := in.Settings
	if s.CheckIntervalHours < 0 || s.CheckIntervalHours > 24 {
		http.Error(w, "Invalid check interval", http.StatusBadRequest)
		return
	}
	normalizeSettings(&s)
	cleanEx := make([]string, 0, len(s.Exclude))
	seen := map[string]bool{}
	for _, item := range s.Exclude {
		item = strings.TrimSpace(item)
		if pkgRe.MatchString(item) && !seen[item] {
			cleanEx = append(cleanEx, item)
			seen[item] = true
		}
	}
	s.Exclude = cleanEx

	// Compared and stored under one lock, so a save from another tab in between
	// cannot slip a change past the question.
	mu.Lock()
	if hostPolicyChanged(state.Settings, s) {
		mu.Unlock()
		if !confirmPassword(w, r, in.CurrentPassword) {
			return
		}
		mu.Lock()
	}
	state.Settings = s
	mu.Unlock()
	addLog("Settings saved.")
	audit(sessionUser(r), "settings_save", "", clientIP(r))
	saveState()
	writeJSON(w, map[string]any{"ok": true})
}

func main() {
	useHostTimezone()
	loadState()
	mu.Lock()
	state.Host = getHostInfo()
	state.AuthEnabled = isAuthEnabled()
	mu.Unlock()
	refreshDefaultPasswordFlag()
	resumeAptJob()
	resumeSideJob()

	if !isAuthEnabled() {
		log.Println("WARNING: UPDATE_GUI_PASSWORD is empty! Web UI has NO login protection.")
	}
	if hostMode {
		addLog("HOST MODE enabled (nsenter -> PID 1).")
		addLog("Host: " + state.Host)
	} else {
		addLog("WARNING: HOST_MODE is off — container only.")
	}
	go getSystemInfo()

	mux := http.NewServeMux()
	// Static assets & PWA (public)
	mux.Handle("/icons/", http.StripPrefix("/icons/", noListing(http.FileServer(http.Dir("icons")))))
	mux.Handle("/static/", http.StripPrefix("/static/", noListing(http.FileServer(http.Dir("static")))))
	mux.HandleFunc("/manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		http.ServeFile(w, r, "public/manifest.webmanifest")
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		raw, err := os.ReadFile("public/sw.js")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		out := strings.ReplaceAll(string(raw), "__CACHE_VERSION__", assetVersion)
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		_, _ = w.Write([]byte(out))
	})

	// Auth routes
	mux.HandleFunc("GET /api/auth/homeos", handleHomeosSSO)
	mux.HandleFunc("/login", handleLoginPage)
	mux.HandleFunc("/api/login", handleLoginAPI)
	mux.HandleFunc("/api/logout", requireAPIAuth(handleLogoutAPI))

	// Main page
	mux.HandleFunc("/", requirePageAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := tmplIndex.Execute(w, pageData(r)); err != nil {
			log.Println("template:", err)
		}
	}))

	// Protected APIs
	mux.HandleFunc("/api/status", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		state.Now = time.Now().Unix()
		writeJSON(w, state)
	}))

	mux.HandleFunc("/api/settings", requireAPIAuth(handleSettings))

	mux.HandleFunc("/api/check", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go doCheck()
		writeJSON(w, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/simulate", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Simulate exactly what "Update all" runs (the same package list, held,
		// excluded and phased packages left out), not a plain "apt-get upgrade".
		names := upgradeNames("all", "")
		if len(names) == 0 {
			writeJSON(w, map[string]any{"ok": true, "output": ""})
			return
		}
		args := append([]string{"env", "LC_ALL=C", "apt-get", "-s", "-o", "Debug::NoLocking=1", "install", "--only-upgrade", "--"}, names...)
		aptMu.Lock()
		out, _ := combinedFor(queryTimeout, args)
		aptMu.Unlock()
		s := string(out)
		if len(s) > 12000 {
			s = s[:12000] + "\n… (truncated)"
		}
		writeJSON(w, map[string]any{"ok": true, "output": s})
	}))

	mux.HandleFunc("/api/upgrade-all", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if rejectIfDefaultPassword(w) {
			return
		}
		names := upgradeNames("all", "")
		if !startUpgrade("all", "", len(names)) {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]any{"ok": false, "error": "busy"})
			return
		}
		audit(sessionUser(r), "upgrade_all", fmt.Sprintf("%d packages", len(names)), clientIP(r))
		go runUpgrade("all", "", names)
		writeJSON(w, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/dpkg-repair", requireAPIAuth(sessionOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if rejectIfDefaultPassword(w) {
			return
		}
		if !startUpgrade("repair", "", 0) {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]any{"ok": false, "error": "busy"})
			return
		}
		audit(sessionUser(r), "dpkg_repair", "dpkg --configure -a", clientIP(r))
		go runUpgrade("repair", "", nil)
		writeJSON(w, map[string]any{"ok": true})
	})))

	mux.HandleFunc("/api/upgrade/", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		pkg := strings.TrimPrefix(r.URL.Path, "/api/upgrade/")
		if !pkgRe.MatchString(pkg) {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"ok": false, "error": "invalid_package"})
			return
		}
		if rejectIfDefaultPassword(w) {
			return
		}
		if !startUpgrade("one", pkg, 1) {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]any{"ok": false, "error": "busy"})
			return
		}
		audit(sessionUser(r), "upgrade_one", pkg, clientIP(r))
		go runUpgrade("one", pkg, []string{pkg})
		writeJSON(w, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/hold/", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		pkg := strings.TrimPrefix(r.URL.Path, "/api/hold/")
		if !pkgRe.MatchString(pkg) {
			http.Error(w, "Invalid package", http.StatusBadRequest)
			return
		}
		if rejectIfDefaultPassword(w) {
			return
		}
		aptMu.Lock()
		rc := runCmd([]string{"apt-mark", "hold", "--", pkg})
		aptMu.Unlock()
		audit(sessionUser(r), "hold", pkg, clientIP(r))
		go getSystemInfo()
		writeJSON(w, map[string]any{"ok": rc == 0})
	}))

	mux.HandleFunc("/api/unhold/", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		pkg := strings.TrimPrefix(r.URL.Path, "/api/unhold/")
		if !pkgRe.MatchString(pkg) {
			http.Error(w, "Invalid package", http.StatusBadRequest)
			return
		}
		if rejectIfDefaultPassword(w) {
			return
		}
		aptMu.Lock()
		rc := runCmd([]string{"apt-mark", "unhold", "--", pkg})
		aptMu.Unlock()
		audit(sessionUser(r), "unhold", pkg, clientIP(r))
		go getSystemInfo()
		writeJSON(w, map[string]any{"ok": rc == 0})
	}))

	mux.HandleFunc("/api/reboot", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if rejectIfDefaultPassword(w) {
			return
		}
		mu.Lock()
		busy := state.Updating
		mu.Unlock()
		if busy {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]any{"ok": false, "error": "busy"})
			return
		}
		audit(sessionUser(r), "reboot", "", clientIP(r))
		addHistory("reboot", "", "ok", []string{})
		saveState()
		go func() {
			time.Sleep(2 * time.Second)
			_ = runCmd([]string{"reboot"})
		}()
		writeJSON(w, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/app-update/check", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		latest, url, avail, err := checkAppUpdate()
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			writeJSON(w, map[string]any{"ok": false, "error": "fetch_failed"})
			return
		}
		mu.Lock()
		curVer := state.AppVersion
		notes, pub, checked := state.LatestNotes, state.LatestPublished, state.AppCheckedAt
		mu.Unlock()
		writeJSON(w, map[string]any{
			"ok":               true,
			"app_version":      curVer,
			"latest_version":   latest,
			"latest_url":       url,
			"app_update_avail": avail,
			"latest_notes":     notes,
			"latest_published": pub,
			"app_checked_at":   checked,
		})
	}))

	mux.HandleFunc("/api/snap/refresh", requireAPIAuth(sessionOnly(handleSnapRefresh)))
	mux.HandleFunc("/api/services/restart", requireAPIAuth(sessionOnly(handleRestartServices)))
	mux.HandleFunc("/api/livepatch", requireAPIAuth(sessionOnly(handleLivepatch)))

	// Cleaner APIs
	mux.HandleFunc("/api/cleaner/scan", requireAPIAuth(handleCleanerScan))
	mux.HandleFunc("/api/cleaner/run", requireAPIAuth(handleCleanerRun))
	mux.HandleFunc("/api/cleaner/status", requireAPIAuth(handleCleanerStatus))

	// Account & 2FA OTP APIs
	mux.HandleFunc("/api/auth/info", requireAPIAuth(handleAuthInfo))
	mux.HandleFunc("/api/auth/credentials", requireAPIAuth(handleAuthCredentials))
	mux.HandleFunc("/api/auth/otp/setup", requireAPIAuth(handleOTPSetup))
	mux.HandleFunc("/api/auth/otp/enable", requireAPIAuth(handleOTPEnable))
	mux.HandleFunc("/api/auth/otp/disable", requireAPIAuth(handleOTPDisable))
	mux.HandleFunc("/api/auth/otp/backup-codes", requireAPIAuth(handleBackupCodes))

	// v0.6.0: packages, changelogs, Home OS, tokens, notifications, audit
	mux.HandleFunc("/api/packages/installed", requireAPIAuth(handleInstalled))
	mux.HandleFunc("/api/changelog/", requireAPIAuth(handleChangelog))
	mux.HandleFunc("/api/homeos-link", requireAPIAuth(handleHomeosLink))
	mux.HandleFunc("/api/tokens", requireAPIAuth(handleTokens))
	mux.HandleFunc("/api/v1/status", requireAPIAuth(handleV1Status))
	mux.HandleFunc("/api/notify", requireAPIAuth(sessionOnly(handleNotify)))
	mux.HandleFunc("/api/notify/webpush", requireAPIAuth(sessionOnly(handleWebPushSubscribe)))
	mux.HandleFunc("/api/audit", requireAPIAuth(sessionOnly(handleAudit)))
	mux.HandleFunc("/api/terminal", requireAPIAuth(sessionOnly(handleTerminalInfo)))
	mux.HandleFunc("/api/terminal/enable", requireAPIAuth(sessionOnly(handleTerminalEnable)))
	mux.HandleFunc("/api/terminal/open", requireAPIAuth(sessionOnly(handleTerminalOpen)))
	mux.HandleFunc("/api/terminal/stream", requireAPIAuth(sessionOnly(handleTerminalStream)))
	mux.HandleFunc("/api/terminal/input", requireAPIAuth(sessionOnly(handleTerminalInput)))
	mux.HandleFunc("/api/terminal/close", requireAPIAuth(sessionOnly(handleTerminalClose)))
	go reapTerminals()

	go doCheck()
	go autoChecker()
	go scheduler()
	go func() {
		for {
			if _, _, _, err := checkAppUpdate(); err == nil {
				notifySystemState()
			}
			time.Sleep(6 * time.Hour)
		}
	}()

	srv := &http.Server{
		Addr:              ":5000",
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Println("Ubuntu Update GUI — version=", assetVersion, "HOST_MODE=", hostMode, "— http://0.0.0.0:5000")
	log.Fatal(srv.ListenAndServe())
}
