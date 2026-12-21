package protocol

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// NonceCache tracks recently used single-use nonces within a bounded TTL window
// to prevent replay attacks on control-plane handshakes and HTTP API requests.
type NonceCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	maxSize int
	now     func() time.Time
	entries map[string]time.Time
}

func NewNonceCache(ttl time.Duration, maxSize int) *NonceCache {
	return NewNonceCacheWithClock(ttl, maxSize, time.Now)
}

func NewNonceCacheWithClock(ttl time.Duration, maxSize int, now func() time.Time) *NonceCache {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if maxSize <= 0 {
		maxSize = 16384
	}
	return &NonceCache{
		ttl:     ttl,
		maxSize: maxSize,
		now:     now,
		entries: make(map[string]time.Time),
	}
}

// Use records nonce if it has not been seen within its TTL.
// Returns false if the nonce is empty or already used (replayed).
func (c *NonceCache) Use(nonce string) bool {
	if nonce == "" {
		return false
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	if exp, exists := c.entries[nonce]; exists && now.Before(exp) {
		return false
	}

	if len(c.entries) >= c.maxSize {
		for k, exp := range c.entries {
			if !now.Before(exp) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.maxSize {
			c.entries = make(map[string]time.Time)
		}
	}

	c.entries[nonce] = now.Add(c.ttl)
	return true
}

// RandomHex returns n cryptographically random bytes encoded as lowercase hex.
func RandomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// TimestampWithinWindow returns true if tsMs is within maxSkew of now.
func TimestampWithinWindow(tsMs int64, now time.Time, maxSkew time.Duration) bool {
	if tsMs <= 0 {
		return false
	}
	diff := now.Sub(time.UnixMilli(tsMs))
	if diff < 0 {
		diff = -diff
	}
	return diff <= maxSkew
}
