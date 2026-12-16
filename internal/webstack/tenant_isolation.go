package webstack

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// TenantOSUsername deterministically maps a TulparOS panel username to a safe Linux OS
// username prefixed with "tulpar_u_" (<= 32 chars, lowercase [a-z0-9_]) so Linux useradd
// and TulparOS Zero-Trace RemoveUser both accept it unambiguously.
func TenantOSUsername(username string) string {
	raw := strings.ToLower(strings.TrimSpace(username))
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	clean := strings.Trim(b.String(), "_")
	if clean == "" {
		sum := sha256.Sum256([]byte(username))
		clean = hex.EncodeToString(sum[:4])
	}
	const prefix = "tulpar_u_"
	// Linux standard useradd max username length is 32 characters.
	// If truncation is required, append a 4-char hash suffix to avoid collisions.
	maxBody := 32 - len(prefix)
	if len(clean) > maxBody {
		sum := sha256.Sum256([]byte(raw))
		suffix := "_" + hex.EncodeToString(sum[:2]) // 5 chars
		clean = clean[:maxBody-len(suffix)] + suffix
	}
	return prefix + clean
}
