package service

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
)

type realityLookupFunc func(context.Context, string, string) ([]netip.Addr, error)
type realityDialFunc func(context.Context, string, string) (net.Conn, error)

// Each scan owns its network dependencies. There is no mutable global hook,
// and callers cannot replace the resolver or dialer on ServerService.
type realityScanner struct {
	lookupNetIP realityLookupFunc
	dialContext realityDialFunc
}

func newRealityScanner(lookup realityLookupFunc, dial realityDialFunc) realityScanner {
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	if dial == nil {
		dial = (&net.Dialer{Timeout: realityScanTimeout}).DialContext
	}
	return realityScanner{lookupNetIP: lookup, dialContext: dial}
}

// A destination is only constructed after every answer in the single lookup
// has passed policy. Both TLS curve attempts and SAN re-probes reuse this IP.
type realityScanDestination struct {
	host, port string
	ip         netip.Addr
}

func (d realityScanDestination) target() string {
	return net.JoinHostPort(d.host, d.port)
}

func (d realityScanDestination) address() string {
	return net.JoinHostPort(d.ip.String(), d.port)
}

func (s realityScanner) prepare(ctx context.Context, host, port string) (realityScanDestination, error) {
	destination := realityScanDestination{host: host, port: port}
	if err := ctx.Err(); err != nil {
		return destination, err
	}
	if strings.Contains(host, "%") {
		return destination, fmt.Errorf("scoped target addresses are not allowed")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if !realityPublicAddress(ip) {
			return destination, fmt.Errorf("target must be a public Internet address")
		}
		destination.host, destination.ip = ip.String(), ip
		return destination, nil
	}
	name, err := normalizeRealityServerName(host)
	if err != nil {
		return destination, fmt.Errorf("invalid target hostname")
	}
	destination.host = name
	resolveCtx, cancel := context.WithTimeout(ctx, realityScanTimeout)
	defer cancel()
	addresses, err := s.lookupNetIP(resolveCtx, "ip", name)
	if resolveCtx.Err() != nil {
		return destination, resolveCtx.Err()
	}
	if err != nil {
		return destination, fmt.Errorf("resolve target: %w", err)
	}
	if len(addresses) == 0 {
		return destination, fmt.Errorf("target has no IP addresses")
	}
	for _, ip := range addresses {
		// Unmap before applying IPv4 policy; a zone is prohibited even on an
		// otherwise public IPv6 address returned by a custom resolver.
		if ip.Zone() != "" || !realityPublicAddress(ip.Unmap()) {
			return destination, fmt.Errorf("target must resolve only to public Internet addresses")
		}
	}
	// Prefer the resolver's first answer, but never resolve again or fall back
	// to the hostname if this numeric destination refuses a connection.
	destination.ip = addresses[0].Unmap()
	return destination, nil
}

func realityPublicAddress(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip.Is4() {
		// IsGlobalUnicast includes several special-use networks. Deliberately
		// reject their complete prefixes, including special anycast exceptions.
		for _, prefix := range [...]string{
			"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
			"169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24",
			"192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15",
			"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
			// Azure's host-node virtual IP reaches platform WireServer/DNS,
			// despite its public address and exemption from user-defined routes.
			// https://learn.microsoft.com/en-us/azure/virtual-network/what-is-ip-address-168-63-129-16
			"168.63.129.16/32",
		} {
			if netip.MustParsePrefix(prefix).Contains(ip) {
				return false
			}
		}
		return true
	}
	// Conservatively restrict IPv6 to global unicast space. This excludes
	// NAT64/translation, discard-only, ULA, site/link-local and multicast space.
	if !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range [...]string{
		"2001::/23",     // IETF special use, including Teredo, benchmarking and ORCHID
		"2001:db8::/32", // documentation
		"2002::/16",     // 6to4 can encode a prohibited IPv4 destination
		"3ffe::/16",     // retired 6bone allocation, now reserved
		"3fff::/20",     // documentation
	} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	return true
}

// TLS suppresses IP SNI and removes a terminal dot on the wire. Normalize here
// so the returned SNI is exactly the DNS name sent in ClientHello. IDNs must be
// supplied in their ASCII form; wildcards are certificate patterns, not SNI.
func normalizeRealityServerName(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if len(name) == 0 || len(name) > 253 {
		return "", fmt.Errorf("SNI must be a DNS name of at most 253 bytes")
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return "", fmt.Errorf("SNI must be a DNS name, not an IP address")
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("SNI contains an invalid DNS label")
		}
		for _, c := range label {
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return "", fmt.Errorf("SNI contains an invalid DNS label")
			}
		}
	}
	return name, nil
}

func realitySNICandidates(names []string) []string {
	var candidates []string
	seen := make(map[string]bool)
	for _, raw := range names {
		name, err := normalizeRealityServerName(raw)
		if err == nil && !seen[name] {
			seen[name] = true
			candidates = append(candidates, name)
		}
	}
	return candidates
}
