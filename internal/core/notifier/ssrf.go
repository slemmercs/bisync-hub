package notifier

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

var (
	errOutboundBlockedAddr = errors.New("blocked outbound address")
	cgnatPrefix            = netip.MustParsePrefix("100.64.0.0/10")
)

type lookupIPAddrFunc func(ctx context.Context, host string) ([]net.IPAddr, error)

// allowPrivateWebhookURLs returns true only when ALLOW_PRIVATE_WEBHOOK_URLS is explicitly enabled.
// Defaults to false (fail-closed SSRF protection). Link-local, metadata, unspecified, and multicast
// addresses remain unconditionally blocked even when enabled.
func allowPrivateWebhookURLs() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("ALLOW_PRIVATE_WEBHOOK_URLS")))
	return v == "true" || v == "1"
}

func isAlwaysBlockedIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return true
	}
	return addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsUnspecified() ||
		addr.IsMulticast()
}

func isPrivateOrLoopbackIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate() || cgnatPrefix.Contains(addr)
}

func isBlockedOutboundAddr(addr netip.Addr, allowPrivate bool) bool {
	addr = addr.Unmap()
	if isAlwaysBlockedIP(addr) {
		return true
	}
	if !allowPrivate && isPrivateOrLoopbackIP(addr) {
		return true
	}
	return false
}

// parseNonCanonicalIPv4 parses decimal, octal, hex, and shortened dotted-quad IPv4 literals
// (e.g. 2852039166, 0251.0376.0251.0376, 0xa9fea9fe, 127.1) that netip.ParseAddr rejects.
func parseNonCanonicalIPv4(host string) (netip.Addr, bool) {
	parts := strings.Split(host, ".")
	if len(parts) < 1 || len(parts) > 4 {
		return netip.Addr{}, false
	}
	vals := make([]uint32, len(parts))
	for i, part := range parts {
		if part == "" {
			return netip.Addr{}, false
		}
		v, err := strconv.ParseUint(part, 0, 32)
		if err != nil {
			return netip.Addr{}, false
		}
		vals[i] = uint32(v) // #nosec G115 -- bitSize=32 guarantees v fits in uint32
	}

	var ip32 uint32
	switch len(vals) {
	case 1:
		ip32 = vals[0]
	case 2:
		if vals[0] > 0xff || vals[1] > 0xffffff {
			return netip.Addr{}, false
		}
		ip32 = vals[0]<<24 | vals[1]
	case 3:
		if vals[0] > 0xff || vals[1] > 0xff || vals[2] > 0xffff {
			return netip.Addr{}, false
		}
		ip32 = vals[0]<<24 | vals[1]<<16 | vals[2]
	case 4:
		for _, v := range vals {
			if v > 0xff {
				return netip.Addr{}, false
			}
		}
		ip32 = vals[0]<<24 | vals[1]<<16 | vals[2]<<8 | vals[3]
	}
	b := [4]byte{byte(ip32 >> 24), byte(ip32 >> 16), byte(ip32 >> 8), byte(ip32)}
	return netip.AddrFrom4(b), true
}

func parseHostIP(host string) (netip.Addr, bool) {
	trimmed := strings.Trim(strings.TrimSpace(host), "[]")
	if trimmed == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap(), true
	}
	return parseNonCanonicalIPv4(trimmed)
}

func safeDialContext(allowPrivate bool, lookupIP lookupIPAddrFunc) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if lookupIP == nil {
		lookupIP = net.DefaultResolver.LookupIPAddr
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid outbound address")
		}

		var candidates []netip.Addr
		if ip, ok := parseHostIP(host); ok {
			candidates = []netip.Addr{ip}
		} else {
			resolved, err := lookupIP(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("failed to resolve outbound host")
			}
			if len(resolved) == 0 {
				return nil, fmt.Errorf("outbound host resolved to no addresses")
			}
			candidates = make([]netip.Addr, 0, len(resolved))
			for _, ipAddr := range resolved {
				parsed, ok := netip.AddrFromSlice(ipAddr.IP)
				if !ok {
					return nil, errOutboundBlockedAddr
				}
				candidates = append(candidates, parsed.Unmap())
			}
		}

		for _, ip := range candidates {
			if isBlockedOutboundAddr(ip, allowPrivate) {
				return nil, errOutboundBlockedAddr
			}
		}

		return dialer.DialContext(ctx, network, net.JoinHostPort(candidates[0].String(), port))
	}
}

func newSafeOutboundHTTPClient(timeout time.Duration, allowPrivate bool, lookupIP lookupIPAddrFunc) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         safeDialContext(allowPrivate, lookupIP),
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        10,
			IdleConnTimeout:     30 * time.Second,
			TLSHandshakeTimeout: 5 * time.Second,
		},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
