package main

// Livepatch actions that never see an Ubuntu Pro token.
//
// Attach stays on the host. This file only:
//   - refreshes patches when Livepatch is already on (canonical-livepatch refresh)
//   - turns Livepatch on when `pro status` already says the machine is attached
//     (pro enable --assume-yes livepatch)
// The request body may only contain {"action":"refresh"|"enable"}. A token
// field is rejected, and command output that looks like a secret is not logged.

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// LivepatchInfo is the safe slice of `canonical-livepatch status` shown in
// the UI. Kernel version, patch state, patch version, check-in. Nothing else.
type LivepatchInfo struct {
	PatchState string `json:"patch_state,omitempty"` // applied | none | pending
	Version    string `json:"version,omitempty"`
	Kernel     string `json:"kernel,omitempty"`
	Check      string `json:"check,omitempty"` // succeeded | failed
}

const livepatchPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin"

var (
	lpKernelRe = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,80}$`)
	lpVerRe    = regexp.MustCompile(`^[0-9][0-9A-Za-z.+~_-]{0,32}$`)
	lpSecretRe = regexp.MustCompile(`(?i)(token|secret|password|machine[-_ ]?key|contract|bearer|authorization)`)
	lpBlobRe   = regexp.MustCompile(`[A-Za-z0-9+/=_-]{40,}`)
)

func redactSecrets(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}
	if lpSecretRe.MatchString(line) || lpBlobRe.MatchString(line) {
		return "[redacted]"
	}
	if len(line) > 300 {
		return line[:300] + "…"
	}
	return line
}

func cmdNeedsRedact(cmd []string) bool {
	for _, a := range cmd {
		base := a
		if i := strings.LastIndex(a, "/"); i >= 0 {
			base = a[i+1:]
		}
		if base == "pro" || base == "canonical-livepatch" {
			return true
		}
	}
	return false
}

func classifyPatchState(v string) string {
	low := strings.ToLower(v)
	switch {
	case strings.Contains(low, "nothing"):
		return "none"
	case strings.Contains(low, "unapplied"), strings.Contains(low, "pending"), strings.Contains(low, "applying"):
		return "pending"
	case strings.Contains(low, "applied"), strings.Contains(low, "inserted"):
		return "applied"
	default:
		return ""
	}
}

func parseLivepatchInfo(raw string) LivepatchInfo {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return LivepatchInfo{}
	}
	if strings.HasPrefix(raw, "{") {
		if info, ok := parseLivepatchInfoJSON(raw); ok {
			return info
		}
	}
	var info LivepatchInfo
	for _, line := range strings.Split(raw, "\n") {
		if redactSecrets(line) != strings.TrimSpace(line) {
			continue // a secret line is not a status field
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(v), "✓✔ "))
		switch k {
		case "kernel":
			if lpKernelRe.MatchString(v) {
				info.Kernel = v
			}
		case "patch state":
			info.PatchState = classifyPatchState(v)
		case "patch version":
			if lpVerRe.MatchString(v) {
				info.Version = v
			}
		case "server check-in":
			low := strings.ToLower(v)
			switch {
			case strings.Contains(low, "succeeded"), strings.Contains(low, "success"):
				info.Check = "succeeded"
			case strings.Contains(low, "fail"):
				info.Check = "failed"
			}
		}
	}
	return info
}

func parseLivepatchInfoJSON(raw string) (LivepatchInfo, bool) {
	var doc struct {
		Status []struct {
			Kernel    string `json:"kernel"`
			Livepatch struct {
				State   string `json:"state"`
				Version string `json:"version"`
			} `json:"livepatch"`
		} `json:"status"`
	}
	if json.Unmarshal([]byte(raw), &doc) != nil || len(doc.Status) == 0 {
		return LivepatchInfo{}, false
	}
	s := doc.Status[0]
	info := LivepatchInfo{PatchState: classifyPatchState(s.Livepatch.State)}
	if lpKernelRe.MatchString(s.Kernel) {
		info.Kernel = s.Kernel
	}
	if lpVerRe.MatchString(s.Livepatch.Version) {
		info.Version = s.Livepatch.Version
	}
	if info == (LivepatchInfo{}) {
		return LivepatchInfo{}, false
	}
	return info, true
}

// livepatchCommand returns a fixed argv. action is never copied into the
// command, so a request cannot smuggle a token or an extra argument.
func livepatchCommand(action string, attached bool, state string) ([]string, string) {
	env := []string{"env", livepatchPath}
	switch action {
	case "refresh":
		if state != "on" {
			return nil, "livepatch_off"
		}
		return append(env, "canonical-livepatch", "refresh"), ""
	case "enable":
		if state == "on" {
			return nil, "already_on"
		}
		if !attached {
			return nil, "not_attached"
		}
		if state == "" {
			return nil, "not_installed"
		}
		return append(env, "pro", "enable", "--assume-yes", "livepatch"), ""
	default:
		return nil, "bad_action"
	}
}

func handleLivepatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if rejectIfDefaultPassword(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var in struct {
		Action string `json:"action"`
	}
	if err := dec.Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	proJSON := proStatusRaw()
	lpRaw := livepatchRaw()
	cmd, code := livepatchCommand(in.Action, parseProStatus(proJSON).Attached, parseLivepatch(proJSON, lpRaw))
	if code != "" {
		status := http.StatusForbidden
		if code == "bad_action" {
			status = http.StatusBadRequest
		}
		w.WriteHeader(status)
		writeJSON(w, map[string]any{"ok": false, "error": code})
		return
	}
	if !startUpgrade("livepatch", in.Action, 1) {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": "busy"})
		return
	}
	markSideRunning()
	audit(sessionUser(r), "livepatch_"+in.Action, "", clientIP(r))
	go finishSideJob("livepatch_"+in.Action, in.Action, cmd)
	writeJSON(w, map[string]any{"ok": true})
}
