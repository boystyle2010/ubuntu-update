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
	PatchState string `json:"patch_state,omitempty"` // applied | none | pending | available | unsupported
	Version    string `json:"version,omitempty"`
	Kernel     string `json:"kernel,omitempty"`
	Check      string `json:"check,omitempty"`       // succeeded | failed
	Detail     string `json:"detail,omitempty"`      // patch-state sentence, secrets removed
	KernelNote string `json:"kernel_note,omitempty"` // kernel-state sentence
	Checked    string `json:"checked,omitempty"`     // last check, short
}

const livepatchPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin"

var (
	lpKernelRe = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,80}$`)
	lpVerRe    = regexp.MustCompile(`^[0-9][0-9A-Za-z.+~_-]{0,32}$`)
	lpSecretRe = regexp.MustCompile(`(?i)(token|secret|password|machine[-_ ]?key|contract|bearer|authorization)`)
	lpBlobRe   = regexp.MustCompile(`[A-Za-z0-9+/=_-]{40,}`)
	ansiRe     = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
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
	case strings.Contains(low, "nothing"), strings.Contains(low, "no live"),
		strings.Contains(low, "no patch"), strings.Contains(low, "no update"),
		strings.Contains(low, "not available"):
		return "none"
	case strings.Contains(low, "not covered"), strings.Contains(low, "not supported"),
		strings.Contains(low, "unsupported"), strings.Contains(low, "cannot be"):
		return "unsupported"
	case strings.Contains(low, "download"), strings.Contains(low, "not yet inserted"),
		strings.Contains(low, "unapplied"):
		return "available"
	case strings.Contains(low, "patching"), strings.Contains(low, "applying"),
		strings.Contains(low, "pending"):
		return "pending"
	case strings.Contains(low, "applied"), strings.Contains(low, "inserted"):
		return "applied"
	default:
		return ""
	}
}

func parseLivepatchInfo(raw string) LivepatchInfo {
	raw = strings.TrimSpace(ansiRe.ReplaceAllString(raw, ""))
	if raw == "" {
		return LivepatchInfo{}
	}
	humane, js := raw, ""
	if i := strings.Index(raw, "---UU-JSON---"); i >= 0 {
		humane, js = raw[:i], raw[i+len("---UU-JSON---"):]
	}
	info := parseLivepatchHumane(humane)
	if i := strings.IndexByte(js, '{'); i >= 0 {
		if fromJSON, ok := parseLivepatchInfoJSON(js[i:]); ok {
			info = mergeLivepatch(info, fromJSON)
		}
	} else if i := strings.IndexByte(humane, '{'); i >= 0 {
		if fromJSON, ok := parseLivepatchInfoJSON(humane[i:]); ok {
			info = mergeLivepatch(info, fromJSON)
		}
	}
	if info.Detail == "" && info.KernelNote == "" {
		if s := statusExcerpt(humane); s != "" {
			info.Detail = s
			if info.PatchState == "" {
				info.PatchState = classifyPatchState(s)
			}
		}
	}
	return info
}

func mergeLivepatch(text, js LivepatchInfo) LivepatchInfo {
	if text.Kernel == "" {
		text.Kernel = js.Kernel
	}
	if text.PatchState == "" || (text.PatchState == "none" && js.PatchState == "unsupported") {
		text.PatchState = js.PatchState
	}
	if text.Version == "" {
		text.Version = js.Version
	}
	if text.Check == "" {
		text.Check = js.Check
	}
	if text.KernelNote == "" {
		text.KernelNote = js.KernelNote
	}
	if text.Detail == "" {
		text.Detail = js.Detail
	}
	if text.Checked == "" {
		text.Checked = js.Checked
	}
	return text
}

func parseLivepatchHumane(raw string) LivepatchInfo {
	var info LivepatchInfo
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || redactSecrets(line) != line {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			if info.PatchState == "" {
				info.PatchState = classifyPatchState(line)
			}
			if info.KernelNote == "" && strings.Contains(strings.ToLower(line), "not covered") {
				info.KernelNote = cleanProDetail(line)
			}
			continue
		}
		k = strings.Trim(strings.ToLower(strings.TrimSpace(k)), `"'`)
		k = strings.TrimLeft(k, "-*• \t")
		v = strings.Trim(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(v), "✓✔✗✘⚠⧗ ")), `"`)
		switch k {
		case "kernel":
			if lpKernelRe.MatchString(v) {
				info.Kernel = v
			}
		case "patch state", "patchstate":
			if s := classifyPatchState(v); info.PatchState != "unsupported" {
				info.PatchState = s
			}
			if strings.Contains(v, " ") {
				info.Detail = cleanProDetail(v)
			}
		case "patch version", "version":
			if info.Version == "" && lpVerRe.MatchString(v) {
				info.Version = v
			}
		case "fully-patched", "fully patched":
			if info.PatchState == "" {
				if v == "true" {
					info.PatchState = "none"
				} else if v == "false" {
					info.PatchState = "pending"
				}
			}
		case "kernel state", "kernelstate":
			info.KernelNote = cleanProDetail(v)
			if s := classifyPatchState(v); s == "unsupported" || info.PatchState == "" {
				info.PatchState = s
			}
		case "last check", "last-check":
			info.Checked = cleanProDetail(v)
		case "server check-in", "server checkin":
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

func statusExcerpt(raw string) string {
	var keep []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(ansiRe.ReplaceAllString(line, ""))
		if line == "" || strings.HasPrefix(line, "{") || strings.HasPrefix(line, "}") || strings.HasPrefix(line, "---") {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "machine id") || strings.Contains(low, "machine-id") || redactSecrets(line) != line {
			continue
		}
		if s := cleanProDetail(strings.Trim(line, `",`)); s != "" {
			keep = append(keep, s)
		}
		if len(keep) == 3 {
			break
		}
	}
	return cleanProDetail(strings.Join(keep, " · "))
}

func parseLivepatchInfoJSON(raw string) (LivepatchInfo, bool) {
	var doc struct {
		LastCheck  string `json:"last-check"`
		LastCheck2 string `json:"lastCheck"`
		Status     []struct {
			Kernel    string `json:"kernel"`
			Supported string `json:"supported"`
			Livepatch struct {
				State      string `json:"state"`
				PatchState string `json:"patchState"`
				Version    string `json:"version"`
				CheckState string `json:"checkState"`
			} `json:"livepatch"`
		} `json:"status"`
	}
	if json.Unmarshal([]byte(raw), &doc) != nil || len(doc.Status) == 0 {
		return LivepatchInfo{}, false
	}
	s := doc.Status[0]
	rawState := s.Livepatch.PatchState
	if rawState == "" {
		rawState = s.Livepatch.State
	}
	info := LivepatchInfo{PatchState: classifyPatchState(rawState)}
	if lpKernelRe.MatchString(s.Kernel) {
		info.Kernel = s.Kernel
	}
	if lpVerRe.MatchString(s.Livepatch.Version) {
		info.Version = s.Livepatch.Version
	}
	switch strings.ToLower(s.Livepatch.CheckState) {
	case "checked":
		info.Check = "succeeded"
	case "check-failed", "failed":
		info.Check = "failed"
	}
	if info.PatchState == "" || info.PatchState == "none" {
		if s := classifyPatchState(s.Supported); s == "unsupported" {
			info.PatchState = s
		}
	}
	if note := cleanProDetail(s.Supported); strings.Contains(note, " ") {
		info.KernelNote = note
	} else if info.PatchState == "unsupported" && info.KernelNote == "" {
		info.KernelNote = "Kernel is not covered by Livepatch."
	}
	if info.Detail == "" {
		if sentence := cleanProDetail(rawState); strings.Contains(sentence, " ") {
			info.Detail = sentence
		}
	}
	checked := doc.LastCheck
	if checked == "" {
		checked = doc.LastCheck2
	}
	info.Checked = cleanProDetail(checked)
	if info == (LivepatchInfo{}) {
		return LivepatchInfo{}, false
	}
	return info, true
}

// livepatchFacts keeps the client's own status lines, minus secrets and
// machine identity. Shown when the structured fields are not enough.
func livepatchFacts(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(ansiRe.ReplaceAllString(line, ""))
		if line == "" || strings.HasPrefix(line, "{") || strings.HasPrefix(line, "}") || strings.HasPrefix(line, "[") || strings.HasPrefix(line, "]") {
			continue
		}
		if redactSecrets(line) != line {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "machine id") || strings.Contains(low, "machine-id") || strings.Contains(low, "client-version") || strings.Contains(low, "cpu-model") || strings.Contains(low, "architecture") {
			continue
		}
		if !strings.Contains(line, ":") {
			continue
		}
		if s := cleanProDetail(strings.Trim(line, `",`)); s != "" {
			out = append(out, s)
		}
		if len(out) == 8 {
			break
		}
	}
	return out
}

// classifyRefreshOutput reads `canonical-livepatch refresh` output.
// The client exits 0 even when nothing changed. A same version before and
// after, or an empty version with fully-patched, is "none" — not an update.
func classifyRefreshOutput(log string) string {
	low := strings.ToLower(log)
	after := low
	before := ""
	if i := strings.LastIndex(low, "after refresh"); i >= 0 {
		after = low[i:]
		before = low[:i]
	}
	if s := refreshPatchState(after); s != "" {
		return s
	}
	av, bv := refreshField(after, "version"), refreshField(before, "version")
	full := refreshField(after, "fully-patched")
	switch {
	case full == "false":
		if av != "" && av != bv {
			return "available"
		}
		return "pending"
	case av != "" && av != bv:
		return "applied"
	case full == "true" || av == bv:
		return "none"
	default:
		return ""
	}
}

func refreshPatchState(block string) string {
	for _, key := range []string{"patch state", "patchstate"} {
		if v := refreshField(block, key); v != "" {
			if s := classifyPatchState(v); s != "" {
				return s
			}
		}
	}
	if strings.Contains(block, "nothing to apply") || strings.Contains(block, "nothing-to-apply") || strings.Contains(block, "no update") {
		return "none"
	}
	return ""
}

func refreshField(block, key string) string {
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "] "); i >= 0 && strings.HasPrefix(line, "[") {
			line = strings.TrimSpace(line[i+2:])
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		return strings.Trim(strings.TrimSpace(v), `"`)
	}
	return ""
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
	case "check":
		if state != "on" {
			return nil, "livepatch_off"
		}
		return append(env, "canonical-livepatch", "status"), ""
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
	if in.Action == "check" {
		lpRaw := livepatchRaw()
		if strings.TrimSpace(lpRaw) == "" {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, map[string]any{"ok": false, "error": "not_installed"})
			return
		}
		info := parseLivepatchInfo(lpRaw)
		audit(sessionUser(r), "livepatch_check", info.PatchState, clientIP(r))
		writeJSON(w, map[string]any{
			"ok": true, "patch_state": info.PatchState, "version": info.Version,
			"check": info.Check, "kernel": info.Kernel, "detail": info.Detail,
			"kernel_note": info.KernelNote, "checked": info.Checked,
			"lines": livepatchFacts(lpRaw),
		})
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
	background(func() { finishSideJob("livepatch_"+in.Action, in.Action, cmd) })
	writeJSON(w, map[string]any{"ok": true})
}
