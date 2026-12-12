package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)

const (
	argonTime    uint32 = 2
	argonMemory  uint32 = 32 * 1024 // 32 MiB — balanced for lightweight control panel
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
	saltLen             = 16
)

// HashPassword hashes a plaintext password with Argon2id and a random 16-byte salt.
func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("password must be at least 8 characters")
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword checks plaintext against a PHC-formatted Argon2id hash in constant time.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var mem uint32
	var iter uint32
	var par uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &par); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iter, mem, par, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// GenerateToken returns a cryptographically random hex token and its SHA-256 digest.
func GenerateToken(numBytes int) (plain string, hashHex string, err error) {
	if numBytes < 16 {
		numBytes = 32
	}
	b := make([]byte, numBytes)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(b)
	return plain, HashToken(plain), nil
}

// HashToken returns the lowercase SHA-256 hex digest of a session or API token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// GenerateTOTP creates a new TOTP 2FA secret and otpauth:// URI for authenticator apps.
func GenerateTOTP(username string) (secret string, otpURL string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "TulparOS",
		AccountName: username,
	})
	if err != nil {
		return "", "", err
	}
	return key.Secret(), key.URL(), nil
}

// VerifyTOTP validates a 6-digit TOTP code against a base32 secret.
func VerifyTOTP(code, secret string) bool {
	return totp.Validate(strings.TrimSpace(code), secret)
}

// BruteForceGuard enforces sliding-window login failure lockouts per IP/key.
type BruteForceGuard struct {
	mu          sync.Mutex
	maxAttempts int
	window      time.Duration
	lockout     time.Duration
	attempts    map[string][]time.Time
	lockedUntil map[string]time.Time
}

// NewBruteForceGuard creates a guard allowing maxAttempts within window before locking for lockout.
func NewBruteForceGuard(maxAttempts int, window, lockout time.Duration) *BruteForceGuard {
	return &BruteForceGuard{
		maxAttempts: maxAttempts,
		window:      window,
		lockout:     lockout,
		attempts:    make(map[string][]time.Time),
		lockedUntil: make(map[string]time.Time),
	}
}

// Check returns remaining lockout duration if key is currently blocked.
func (g *BruteForceGuard) Check(key string) (blocked bool, retryAfter time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if until, ok := g.lockedUntil[key]; ok {
		if now := time.Now(); now.Before(until) {
			return true, until.Sub(now)
		}
		delete(g.lockedUntil, key)
	}
	return false, 0
}

// RecordFailure logs a failed authentication attempt and locks the key if threshold is exceeded.
func (g *BruteForceGuard) RecordFailure(key string) (lockedNow bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-g.window)
	list := g.attempts[key]
	pruned := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			pruned = append(pruned, ts)
		}
	}
	pruned = append(pruned, now)
	g.attempts[key] = pruned
	if len(pruned) >= g.maxAttempts {
		g.lockedUntil[key] = now.Add(g.lockout)
		delete(g.attempts, key)
		return true
	}
	return false
}

// Reset clears failure history after a successful login.
func (g *BruteForceGuard) Reset(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.attempts, key)
	delete(g.lockedUntil, key)
}
