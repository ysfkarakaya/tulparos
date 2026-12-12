package secrets

import (
	"path/filepath"
	"testing"
)

func TestVaultRoundTripAndPersistence(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")

	v1, err := OpenOrCreate(keyPath)
	if err != nil {
		t.Fatalf("OpenOrCreate failed: %v", err)
	}

	secret := "cf_token_super_secret_12345"
	enc, err := v1.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if enc == secret {
		t.Fatalf("ciphertext must not match plaintext")
	}

	// Re-open vault from disk to verify persistence.
	v2, err := OpenOrCreate(keyPath)
	if err != nil {
		t.Fatalf("re-open vault failed: %v", err)
	}

	dec, err := v2.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if dec != secret {
		t.Fatalf("got %q, want %q", dec, secret)
	}
}
