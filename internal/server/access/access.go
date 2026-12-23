package access

import (
	"crypto/subtle"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
	"golang.org/x/time/rate"
)

type Result struct {
	Allowed   bool
	Status    int
	Reason    string
	Challenge bool
}

// Enforcer evaluates route-level access policies and per-client rate limits.
type Enforcer struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
}

func New() *Enforcer {
	return &Enforcer{
		limiters: make(map[string]*rate.Limiter),
	}
}

// CheckTCP enforces IP allowlist and rate limit policies on raw public TCP listeners.
func (e *Enforcer) CheckTCP(rule store.Rule, clientIP string) Result {
	p := rule.Access
	if p.RateLimitRPS > 0 {
		lim := e.getLimiter(rule.ID+"|"+clientIP, p.RateLimitRPS)
		if !lim.Allow() {
			return Result{Allowed: false, Status: http.StatusTooManyRequests, Reason: "rate limit exceeded"}
		}
	}
	if p.Mode == protocol.AccessIPAllowlist {
		if !ipAllowed(clientIP, p.IPAllowlist) {
			return Result{Allowed: false, Status: http.StatusForbidden, Reason: "client IP not in allowlist"}
		}
	}
	return Result{Allowed: true}
}

func (e *Enforcer) Check(r *http.Request, rule store.Rule, clientIP string) Result {
	p := rule.Access

	// Per-rule + per-IP rate limiting.
	if p.RateLimitRPS > 0 {
		lim := e.getLimiter(rule.ID+"|"+clientIP, p.RateLimitRPS)
		if !lim.Allow() {
			return Result{Allowed: false, Status: http.StatusTooManyRequests, Reason: "rate limit exceeded"}
		}
	}

	switch p.Mode {
	case "", protocol.AccessNone:
		return Result{Allowed: true}

	case protocol.AccessBasicAuth:
		u, pass, ok := r.BasicAuth()
		if !ok ||
			subtle.ConstantTimeCompare([]byte(u), []byte(p.BasicUser)) != 1 ||
			subtle.ConstantTimeCompare([]byte(pass), []byte(p.BasicPass)) != 1 {
			return Result{
				Allowed:   false,
				Status:    http.StatusUnauthorized,
				Reason:    "authentication required",
				Challenge: true,
			}
		}
		return Result{Allowed: true}

	case protocol.AccessAPIKey:
		token := extractAPIKey(r)
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(p.APIKey)) != 1 {
			return Result{Allowed: false, Status: http.StatusUnauthorized, Reason: "invalid or missing API key"}
		}
		return Result{Allowed: true}

	case protocol.AccessIPAllowlist:
		if !ipAllowed(clientIP, p.IPAllowlist) {
			return Result{Allowed: false, Status: http.StatusForbidden, Reason: "client IP not in allowlist"}
		}
		return Result{Allowed: true}

	default:
		return Result{Allowed: true}
	}
}

func (e *Enforcer) getLimiter(key string, rps float64) *rate.Limiter {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.limiters) > 10000 {
		// Simple bound reset to prevent unbounded growth under DDoS.
		e.limiters = make(map[string]*rate.Limiter)
	}
	lim := e.limiters[key]
	if lim == nil || lim.Limit() != rate.Limit(rps) {
		burst := int(math.Max(1, math.Ceil(rps*2)))
		lim = rate.NewLimiter(rate.Limit(rps), burst)
		e.limiters[key] = lim
	}
	return lim
}

func extractAPIKey(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-API-Key")); v != "" {
		return v
	}
	if v := strings.TrimSpace(r.Header.Get("X-Qingzhou-Key")); v != "" {
		return v
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if v := strings.TrimSpace(r.URL.Query().Get("api_key")); v != "" {
		return v
	}
	return ""
}

func ipAllowed(ipStr string, allowlist []string) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	for _, entry := range allowlist {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(ip) {
				return true
			}
			continue
		}
		if allowed := net.ParseIP(entry); allowed != nil && allowed.Equal(ip) {
			return true
		}
	}
	return false
}
