package main

// Limits on guessing passwords and codes. A guess takes a place before it is
// checked, not after: with the check first, 24 requests sent together were all
// verified before the first failure was counted.

import (
	"context"
	"net"
	"runtime"
	"sync/atomic"
	"time"
)

type loginAttempt struct {
	Count     int // failures in this window
	InFlight  int // guesses being checked now
	LockedEnd time.Time
	LastFail  time.Time
}

// guess is one admitted attempt. Exactly one of fail, clear or release counts;
// later calls do nothing, so "defer g.release()" is always safe.
type guess struct {
	key  string
	done bool
}

// guessKey names the counter of a client. kind keeps counters apart: a
// dashboard with a wrong API token must not lock the sign-in page of its
// address. An IPv6 client owns a whole /64, so that is what gets counted.
func guessKey(kind, ip string) string {
	if p := net.ParseIP(ip); p != nil && p.To4() == nil {
		ip = p.Mask(net.CIDRMask(64, 128)).String() + "/64"
	}
	if kind == "" {
		return ip
	}
	return kind + ":" + ip
}

// beginGuess admits one attempt, or returns nil and the seconds to wait.
// Failures plus guesses still being checked never exceed maxLoginAttempts.
func beginGuess(kind, ip string) (*guess, int) {
	key := guessKey(kind, ip)
	rateMu.Lock()
	defer rateMu.Unlock()
	now := time.Now()
	a := attempts[key]
	if a == nil {
		a = &loginAttempt{}
		attempts[key] = a
	}
	if now.Before(a.LockedEnd) {
		return nil, int(time.Until(a.LockedEnd).Seconds()) + 1
	}
	if !a.LockedEnd.IsZero() || now.Sub(a.LastFail) > lockoutDuration {
		a.Count, a.LockedEnd = 0, time.Time{} // lockout over, or old failures
	}
	if a.Count+a.InFlight >= maxLoginAttempts {
		return nil, 2 // the others are still being checked
	}
	a.InFlight++
	return &guess{key: key}, 0
}

func (g *guess) finish(f func(a *loginAttempt)) {
	rateMu.Lock()
	defer rateMu.Unlock()
	if g.done {
		return
	}
	g.done = true
	if a := attempts[g.key]; a != nil {
		a.InFlight--
		f(a)
	}
}

// fail counts a wrong guess. It reports whether that locked the client.
func (g *guess) fail() (locked bool, retry int) {
	g.finish(func(a *loginAttempt) {
		a.Count++
		a.LastFail = time.Now()
		if a.Count >= maxLoginAttempts {
			a.Count = 0
			a.LockedEnd = a.LastFail.Add(lockoutDuration)
			locked, retry = true, int(lockoutDuration.Seconds())
		}
	})
	return locked, retry
}

// clear forgets earlier failures: the client has signed in.
func (g *guess) clear() {
	g.finish(func(a *loginAttempt) { a.Count, a.LockedEnd = 0, time.Time{} })
}

// release gives the place back without a verdict.
func (g *guess) release() { g.finish(func(*loginAttempt) {}) }

func sweepAttempts(now time.Time) {
	rateMu.Lock()
	defer rateMu.Unlock()
	for k, a := range attempts {
		if a.InFlight == 0 && now.After(a.LockedEnd) && now.Sub(a.LastFail) > lockoutDuration {
			delete(attempts, k)
		}
	}
	// A flood of distinct addresses must not grow this map without bound
	// between sweeps. Lockouts are short; dropping them is safe.
	if len(attempts) > 4096 {
		for k, a := range attempts {
			if a.InFlight == 0 {
				delete(attempts, k)
			}
		}
	}
}

// Checking a password costs a good part of a CPU second. Only a few run at
// once, whatever the number of addresses asking, so sign-in requests cannot
// take the whole machine.
var (
	hashSlots   = make(chan struct{}, max(1, min(4, runtime.NumCPU()/2)))
	hashWaiting atomic.Int32
)

const (
	maxHashWaiting = 32
	hashWait       = 15 * time.Second
)

// checkPassword is verifyPassword behind that limit. busy: it was not checked.
func checkPassword(ctx context.Context, plain, encoded string) (ok, busy bool) {
	if hashWaiting.Add(1) > maxHashWaiting {
		hashWaiting.Add(-1)
		return false, true
	}
	defer hashWaiting.Add(-1)
	t := time.NewTimer(hashWait)
	defer t.Stop()
	select {
	case hashSlots <- struct{}{}:
	case <-t.C:
		return false, true
	case <-ctx.Done():
		return false, true
	}
	defer func() { <-hashSlots }()
	return verifyPassword(plain, encoded), false
}
