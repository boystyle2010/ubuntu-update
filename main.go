package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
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
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", "", false, err
	}
	mu.Lock()
	cur := state.AppVersion
	avail := isNewerSemver(rel.TagName, cur)
	state.LatestVersion = rel.TagName
	state.LatestURL = rel.HTMLURL
	state.AppUpdateAvail = avail
	mu.Unlock()
	return rel.TagName, rel.HTMLURL, avail, nil
}

func main() {
	loadState()
	mu.Lock()
	state.Host = getHostInfo()
	state.AuthEnabled = isAuthEnabled()
	mu.Unlock()

	if password == "" {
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
	mux.Handle("/icons/", http.StripPrefix("/icons/", http.FileServer(http.Dir("icons"))))
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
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
	mux.HandleFunc("/login", handleLoginPage)
	mux.HandleFunc("/api/login", handleLoginAPI)
	mux.HandleFunc("/api/logout", requireAPIAuth(handleLogoutAPI))

	// Main page
    mux.HandleFunc("/", requirePageAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		curTheme := state.Settings.Theme
		mu.Unlock()
		if curTheme == "" {
			curTheme = "system"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := tmplIndex.Execute(w, map[string]string{
			"Version": assetVersion,
			"Theme":   curTheme,
		}); err != nil {
			log.Println("template:", err)
		}
	}))

	// Protected APIs
	mux.HandleFunc("/api/status", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		writeJSON(w, state)
	}))

	mux.HandleFunc("/api/settings", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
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
		var s Settings
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		if s.CheckIntervalHours < 0 || s.CheckIntervalHours > 24 {
			http.Error(w, "Invalid check interval", http.StatusBadRequest)
			return
		}
		if s.Theme != "system" && s.Theme != "light" && s.Theme != "dark" {
			s.Theme = "system"
		}
		if s.CornerStyle != "rounded" && s.CornerStyle != "sharp" && s.CornerStyle != "squircle" && s.CornerStyle != "pill" {
			s.CornerStyle = "rounded"
		}
		if s.Language != "vi" && s.Language != "en" {
			s.Language = "vi"
		}
		if s.ThemeColor != "pink" && s.ThemeColor != "blue" && s.ThemeColor != "purple" && s.ThemeColor != "green" && s.ThemeColor != "orange" {
			s.ThemeColor = "blue"
		}
		if s.TextSize != "small" && s.TextSize != "default" && s.TextSize != "large" && s.TextSize != "huge" {
			s.TextSize = "default"
		}
		if s.GlassBlur < 0 || s.GlassBlur > 60 {
			s.GlassBlur = 24
		}
		if s.SurfaceOpacity < 10 || s.SurfaceOpacity > 100 {
			s.SurfaceOpacity = 72
		}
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

		mu.Lock()
		state.Settings = s
		mu.Unlock()
		addLog("Settings saved.")
		saveState()
		writeJSON(w, map[string]any{"ok": true})
	}))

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
		aptMu.Lock()
		full := hostCmd([]string{"apt-get", "-s", "upgrade"})
		out, _ := exec.Command(full[0], full[1:]...).Output()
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
		go doUpgrade("")
		writeJSON(w, map[string]any{"ok": true})
	}))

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
		go doUpgrade(pkg)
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
		aptMu.Lock()
		rc := runCmd([]string{"apt-mark", "hold", "--", pkg})
		aptMu.Unlock()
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
		aptMu.Lock()
		rc := runCmd([]string{"apt-mark", "unhold", "--", pkg})
		aptMu.Unlock()
		go getSystemInfo()
		writeJSON(w, map[string]any{"ok": rc == 0})
	}))

	mux.HandleFunc("/api/clean", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go func() {
			aptMu.Lock()
			_ = runCmd([]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "autoremove", "-y"})
			_ = runCmd([]string{"apt-get", "autoclean"})
			aptMu.Unlock()
			addLog("Cleanup finished (autoremove + autoclean).")
			getSystemInfo()
		}()
		writeJSON(w, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/reboot", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go func() {
			time.Sleep(2 * time.Second)
			_ = runCmd([]string{"reboot"})
		}()
		writeJSON(w, map[string]any{"ok": true})
	}))
	
	mux.HandleFunc("/api/app-update/check", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) { // <-- THÊM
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
		writeJSON(w, map[string]any{
			"ok":               true,
			"app_version":      state.AppVersion,
			"latest_version":   latest,
			"latest_url":       url,
			"app_update_avail": avail,
		})
	}))

	// Cleaner APIs
	mux.HandleFunc("/api/cleaner/scan", requireAPIAuth(handleCleanerScan))
	mux.HandleFunc("/api/cleaner/run", requireAPIAuth(handleCleanerRun))

	// Account & 2FA OTP APIs
	mux.HandleFunc("/api/auth/info", requireAPIAuth(handleAuthInfo))
	mux.HandleFunc("/api/auth/credentials", requireAPIAuth(handleAuthCredentials))
	mux.HandleFunc("/api/auth/otp/setup", requireAPIAuth(handleOTPSetup))
	mux.HandleFunc("/api/auth/otp/enable", requireAPIAuth(handleOTPEnable))
	mux.HandleFunc("/api/auth/otp/disable", requireAPIAuth(handleOTPDisable))

	go doCheck()
	go autoChecker()
	go func() { _, _, _, _ = checkAppUpdate() }() // <-- THÊM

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
