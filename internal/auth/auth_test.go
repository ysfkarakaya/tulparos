package auth

import (
	"testing"
	"time"
)

func TestArgon2idHashAndVerify(t *testing.T) {
	hash, err := HashPassword("TulparStrong#2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword("TulparStrong#2026", hash) {
		t.Fatalf("expected valid password to verify")
	}
	if VerifyPassword("wrong-password", hash) {
		t.Fatalf("expected wrong password to fail verification")
	}
	if _, err := HashPassword("short"); err == nil {
		t.Fatalf("expected error for <8 char password")
	}
}

func TestBruteForceGuard(t *testing.T) {
	g := NewBruteForceGuard(3, time.Minute, 5*time.Second)
	for i := 0; i < 2; i++ {
		if g.RecordFailure("10.0.0.1") {
			t.Fatalf("should not lock before max attempts")
		}
	}
	if !g.RecordFailure("10.0.0.1") {
		t.Fatalf("expected lockout on 3rd failure")
	}
	blocked, retry := g.Check("10.0.0.1")
	if !blocked || retry <= 0 {
		t.Fatalf("expected blocked=true, retry>0, got blocked=%v retry=%v", blocked, retry)
	}
	g.Reset("10.0.0.1")
	if blocked, _ := g.Check("10.0.0.1"); blocked {
		t.Fatalf("expected unblocked after Reset")
	}
}

func TestTOTPGenerate(t *testing.T) {
	secret, url, err := GenerateTOTP("admin")
	if err != nil {
		t.Fatalf("GenerateTOTP failed: %v", err)
	}
	if secret == "" || url == "" {
		t.Fatalf("expected non-empty secret and otpauth URL")
	}
}
