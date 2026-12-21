package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type failPolicy struct {
	maxFailures int
	window      time.Duration
	baseLock    time.Duration
	maxLock     time.Duration
}

type failRecord struct {
	failures    int
	lockCount   int
	lastFail    time.Time
	lockedUntil time.Time
}

// loginGuard tracks failed authentication attempts by IP, (IP + username), and password-change targets
// to mitigate credential brute-forcing and username enumeration.
type loginGuard struct {
	mu      sync.Mutex
	now     func() time.Time
	records map[string]*failRecord

	accountPolicy failPolicy
	ipPolicy      failPolicy
	pwPolicy      failPolicy
}

func newLoginGuard() *loginGuard {
	return newLoginGuardWithClock(time.Now)
}

func newLoginGuardWithClock(now func() time.Time) *loginGuard {
	return &loginGuard{
		now:     now,
		records: make(map[string]*failRecord),
		accountPolicy: failPolicy{
			maxFailures: 5,
			window:      10 * time.Minute,
			baseLock:    5 * time.Minute,
			maxLock:     30 * time.Minute,
		},
		ipPolicy: failPolicy{
			maxFailures: 15,
			window:      10 * time.Minute,
			baseLock:    10 * time.Minute,
			maxLock:     60 * time.Minute,
		},
		pwPolicy: failPolicy{
			maxFailures: 5,
			window:      10 * time.Minute,
			baseLock:    10 * time.Minute,
			maxLock:     30 * time.Minute,
		},
	}
}

// Allow checks whether a login attempt from clientIP for username is currently permitted.
// If blocked, it returns false and the remaining lockout duration.
func (g *loginGuard) Allow(clientIP, username string) (bool, time.Duration) {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()

	var maxRem time.Duration
	for _, key := range loginKeys(clientIP, username) {
		if rec := g.records[key]; rec != nil && now.Before(rec.lockedUntil) {
			if rem := rec.lockedUntil.Sub(now); rem > maxRem {
				maxRem = rem
			}
		}
	}
	if maxRem > 0 {
		return false, maxRem
	}
	return true, 0
}

// RecordFailure records a failed login attempt. If a lockout threshold is reached,
// it returns true alongside the lockout duration.
func (g *loginGuard) RecordFailure(clientIP, username string) (bool, time.Duration) {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()

	g.pruneLocked(now)

	var maxLock time.Duration
	if d := g.bumpLocked(ipKey(clientIP), g.ipPolicy, now); d > maxLock {
		maxLock = d
	}
	if norm := normalizeUser(username); norm != "" {
		if d := g.bumpLocked(accountKey(clientIP, norm), g.accountPolicy, now); d > maxLock {
			maxLock = d
		}
	}
	return maxLock > 0, maxLock
}

// ResetAccount clears the failure counter for a specific (IP, username) pair after a valid login.
// The aggregate per-IP failure window is intentionally preserved to stop password spraying.
func (g *loginGuard) ResetAccount(clientIP, username string) {
	norm := normalizeUser(username)
	if norm == "" {
		return
	}
	g.mu.Lock()
	delete(g.records, accountKey(clientIP, norm))
	g.mu.Unlock()
}

// AllowPasswordChange checks whether an authenticated password-change attempt is permitted.
func (g *loginGuard) AllowPasswordChange(clientIP, userID string) (bool, time.Duration) {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()

	if rec := g.records[pwKey(clientIP, userID)]; rec != nil && now.Before(rec.lockedUntil) {
		return false, rec.lockedUntil.Sub(now)
	}
	return true, 0
}

// RecordPasswordChangeFailure records a wrong current password on password update.
func (g *loginGuard) RecordPasswordChangeFailure(clientIP, userID string) (bool, time.Duration) {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()

	g.pruneLocked(now)
	d := g.bumpLocked(pwKey(clientIP, userID), g.pwPolicy, now)
	return d > 0, d
}

// ResetPasswordChange clears password-change failure tracking after a successful update.
func (g *loginGuard) ResetPasswordChange(clientIP, userID string) {
	g.mu.Lock()
	delete(g.records, pwKey(clientIP, userID))
	g.mu.Unlock()
}

func (g *loginGuard) bumpLocked(key string, policy failPolicy, now time.Time) time.Duration {
	rec := g.records[key]
	if rec == nil {
		rec = &failRecord{}
		g.records[key] = rec
	}

	if now.Before(rec.lockedUntil) {
		return rec.lockedUntil.Sub(now)
	}

	if !rec.lastFail.IsZero() && now.Sub(rec.lastFail) > policy.window && !now.Before(rec.lockedUntil) {
		rec.failures = 0
		rec.lockCount = 0
	}

	rec.failures++
	rec.lastFail = now
	if rec.failures < policy.maxFailures {
		return 0
	}

	rec.failures = 0
	rec.lockCount++
	lockDur := policy.baseLock * time.Duration(1<<min(rec.lockCount-1, 4))
	if lockDur > policy.maxLock {
		lockDur = policy.maxLock
	}
	rec.lockedUntil = now.Add(lockDur)
	return lockDur
}

func (g *loginGuard) pruneLocked(now time.Time) {
	if len(g.records) < 4096 {
		return
	}
	for k, rec := range g.records {
		if !now.Before(rec.lockedUntil) && now.Sub(rec.lastFail) > time.Hour {
			delete(g.records, k)
		}
	}
	if len(g.records) >= 8192 {
		g.records = make(map[string]*failRecord)
	}
}

func loginKeys(clientIP, username string) []string {
	keys := []string{ipKey(clientIP)}
	if norm := normalizeUser(username); norm != "" {
		keys = append(keys, accountKey(clientIP, norm))
	}
	return keys
}

func ipKey(clientIP string) string {
	return "ip:" + clientIP
}

func accountKey(clientIP, normUser string) string {
	return "acct:" + clientIP + "|" + normUser
}

func pwKey(clientIP, userID string) string {
	return "pw:" + clientIP + "|" + userID
}

func normalizeUser(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

// clientIPFromRequest extracts the peer IP directly from RemoteAddr.
// Untrusted headers such as X-Forwarded-For are ignored to prevent rate-limit spoofing bypasses.
func clientIPFromRequest(r *http.Request) string {
	addr := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	if addr == "" {
		return "unknown"
	}
	return addr
}
