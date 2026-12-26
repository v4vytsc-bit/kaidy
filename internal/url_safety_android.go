//go:build android

package internal

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

)

var (
	safeWebClientOnce         sync.Once
	safeWebHTTPClient         *http.Client
	productionSharedTransport http.RoundTripper
)

func newPSLCookieJar() http.CookieJar {
	jar, err := cookiejar.New(nil)
	if err != nil {
		// New only fails on a nil PSL; publicsuffix.List is non-nil.
		jar, _ = cookiejar.New(nil)
	}
	return jar
}

// isBlockedPublicIP reports whether ip is a loopback, private, link-local,
// carrier-grade-NAT, multicast, or otherwise non-public destination. Remote
// pages and custom sources must not be able to probe local services.
func isBlockedPublicIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return true
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || !ip.IsGlobalUnicast() {
		return true
	}
	for _, prefix := range []string{
		"100.64.0.0/10", // carrier-grade NAT
		"192.0.0.0/24",  // IETF protocol assignments
		"198.18.0.0/15", // benchmarking
		"0.0.0.0/8",     // "this network"
	} {
		if p, err := netip.ParsePrefix(prefix); err == nil && p.Contains(ip) {
			return true
		}
	}
	return false
}

// parseLooseIPv4 parses legacy inet_aton forms (127.1, 0177.0.0.1,
// 0x7f000001, 2130706433) that browsers/resolvers accept but netip.ParseAddr
// rejects. numeric reports whether the host looked like a numeric IPv4 form;
// valid reports whether it was well-formed. Numeric-looking malformed hosts
// are treated as blocked (fail closed).
func parseLooseIPv4(host string) (addr netip.Addr, numeric bool, valid bool) {
	h := strings.TrimSpace(host)
	if h == "" {
		return netip.Addr{}, false, false
	}
	parts := strings.Split(h, ".")
	if len(parts) < 1 || len(parts) > 4 {
		allNumeric := len(parts) > 4
		for _, part := range parts {
			if !isNumericIPv4Part(part) {
				allNumeric = false
				break
			}
		}
		return netip.Addr{}, allNumeric, false
	}
	vals := make([]uint64, len(parts))
	for i, part := range parts {
		if !isNumericIPv4Part(part) {
			return netip.Addr{}, false, false
		}
		if part == "" {
			return netip.Addr{}, true, false
		}
		base := 10
		digits := part
		if len(part) > 2 && (strings.HasPrefix(part, "0x") || strings.HasPrefix(part, "0X")) {
			base = 16
			digits = part[2:]
		} else if len(part) > 1 && part[0] == '0' {
			base = 8
			digits = part[1:]
		}
		v, err := strconv.ParseUint(digits, base, 32)
		if err != nil {
			return netip.Addr{}, true, false
		}
		vals[i] = v
	}
	var value uint64
	switch len(vals) {
	case 1:
		if vals[0] > 0xffffffff {
			return netip.Addr{}, true, false
		}
		value = vals[0]
	case 2:
		if vals[0] > 0xff || vals[1] > 0xffffff {
			return netip.Addr{}, true, false
		}
		value = vals[0]<<24 | vals[1]
	case 3:
		if vals[0] > 0xff || vals[1] > 0xff || vals[2] > 0xffff {
			return netip.Addr{}, true, false
		}
		value = vals[0]<<24 | vals[1]<<16 | vals[2]
	case 4:
		for _, v := range vals {
			if v > 0xff {
				return netip.Addr{}, true, false
			}
		}
		value = vals[0]<<24 | vals[1]<<16 | vals[2]<<8 | vals[3]
	}
	if value > 0xffffffff {
		return netip.Addr{}, true, false
	}
	return netip.AddrFrom4([4]byte{
		byte(value >> 24), byte(value >> 16), byte(value >> 8), byte(value),
	}), true, true
}

func isNumericIPv4Part(part string) bool {
	if part == "" {
		return true
	}
	if len(part) > 2 && (strings.HasPrefix(part, "0x") || strings.HasPrefix(part, "0X")) {
		for _, r := range part[2:] {
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
				return false
			}
		}
		return true
	}
	for _, r := range part {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isBlockedNetworkHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	h = strings.TrimPrefix(h, "[")
	h = strings.TrimSuffix(h, "]")
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") ||
		strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".internal") ||
		strings.HasSuffix(h, ".home.arpa") || strings.HasSuffix(h, ".lan") {
		return true
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		return isBlockedPublicIP(addr)
	}
	if addr, numeric, ok := parseLooseIPv4(h); numeric {
		return !ok || isBlockedPublicIP(addr)
	}
	return false
}

// validatePublicHTTPURL validates that raw is an http(s) URL with a host and
// no embedded credentials, and that a literal IP target is publicly routable.
// DNS hostnames are validated at dial time by the safe transport.
func validatePublicHTTPURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("empty URL")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	if strings.TrimSpace(parsed.Hostname()) == "" {
		return fmt.Errorf("URL missing host")
	}
	if parsed.User != nil {
		return fmt.Errorf("URL must not contain credentials")
	}
	if isBlockedNetworkHost(parsed.Hostname()) {
		return fmt.Errorf("URL targets a private or local network address")
	}
	return nil
}

// lookupPublicHostIPs resolves hostnames for the public-network checks. It is
// a variable so offline tests can exercise DNS-rebinding cases without relying
// on real DNS.
var lookupPublicHostIPs = net.DefaultResolver.LookupIPAddr

// resolvePublicTargetAddr resolves host and returns one address that passed the
// public-network policy. Callers that open their own connection (the render
// proxy) must dial the returned address directly so a second DNS lookup cannot
// be rebound to a private target.
func resolvePublicTargetAddr(ctx context.Context, host string) (netip.Addr, error) {
	h := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "["), "]")
	h = strings.TrimSuffix(h, "]")
	if addr, err := netip.ParseAddr(h); err == nil {
		if isBlockedPublicIP(addr) {
			return netip.Addr{}, fmt.Errorf("address %s is not publicly routable", addr)
		}
		return addr.Unmap(), nil
	}
	if addr, numeric, ok := parseLooseIPv4(h); numeric {
		if !ok || isBlockedPublicIP(addr) {
			return netip.Addr{}, fmt.Errorf("host %q resolves to a private or invalid address", host)
		}
		return addr.Unmap(), nil
	}
	if isBlockedNetworkHost(h) {
		return netip.Addr{}, fmt.Errorf("host %q is private or local", host)
	}
	ips, err := lookupPublicHostIPs(ctx, h)
	if err != nil {
		return netip.Addr{}, err
	}
	if len(ips) == 0 {
		return netip.Addr{}, fmt.Errorf("host %q resolved to no addresses", host)
	}
	var chosen netip.Addr
	for _, candidate := range ips {
		addr, ok := netip.AddrFromSlice(candidate.IP)
		if !ok || isBlockedPublicIP(addr) {
			return netip.Addr{}, fmt.Errorf("host %q resolves to a private or local address", host)
		}
		if !chosen.IsValid() {
			chosen = addr.Unmap()
		}
	}
	if !chosen.IsValid() {
		return netip.Addr{}, fmt.Errorf("host %q resolved to no usable addresses", host)
	}
	return chosen, nil
}

func resolvePublicHost(ctx context.Context, host string) error {
	_, err := resolvePublicTargetAddr(ctx, host)
	return err
}

// dialPublicTarget resolves addr once, applies the public-network policy and
// dials that exact IP. It closes the DNS-rebinding window between a policy
// check and the connection.
func dialPublicTarget(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ip, err := resolvePublicTargetAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
}

// validatePublicStreamTarget validates a stream URL that is about to be
// handed to mpv or the downloader. Unlike validatePublicHTTPURL it also
// resolves DNS hostnames, so a remote API cannot point playback at a private
// service through a hostname that resolves to loopback/RFC1918 space.
func validatePublicStreamTarget(raw string) error {
	if err := validatePublicHTTPURL(raw); err != nil {
		return err
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := resolvePublicHost(ctx, parsed.Hostname()); err != nil {
		return fmt.Errorf("stream host %q is not publicly reachable: %w", parsed.Hostname(), err)
	}
	return nil
}

func newSafeWebHTTPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			addr, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"))
			if err != nil || isBlockedPublicIP(addr) {
				return fmt.Errorf("blocked non-public network destination %q", address)
			}
			return nil
		},
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		MaxIdleConnsPerHost:   5,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &http.Client{
		Transport: &safeRoundTripper{base: transport},
		Timeout:   15 * time.Second,
		Jar:       newPSLCookieJar(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			if err := validatePublicHTTPURL(req.URL.String()); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}

func getSafeWebHTTPClient() *http.Client {
	safeWebClientOnce.Do(func() {
		safeWebHTTPClient = newSafeWebHTTPClient()
	})
	return safeWebHTTPClient
}

type safeRoundTripper struct {
	base http.RoundTripper
}

func (t *safeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("nil request URL")
	}
	if err := validatePublicHTTPURL(req.URL.String()); err != nil {
		return nil, err
	}
	ctx := req.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if err := resolvePublicHost(ctx, req.URL.Hostname()); err != nil {
		return nil, fmt.Errorf("blocked fetch to %s: %w", req.URL.Hostname(), err)
	}
	return t.base.RoundTrip(req)
}

// isProductionSharedClient reports whether client is the package's default
// network client. Tests replace sharedHTTPClient with local fixtures; those
// explicitly trusted clients must keep working against loopback servers.
func isProductionSharedClient(client *http.Client) bool {
	if client == nil {
		return false
	}
	if sharedHTTPClient != nil && client == sharedHTTPClient {
		return true
	}
	if productionSharedTransport != nil && client.Transport == productionSharedTransport {
		return true
	}
	return safeWebHTTPClient != nil && client == safeWebHTTPClient
}

// safeClientFor returns client unchanged unless it is the production shared
// client, in which case the hardened public-network client is used.
func safeClientFor(client *http.Client) *http.Client {
	if client == nil || isProductionSharedClient(client) {
		return getSafeWebHTTPClient()
	}
	return client
}

// httpClientWithTimeout derives a client from sharedHTTPClient while
// preserving the hardened production transport, redirect policy, and cookie
// jar. Explicit loopback fixture clients injected by tests keep working.
func httpClientWithTimeout(timeout time.Duration) *http.Client {
	base := sharedHTTPClient
	if base == nil || isProductionSharedClient(base) {
		client := *getSafeWebHTTPClient()
		if timeout > 0 {
			client.Timeout = timeout
		}
		return &client
	}
	client := *base
	if timeout > 0 {
		client.Timeout = timeout
	}
	return &client
}

// providerHTTPClient is the client handed to bundled streaming providers.
// Production providers resolve untrusted stream URLs and manifest segments,
// so they must use the hardened public-network transport, while keeping the
// shared provider cookie jar (Animepahe session cookies). Tests that inject
// their own sharedHTTPClient keep their loopback fixture client.
func providerHTTPClient() *http.Client {
	base := sharedHTTPClient
	if base == nil {
		return getSafeWebHTTPClient()
	}
	if !isProductionSharedClient(base) {
		return base
	}
	safe := getSafeWebHTTPClient()
	if base.Jar == nil || safe.Jar == base.Jar {
		return safe
	}
	return &http.Client{
		Transport:     safe.Transport,
		CheckRedirect: safe.CheckRedirect,
		Timeout:       safe.Timeout,
		Jar:           base.Jar,
	}
}
