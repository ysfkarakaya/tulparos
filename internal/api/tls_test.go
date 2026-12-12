package api

import (
	"crypto/tls"
	"path/filepath"
	"testing"
)

func TestEnsureSelfSignedTLS(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "certs")
	certPath, keyPath, err := EnsureSelfSignedTLS(dir, "tulpar.test")
	if err != nil {
		t.Fatalf("EnsureSelfSignedTLS failed: %v", err)
	}
	if _, err := tls.LoadX509KeyPair(certPath, keyPath); err != nil {
		t.Fatalf("generated TLS pair invalid: %v", err)
	}
	// Second call reuses existing files cleanly
	certPath2, keyPath2, err := EnsureSelfSignedTLS(dir, "tulpar.test")
	if err != nil || certPath2 != certPath || keyPath2 != keyPath {
		t.Fatalf("expected idempotent reuse, got err=%v", err)
	}
}
