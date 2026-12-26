package main

import (
	"net/http"
	"time"
)

var (
	rebooting bool // guarded by mu: a reboot was accepted, start nothing new
	rebootCmd = []string{"reboot"}
)

func rebootPending() bool {
	mu.Lock()
	defer mu.Unlock()
	return rebooting
}

// beginReboot claims the reboot, or says what it would cut off ("busy",
// "cleaning"). A clean-up counts too: "apt-get autoremove --purge" cut off by a
// reboot leaves dpkg half-done. Both locks are held, so nothing can start
// between the question and the answer.
func beginReboot() string {
	jobMu.Lock()
	defer jobMu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	switch {
	case job.Running:
		return "cleaning"
	case state.Updating || rebooting:
		return "busy"
	}
	rebooting = true
	return ""
}

func cancelReboot() {
	mu.Lock()
	rebooting = false
	mu.Unlock()
}

// rebootAfter reboots once the answer or notification had time to leave.
// beginReboot must have been called.
func rebootAfter(d time.Duration) {
	time.Sleep(d)
	if rc := runCmd(rebootCmd); rc != 0 {
		addLog("The reboot command failed.")
		cancelReboot()
		return
	}
	time.AfterFunc(5*time.Minute, cancelReboot) // still here: it did not happen
}

func handleReboot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if rejectIfDefaultPassword(w) {
		return
	}
	if why := beginReboot(); why != "" {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": why})
		return
	}
	audit(sessionUser(r), "reboot", "", clientIP(r))
	addHistory("reboot", "", "ok", []string{})
	saveState()
	background(func() { rebootAfter(2 * time.Second) })
	writeJSON(w, map[string]any{"ok": true})
}
