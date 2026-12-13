package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var (
	cgnatPrefix  = netip.MustParsePrefix("100.64.0.0/10")
	awsIMDSv6    = netip.MustParseAddr("fd00:ec2::254")
	ipv4ZeroNet  = netip.MustParsePrefix("0.0.0.0/8")
	ipv4Bcast    = netip.MustParseAddr("255.255.255.255")
	testNet1     = netip.MustParsePrefix("192.0.2.0/24")
	benchmarkNet = netip.MustParsePrefix("198.18.0.0/15")
)

// IsBlockedAddr returns true when addr should not be reached by outbound/proxy requests.
// Cloud metadata and link-local addresses are always blocked; when allowPrivate is false,
// loopback, RFC1918 private, ULA, CGNAT, and unspecified addresses are also blocked.
func IsBlockedAddr(addr netip.Addr, allowPrivate bool) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()

	// Always block link-local (including 169.254.169.254), multicast, unspecified, broadcast, AWS IPv6 IMDS
	if addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() || addr == awsIMDSv6 || addr == ipv4Bcast {
		return true
	}
	if ipv4ZeroNet.Contains(addr) {
		return true
	}
	if allowPrivate {
		return false
	}
	if addr.IsLoopback() || addr.IsPrivate() || cgnatPrefix.Contains(addr) || benchmarkNet.Contains(addr) || testNet1.Contains(addr) {
		return true
	}
	return false
}

// IsBlockedIP is a convenience wrapper around IsBlockedAddr for net.IP.
func IsBlockedIP(ip net.IP, allowPrivate bool) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return IsBlockedAddr(addr, allowPrivate)
}

// ValidateOutboundURL validates an HTTP/HTTPS URL against SSRF targets and control-character injection.
func ValidateOutboundURL(rawURL string, allowPrivate bool) (*url.URL, error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return nil, errors.New("url is required")
	}
	if strings.ContainsAny(raw, "\r\n\t\x00 ") {
		return nil, errors.New("url contains invalid whitespace or control characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported url scheme %q (only http and https allowed)", u.Scheme)
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return nil, errors.New("url hostname is required")
	}

	// Block well-known metadata hostnames unconditionally
	if host == "metadata.google.internal" || host == "metadata" || host == "instance-data" {
		return nil, fmt.Errorf("blocked metadata host: %s", host)
	}

	if addr, err := netip.ParseAddr(host); err == nil {
		if IsBlockedAddr(addr, allowPrivate) {
			return nil, fmt.Errorf("blocked target IP address: %s", host)
		}
		return u, nil
	}

	if !allowPrivate {
		if host == "localhost" || host == "ip6-localhost" || host == "ip6-loopback" ||
			strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return nil, fmt.Errorf("blocked internal host: %s", host)
		}
	}
	return u, nil
}

// SafeDialContext resolves hostnames and refuses to connect to blocked IPs (defending against DNS rebinding).
func SafeDialContext(allowPrivate bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid dial address %q: %w", addr, err)
		}
		hostLower := strings.ToLower(strings.TrimSpace(host))
		if hostLower == "metadata.google.internal" || hostLower == "metadata" || hostLower == "instance-data" {
			return nil, fmt.Errorf("ssrf blocked: metadata host %s", host)
		}
		if !allowPrivate && (hostLower == "localhost" || strings.HasSuffix(hostLower, ".localhost") || strings.HasSuffix(hostLower, ".local") || strings.HasSuffix(hostLower, ".internal")) {
			return nil, fmt.Errorf("ssrf blocked: internal host %s", host)
		}

		// If literal IP, check directly without DNS
		if parsed, pErr := netip.ParseAddr(hostLower); pErr == nil {
			if IsBlockedAddr(parsed, allowPrivate) {
				return nil, fmt.Errorf("ssrf blocked: disallowed IP %s", parsed.String())
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(parsed.Unmap().String(), port))
		}

		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %s", host)
		}
		var allowed []netip.Addr
		for _, ip := range ips {
			a, ok := netip.AddrFromSlice(ip.IP)
			if !ok || IsBlockedAddr(a, allowPrivate) {
				return nil, fmt.Errorf("ssrf blocked: host %s resolved to disallowed IP %s", host, ip.IP.String())
			}
			allowed = append(allowed, a.Unmap())
		}
		var lastErr error
		for _, a := range allowed {
			conn, dErr := dialer.DialContext(ctx, network, net.JoinHostPort(a.String(), port))
			if dErr == nil {
				return conn, nil
			}
			lastErr = dErr
		}
		return nil, lastErr
	}
}

// NewSafeTransport returns an *http.Transport with SSRF-protected DialContext.
func NewSafeTransport(allowPrivate bool) *http.Transport {
	return &http.Transport{
		Proxy:                 nil, // ignore ambient proxy env vars to prevent SSRF bypass
		DialContext:           SafeDialContext(allowPrivate),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

// NewSafeHTTPClient returns an *http.Client that blocks SSRF targets on initial request and redirects.
func NewSafeHTTPClient(timeout time.Duration, allowPrivate bool) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: NewSafeTransport(allowPrivate),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("stopped after 5 redirects")
			}
			if _, err := ValidateOutboundURL(req.URL.String(), allowPrivate); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}
