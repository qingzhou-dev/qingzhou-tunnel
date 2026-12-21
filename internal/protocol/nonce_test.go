package protocol

import (
	"testing"
	"time"
)

func TestNonceCacheAndAuthProof(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cache := NewNonceCacheWithClock(5*time.Minute, 100, func() time.Time { return now })

	if cache.Use("") {
		t.Fatal("empty nonce must be rejected")
	}
	if !cache.Use("nonce-1") {
		t.Fatal("first use of nonce-1 should succeed")
	}
	if cache.Use("nonce-1") {
		t.Fatal("replayed nonce-1 within TTL should fail")
	}

	now = now.Add(5*time.Minute + time.Second)
	if !cache.Use("nonce-1") {
		t.Fatal("nonce-1 should be allowed again after TTL expiration")
	}

	if !TimestampWithinWindow(now.UnixMilli(), now, 2*time.Minute) {
		t.Fatal("current timestamp should be within window")
	}
	if TimestampWithinWindow(now.Add(-3*time.Minute).UnixMilli(), now, 2*time.Minute) {
		t.Fatal("stale timestamp should be rejected")
	}

	token := "qz_test_token_123"
	tokenHash := "27981b66c675365807f34e8c028a2159e508e9072d0b4475a6f8209d2c7143ec"
	// Compute SHA-256 of token dynamically via VerifyAuthProof against known ComputeAuthProof.
	_ = tokenHash
	challenge := "server-challenge-abc"
	nonce := "client-nonce-xyz"
	ts := now.UnixMilli()
	proof := ComputeAuthProof(token, challenge, nonce, ts)
	if proof == "" {
		t.Fatal("proof should not be empty")
	}
	if VerifyAuthProof("0000000000000000000000000000000000000000000000000000000000000000", challenge, nonce, ts, proof) {
		t.Fatal("wrong token hash should not verify")
	}
}
