package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretEncryptionRoundTripAndLegacyFallback(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "secret.key")
	key, err := LoadOrGenerateSecretKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	// Loading again must return the exact same persisted key.
	key2, err := LoadOrGenerateSecretKey(keyPath)
	if err != nil || string(key) != string(key2) {
		t.Fatalf("expected persisted key match")
	}

	plain := "qz_super_secret_token_example"
	enc, err := encryptSecret(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, encryptedPrefix) || strings.Contains(enc, plain) {
		t.Fatalf("expected encrypted value with %q prefix, got %q", encryptedPrefix, enc)
	}
	dec, err := decryptSecret(key, enc)
	if err != nil || dec != plain {
		t.Fatalf("decrypt mismatch: got %q err=%v", dec, err)
	}

	// Legacy plaintext values (without enc: prefix) must still decrypt seamlessly.
	legacyDec, err := decryptSecret(key, plain)
	if err != nil || legacyDec != plain {
		t.Fatalf("legacy decrypt mismatch: got %q err=%v", legacyDec, err)
	}
}
