package netguard

import (
	"testing"
)

func TestValidateOutboundURL(t *testing.T) {
	blocked := []string{
		"",
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379/",
		"http://127.0.0.1:8443/api/v1/health",
		"http://[::1]:8443/",
		"http://[::ffff:127.0.0.1]:8443/",
		"http://localhost:8088/",
		"http://sub.localhost/test",
		"http://169.254.169.254/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://10.0.0.1/admin",
		"http://172.16.0.1/",
		"http://192.168.1.1/",
		"http://0.0.0.0:8443/",
		"http://100.64.0.1/",
		"https://example.com\nX-Injected: 1",
	}
	for _, raw := range blocked {
		if _, err := ValidateOutboundURL(raw, false); err == nil {
			t.Errorf("expected ValidateOutboundURL(%q, false) to fail, but it succeeded", raw)
		}
	}

	// Metadata must remain blocked even when allowPrivate=true
	for _, raw := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://metadata.google.internal/",
		"http://[fd00:ec2::254]/",
	} {
		if _, err := ValidateOutboundURL(raw, true); err == nil {
			t.Errorf("expected metadata URL %q to be blocked even with allowPrivate=true", raw)
		}
	}

	// Admin loopback allowed when allowPrivate=true
	if _, err := ValidateOutboundURL("http://127.0.0.1:3000", true); err != nil {
		t.Errorf("expected localhost proxy to pass with allowPrivate=true: %v", err)
	}

	// Public HTTPS URL allowed
	if _, err := ValidateOutboundURL("https://hooks.example.com/notify", false); err != nil {
		t.Errorf("expected public URL to pass: %v", err)
	}
}
