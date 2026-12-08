package main

import (
	"net/http"
	"strings"
)

// noListing hides directory indexes of the static file servers.
func noListing(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// Wallpaper base colours. The top of every wallpaper is exactly this colour and
// so are the header and the iOS theme-color, so the solid status bar blends in.
var wallpaperBase = map[string][2]string{ // dark, light
	"aurora":   {"#000000", "#ffffff"},
	"midnight": {"#000000", "#ffffff"},
	"sunset":   {"#000000", "#ffffff"},
	"forest":   {"#000000", "#ffffff"},
	"graphite": {"#000000", "#ffffff"},
}

// pageData is shared by the dashboard and the login page. The status bar style
// is chosen on the server (iOS reads it only once): "black" for dark pages and
// "default" (white) for light ones. For theme "system" the browser remembers the
// resolved value in the uu_scheme cookie.
func pageData(r *http.Request) map[string]any {
	mu.Lock()
	s := state.Settings
	mu.Unlock()
	normalizeSettings(&s)
	light := s.Theme == "light"
	if s.Theme == "system" {
		if c, err := r.Cookie("uu_scheme"); err == nil && c.Value == "light" {
			light = true
		}
	}
	statusBar, base := "black", wallpaperBase[s.Wallpaper][0]
	if light {
		statusBar, base = "default", wallpaperBase[s.Wallpaper][1]
	}
	return map[string]any{
		"Version":      assetVersion,
		"Theme":        s.Theme,
		"Light":        light,
		"StatusBar":    statusBar,
		"Base":         base,
		"Accent":       s.ThemeColor,
		"Corner":       s.CornerStyle,
		"TextSize":     s.TextSize,
		"GlassBlur":    s.GlassBlur,
		"GlassOpacity": s.SurfaceOpacity,
		"Wallpaper":    s.Wallpaper,
		"Language":     s.Language,
	}
}
