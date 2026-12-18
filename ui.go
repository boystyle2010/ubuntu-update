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

// Wallpaper base colours (tinted, like Home OS / AppManager). They must match
// html[data-wallpaper] --base in static/css/app.css and BASES in static/js/theme.js:
// the page background, the theme-color and the strip iOS 26 Safari paints under
// its floating toolbar all use this colour.
var wallpaperBase = map[string][2]string{ // dark, light
	"aurora":   {"#090f1d", "#e5eef9"},
	"midnight": {"#0a0f1c", "#e7eaf7"},
	"sunset":   {"#140b14", "#f9ecef"},
	"forest":   {"#07130f", "#e5f3ec"},
	"graphite": {"#0d1016", "#eceff4"},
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
		"Splash":       s.Splash,
		"Zoom":         s.PwaZoom,
		"Language":     s.Language,
	}
}
