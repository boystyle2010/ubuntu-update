package main

// Audit log (plan v0.6.0 item 7): who did what, when, from which IP.
// Kept in data/audit.json (newest first, at most 500 entries).

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type AuditEntry struct {
	Time   string `json:"time"`
	Unix   int64  `json:"unix"`
	User   string `json:"user"`
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	IP     string `json:"ip,omitempty"`
}

var (
	auditMu     sync.Mutex
	auditLog    []AuditEntry
	auditLoaded bool
)

func auditFile() string { return filepath.Join("data", "audit.json") }

func loadAuditLocked() {
	if auditLoaded {
		return
	}
	auditLoaded = true
	if b, err := os.ReadFile(auditFile()); err == nil {
		_ = json.Unmarshal(b, &auditLog)
	}
	if auditLog == nil {
		auditLog = []AuditEntry{}
	}
}

// audit records one action. user "" = not signed in, "system" = scheduler.
func audit(user, action, target, ip string) {
	now := time.Now()
	if len(target) > 200 {
		target = target[:200]
	}
	auditMu.Lock()
	defer auditMu.Unlock()
	loadAuditLocked()
	auditLog = append([]AuditEntry{{Time: now.Format("02/01/2006 15:04:05"), Unix: now.Unix(), User: user, Action: action, Target: target, IP: ip}}, auditLog...)
	if len(auditLog) > 500 {
		auditLog = auditLog[:500]
	}
	_ = os.MkdirAll("data", 0700)
	if b, err := json.Marshal(auditLog); err == nil {
		_ = os.WriteFile(auditFile(), b, 0600)
	}
}

// sessionUser is the signed-in user of the request ("token:<name>" for API
// tokens, "" when login is off).
func sessionUser(r *http.Request) string {
	if s, ok := getValidSession(r); ok {
		return s.Username
	}
	if name, _ := r.Context().Value(tokenNameKey{}).(string); name != "" {
		return "token:" + name
	}
	credMu.Lock()
	defer credMu.Unlock()
	if creds.PasswordHash == "" {
		return creds.Username
	}
	return ""
}

func handleAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	auditMu.Lock()
	loadAuditLocked()
	out := auditLog
	if len(out) > limit {
		out = out[:limit]
	}
	out = append([]AuditEntry(nil), out...)
	auditMu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "entries": out})
}
