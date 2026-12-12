package webstack

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/hooks"
)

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
	IPAddress        string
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
	address := s.Domain
	if !s.SSLEnabled {
		address = "http://" + s.Domain
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by TulparOS CaddyDriver (%s)\n", runtime.GOOS)
	fmt.Fprintf(&b, "%s {\n", address)

	if s.IPAddress != "" && s.IPAddress != "0.0.0.0" {
		fmt.Fprintf(&b, "\tbind %s\n", s.IPAddress)
	}

	if s.SecurityHeaders {
		b.WriteString("\theader {\n")
		b.WriteString("\t\tX-Frame-Options \"SAMEORIGIN\"\n")
		b.WriteString("\t\tX-Content-Type-Options \"nosniff\"\n")
		b.WriteString("\t\tReferrer-Policy \"strict-origin-when-cross-origin\"\n")
		b.WriteString("\t}\n")
	}

	for _, rd := range s.Redirects {
		code := rd.StatusCode
		if code == 0 {
			code = 301
		}
		fmt.Fprintf(&b, "\tredir %s %s %d\n", rd.SourcePath, rd.TargetURL, code)
	}

	if s.MaintenanceMode {
		b.WriteString("\t# Maintenance Mode Active\n")
		b.WriteString("\theader Retry-After 300\n")
		b.WriteString("\trespond \"Service under scheduled maintenance — TulparOS\" 503\n")
	} else {
		docRoot := filepath.ToSlash(s.DocumentRoot)
		switch s.RuntimeType {
		case "php":
			fmt.Fprintf(&b, "\troot * %s\n", docRoot)
			if runtime.GOOS == "windows" {
				// Windows uses TulparOS Dynamic Multi-PHP FastCGI Process Pool Manager (plan.md §11.5 #1)
				basePort := FastCGIPortForChannel(s.RuntimeVersion)
				fmt.Fprintf(&b, "\tphp_fastcgi 127.0.0.1:%d 127.0.0.1:%d {\n\t\t# PHP %s Windows FastCGI Pool\n\t}\n", basePort, basePort+1, s.RuntimeVersion)
			} else {
				fmt.Fprintf(&b, "\tphp_fastcgi unix//run/tulpar-php%s-%s.sock\n", s.RuntimeVersion, s.Domain)
			}
			b.WriteString("\tfile_server\n")
		case "node", "python", "proxy":
			target := s.ProxyTarget
			if target == "" {
				target = "127.0.0.1:3000"
			}
			fmt.Fprintf(&b, "\treverse_proxy %s\n", target)
		default: // static
			fmt.Fprintf(&b, "\troot * %s\n", docRoot)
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
