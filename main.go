package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// ---------- Types ----------
func requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if password != "" {
			_, pass, ok := r.BasicAuth()
			if !ok || pass != password {
				w.Header().Set("WWW-Authenticate", `Basic realm="Ubuntu Update GUI"`)
				http.Error(w, "Cần đăng nhập.\n", http.StatusUnauthorized)
				return
			}
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

var pkgRe = regexp.MustCompile(`^[a-z0-9.+\-]+$`)

func main() {
	loadState()
	mu.Lock()
	state.Host = getHostInfo()
	mu.Unlock()
	if hostMode {
		addLog("HOST MODE bật. apt sẽ chạy qua nsenter tới PID 1 của host.")
		addLog("Host: " + state.Host)
	} else {
		addLog("CẢNH BÁO: HOST_MODE chưa bật — chỉ cập nhật trong container.")
	}
	go getSystemInfo()

	mux := http.NewServeMux()
	// Static icons for the app + popular Linux apps: /icons/docker.svg, /icons/tailscale.svg, …
	// PWA needs the manifest + sw.js + PNG icons WITHOUT Basic Auth, otherwise the browser cannot install it.
	// So these 3 routes are served publicly, contain only static files, and leak no host data.
	mux.Handle("/icons/", http.StripPrefix("/icons/", http.FileServer(http.Dir("icons"))))
	// Frontend is split out: /static/css/app.css, /static/js/*.js (icons, i18n, settings, pwa, app)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("/manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		http.ServeFile(w, r, "public/manifest.webmanifest")
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		http.ServeFile(w, r, "public/sw.js")
	})
	mux.HandleFunc("/", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.Execute(w, nil); err != nil {
			log.Println("template:", err)
		}
	}))
	mux.HandleFunc("/api/status", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		writeJSON(w, state)
	}))
	mux.HandleFunc("/api/settings", requireAuth(func(w http.ResponseWriter, r *http.Request) {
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
		var s Settings
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			http.Error(w, "JSON không hợp lệ", http.StatusBadRequest)
			return
		}
		if s.CheckIntervalHours < 0 || s.CheckIntervalHours > 24 {
			http.Error(w, "Khoảng kiểm tra không hợp lệ", http.StatusBadRequest)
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
			s.ThemeColor = "pink"
		}
		if s.TextSize != "small" && s.TextSize != "default" && s.TextSize != "large" && s.TextSize != "huge" {
			s.TextSize = "default"
		}
		if s.GlassBlur < 0 || s.GlassBlur > 60 {
			s.GlassBlur = 20
		}
		if s.SurfaceOpacity < 0 || s.SurfaceOpacity > 100 {
			s.SurfaceOpacity = 85
		}
		if s.Exclude == nil {
			s.Exclude = []string{}
		}
		mu.Lock()
		state.Settings = s
		mu.Unlock()
		addLog("Đã lưu Cài đặt.")
		saveState()
		writeJSON(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/check", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go doCheck()
		writeJSON(w, map[string]any{"ok": true, "message": "Đang kiểm tra trên HOST..."})
	}))
	mux.HandleFunc("/api/simulate", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		full := hostCmd([]string{"apt-get", "-s", "upgrade"})
		out, _ := exec.Command(full[0], full[1:]...).Output()
		s := string(out)
		if len(s) > 8000 {
			s = s[:8000] + "\n… (đã cắt ngắn)"
		}
		writeJSON(w, map[string]any{"ok": true, "output": s})
	}))
	mux.HandleFunc("/api/upgrade-all", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go doUpgrade("")
		writeJSON(w, map[string]any{"ok": true, "message": "Đang cập nhật tất cả trên HOST..."})
	}))
	mux.HandleFunc("/api/upgrade/", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		pkg := strings.TrimPrefix(r.URL.Path, "/api/upgrade/")
		if !pkgRe.MatchString(pkg) {
			writeJSON(w, map[string]any{"ok": false, "message": "Tên gói không hợp lệ"})
			return
		}
		go doUpgrade(pkg)
		writeJSON(w, map[string]any{"ok": true, "message": "Đang cập nhật " + pkg + " trên HOST..."})
	}))
	mux.HandleFunc("/api/hold/", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		pkg := strings.TrimPrefix(r.URL.Path, "/api/hold/")
		if !pkgRe.MatchString(pkg) {
			http.Error(w, "Tên gói không hợp lệ", http.StatusBadRequest)
			return
		}
		rc := runCmd([]string{"apt-mark", "hold", pkg})
		go getSystemInfo()
		writeJSON(w, map[string]any{"ok": rc == 0})
	}))
	mux.HandleFunc("/api/unhold/", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		pkg := strings.TrimPrefix(r.URL.Path, "/api/unhold/")
		if !pkgRe.MatchString(pkg) {
			http.Error(w, "Tên gói không hợp lệ", http.StatusBadRequest)
			return
		}
		rc := runCmd([]string{"apt-mark", "unhold", pkg})
		go getSystemInfo()
		writeJSON(w, map[string]any{"ok": rc == 0})
	}))
	mux.HandleFunc("/api/clean", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go func() {
			_ = runCmd([]string{"apt-get", "autoremove", "-y"})
			_ = runCmd([]string{"apt-get", "autoclean"})
			addLog("Đã dọn dẹp gói thừa (autoremove + autoclean).")
			go getSystemInfo()
		}()
		writeJSON(w, map[string]any{"ok": true, "message": "Đang dọn dẹp…"})
	}))
	mux.HandleFunc("/api/reboot", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go func() {
			time.Sleep(2 * time.Second)
			_ = runCmd([]string{"reboot"})
		}()
		writeJSON(w, map[string]any{"ok": true, "message": "Máy host sẽ khởi động lại trong 2 giây."})
	}))

	go doCheck()
	go autoChecker()

	log.Println("Ubuntu Update GUI (Go + Tailwind 4, font Ubuntu) — HOST_MODE=", hostMode, "— http://0.0.0.0:5000")
	log.Fatal(http.ListenAndServe(":5000", mux))
}
