package webstack

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/hooks"
)

var (
	validCaddyDomainRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,253}$`)
)

func hasUnsafeCaddyChars(v string) bool {
	return strings.ContainsAny(v, "\r\n\t\x00{}\";`")
}

func validateCaddyToken(name, val string) (string, error) {
	v := strings.TrimSpace(val)
	if v == "" {
		return "", nil
	}
	if hasUnsafeCaddyChars(v) || strings.Contains(v, " ") {
		return "", fmt.Errorf("invalid %s for Caddyfile: unsafe characters", name)
	}
	return v, nil
}

// SiteRedirect represents an HTTP redirect rendered into Caddyfile.
type SiteRedirect struct {
	SourcePath string
	TargetURL  string
	StatusCode int
}

// SiteConfig holds domain parameters rendered by a WebDriver (Caddy, Nginx, IIS).
type SiteConfig struct {
	Domain           string
	DocumentRoot     string
	RuntimeType      string // static | php | node | python | proxy
	RuntimeVersion   string
	ProxyTarget      string
	SSLEnabled       bool
	ForceHTTPS       bool
	MaintenanceMode  bool
	SecurityHeaders  bool
	DirectoryListing bool
	NoIndex          bool
	IPAddress        string
	PHPProxyFallback string // optional localhost HTTP upstream (e.g. SiteRouter with FrankenPHP on Linux)
	Redirects        []SiteRedirect
}

// WebDriver abstracts web server configuration generation and validation (plan.md §2 #7).
type WebDriver interface {
	Name() string
	RenderConfig(ctx context.Context, site SiteConfig) (string, error)
}

// CaddyDriver renders Caddyfile site blocks with Windows FastCGI pool vs Linux PHP-FPM support
// and passes output through webserver.site_config.filter for WAF/Cache plugins.
type CaddyDriver struct {
	bus *hooks.Bus
}

// NewCaddyDriver constructs a Caddy WebDriver connected to the TulparOS HookBus.
func NewCaddyDriver(bus *hooks.Bus) *CaddyDriver {
	return &CaddyDriver{bus: bus}
}

func (d *CaddyDriver) Name() string { return "caddy" }

func (d *CaddyDriver) RenderConfig(ctx context.Context, s SiteConfig) (string, error) {
	domain := strings.TrimSpace(s.Domain)
	if !validCaddyDomainRe.MatchString(domain) {
		return "", fmt.Errorf("invalid domain for Caddyfile: %q", s.Domain)
	}
	address := domain
	if !s.SSLEnabled {
		address = "http://" + domain
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by TulparOS CaddyDriver (%s)\n", runtime.GOOS)
	fmt.Fprintf(&b, "%s {\n", address)

	if ipStr := strings.TrimSpace(s.IPAddress); ipStr != "" && ipStr != "0.0.0.0" {
		if net.ParseIP(ipStr) == nil || hasUnsafeCaddyChars(ipStr) {
			return "", fmt.Errorf("invalid bind IP address for Caddyfile: %q", s.IPAddress)
		}
		fmt.Fprintf(&b, "\tbind %s\n", ipStr)
	}

	if s.SecurityHeaders || s.NoIndex {
		b.WriteString("\theader {\n")
		if s.SecurityHeaders {
			b.WriteString("\t\tX-Frame-Options \"SAMEORIGIN\"\n")
			b.WriteString("\t\tX-Content-Type-Options \"nosniff\"\n")
			b.WriteString("\t\tReferrer-Policy \"strict-origin-when-cross-origin\"\n")
		}
		if s.NoIndex {
			b.WriteString("\t\tX-Robots-Tag \"noindex, nofollow\"\n")
		}
		b.WriteString("\t}\n")
	}

	for _, rd := range s.Redirects {
		src, err := validateCaddyToken("redirect source_path", rd.SourcePath)
		if err != nil || src == "" || !strings.HasPrefix(src, "/") {
			return "", fmt.Errorf("invalid redirect source_path for Caddyfile: %q", rd.SourcePath)
		}
		tgt, err := validateCaddyToken("redirect target_url", rd.TargetURL)
		if err != nil || tgt == "" {
			return "", fmt.Errorf("invalid redirect target_url for Caddyfile: %q", rd.TargetURL)
		}
		if !strings.HasPrefix(tgt, "/") {
			u, uErr := url.Parse(tgt)
			if uErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return "", fmt.Errorf("invalid redirect target_url scheme for Caddyfile: %q", rd.TargetURL)
			}
		}
		code := rd.StatusCode
		if code != 301 && code != 302 && code != 307 && code != 308 {
			code = 301
		}
		fmt.Fprintf(&b, "\tredir %s %s %d\n", src, tgt, code)
	}

	if s.MaintenanceMode {
		b.WriteString("\t# Maintenance Mode Active\n")
		b.WriteString("\theader Retry-After 300\n")
		b.WriteString("\trespond \"Service under scheduled maintenance — TulparOS\" 503\n")
	} else {
		docRoot := filepath.ToSlash(strings.TrimSpace(s.DocumentRoot))
		if hasUnsafeCaddyChars(docRoot) {
			return "", fmt.Errorf("invalid document_root for Caddyfile")
		}
		switch s.RuntimeType {
		case "php":
			rtVer := strings.TrimSpace(s.RuntimeVersion)
			if rtVer == "" {
				rtVer = "8.3"
			}
			if !phpChannel.MatchString(rtVer) {
				return "", fmt.Errorf("invalid runtime_version for Caddyfile: %q", s.RuntimeVersion)
			}
			if fallback, fErr := validateCaddyToken("php_proxy_fallback", s.PHPProxyFallback); fErr == nil && fallback != "" {
				fmt.Fprintf(&b, "\treverse_proxy %s {\n\t\theader_up Host {host}\n\t\theader_up X-Real-IP {remote_host}\n\t\theader_up X-Forwarded-Proto {scheme}\n\t}\n", fallback)
			} else {
				// Cross-platform TulparOS Dynamic Multi-PHP FastCGI Process Pool Manager (Windows & Linux)
				basePort := FastCGIPortForChannel(rtVer)
				fmt.Fprintf(&b, "\troot * %q\n", docRoot)
				fmt.Fprintf(&b, "\tphp_fastcgi 127.0.0.1:%d 127.0.0.1:%d {\n\t\t# PHP %s FastCGI Pool\n\t}\n", basePort, basePort+1, rtVer)
				b.WriteString("\tfile_server\n")
			}
		case "node", "python", "proxy":
			target, err := validateCaddyToken("proxy_target", s.ProxyTarget)
			if err != nil {
				return "", err
			}
			if target == "" {
				target = "127.0.0.1:3000"
			}
			fmt.Fprintf(&b, "\treverse_proxy %s\n", target)
		default: // static
			fmt.Fprintf(&b, "\troot * %q\n", docRoot)
			b.WriteString("\ttry_files {path} /index.html\n")
			b.WriteString("\tfile_server\n")
		}
	}

	b.WriteString("}")
	rendered := b.String()

	if d.bus != nil {
		filtered, _ := d.bus.ApplyFilters(ctx, "webserver.site_config.filter", rendered, map[string]any{
			"domain":  s.Domain,
			"runtime": s.RuntimeType,
		})
		if str, ok := filtered.(string); ok {
			rendered = str
		}
	}

	return rendered, nil
}
