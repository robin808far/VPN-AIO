package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// REALITY target probing, in the style of 3x-ui's target scanner: dial a TLS
// endpoint, read back what the handshake negotiated (version, ALPN, key share,
// certificate, chain size, latency) and judge feasibility — REALITY needs a
// target that speaks TLS 1.3 over X25519, which is exactly what a forced
// X25519 handshake proves here.

const (
	realityScanTimeout = 5 * time.Second
	// Upper bound on hosts probed from one CIDR, so a /8 typed by mistake
	// cannot turn the panel into a scanner fleet.
	realityMaxScanHosts = 256
	// Concurrent probes during a Find Targets run.
	realityScanWorkers = 16
	// Hard ceiling on outbound TLS attempts, including curve retries and SAN
	// re-probes, for one Find Targets request.
	realityScanProbeBudget = 512
	// Only a bounded number of independent scans may occupy resolver/worker
	// goroutines at once. Additional requests fail fast instead of queueing.
	realityMaxConcurrentScans = 4
)

var (
	ErrRealityScanBusy        = errors.New("REALITY scanner is busy")
	ErrRealityScanProbeBudget = errors.New("REALITY scan probe budget exhausted")
	realityScanPermits        = make(chan struct{}, realityMaxConcurrentScans)
	realityDialPermits        = make(chan struct{}, realityScanWorkers)
)

type realityProbeBudget struct{ remaining atomic.Int32 }

func newRealityProbeBudget(limit int) *realityProbeBudget {
	budget := &realityProbeBudget{}
	budget.remaining.Store(int32(limit))
	return budget
}

func (budget *realityProbeBudget) take() bool {
	for remaining := budget.remaining.Load(); remaining > 0; remaining = budget.remaining.Load() {
		if budget.remaining.CompareAndSwap(remaining, remaining-1) {
			return true
		}
	}
	return false
}

func beginRealityScan(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case realityScanPermits <- struct{}{}:
		return func() { <-realityScanPermits }, nil
	default:
		return nil, ErrRealityScanBusy
	}
}

// Common destinations REALITY is known to work behind, probed when the
// operator leaves the scanner box empty (mirrors 3x-ui's candidate list).
var realityCandidateTargets = []string{
	"www.cloudflare.com",
	"dl.google.com",
	"www.google.com",
	"www.youtube.com",
	"www.amazon.com",
	"aws.amazon.com",
	"www.microsoft.com",
	"www.apple.com",
	"www.samsung.com",
	"www.sony.com",
	"www.nvidia.com",
	"www.amd.com",
	"www.intel.com",
	"www.aliexpress.com",
	"www.tesla.com",
	"www.visa.com",
	"www.paypal.com",
	"www.linkedin.com",
	"www.reddit.com",
	"www.spotify.com",
}

// RealityScanResult is one probed destination. It is the payload of both the
// single-target scan (Scan button) and each row of the target finder.
type RealityScanResult struct {
	Target        string   `json:"target"`
	Feasible      bool     `json:"feasible"`
	SNI           string   `json:"sni"`
	SNITested     bool     `json:"sniTested"`
	SNICandidates []string `json:"sniCandidates"` // usable SAN hints, not proof of a handshake
	TLSVersion    string   `json:"tlsVersion"`
	ALPN          string   `json:"alpn"`
	KeyExchange   string   `json:"keyExchange"`
	Certificate   string   `json:"certificate"`
	Issuer        string   `json:"issuer"`
	CertExpires   string   `json:"certExpires"`
	CertChain     int      `json:"certChain"`
	LatencyMs     int64    `json:"latencyMs"`
	ServerNames   []string `json:"serverNames"` // legacy SAN list; names are not all verified
	Error         string   `json:"error"`
}

// normalizeRealityTarget splits "host", "host:port" or a URL-ish form into a
// dialable host and port. A bare host means 443, like the examples in the form.
func normalizeRealityTarget(raw string) (host, port string, err error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2048 || strings.Contains(raw, "%") {
		return "", "", fmt.Errorf("invalid target")
	}
	raw = strings.TrimPrefix(raw, "https://")
	raw = strings.TrimPrefix(raw, "http://")
	host0, _, hasPath := strings.Cut(raw, "/")
	if hasPath {
		raw = host0
	}
	if raw == "" {
		return "", "", fmt.Errorf("target is empty")
	}
	port = "443"
	if h, p, splitErr := net.SplitHostPort(raw); splitErr == nil {
		pNum, pErr := strconv.Atoi(p)
		if pErr != nil || pNum < 1 || pNum > 65535 {
			return "", "", fmt.Errorf("invalid port %q", p)
		}
		host, port = h, strconv.Itoa(pNum)
	} else {
		host = raw
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = host[1 : len(host)-1]
		}
	}
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		return ip.Unmap().String(), port, nil
	}
	host, err = normalizeRealityServerName(host)
	if err != nil {
		return "", "", fmt.Errorf("invalid target hostname")
	}
	return host, port, nil
}

// probe performs TLS handshake inspection against a prepared, pinned address.
// The X25519 preference is forced
// so a successful TLS 1.3 handshake certifies the exact key exchange REALITY
// requires; servers that refuse X25519 fail the probe and are reported
// infeasible with the handshake error attached.
func (s realityScanner) probe(ctx context.Context, destination realityScanDestination, sni string, budget *realityProbeBudget) *RealityScanResult {
	res := &RealityScanResult{Target: destination.target(), SNI: sni}
	ctx, cancel := context.WithTimeout(ctx, realityScanTimeout)
	defer cancel()

	dial := func(curves []tls.CurveID) (*tls.Conn, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !budget.take() {
			return nil, ErrRealityScanProbeBudget
		}
		select {
		case realityDialPermits <- struct{}{}:
			defer func() { <-realityDialPermits }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		cfg := &tls.Config{
			ServerName: sni,
			// This is handshake/chain inspection only. Feasibility does not
			// assert certificate trust, hostname validity or REALITY acceptance.
			InsecureSkipVerify: true,
			NextProtos:         []string{"h2", "http/1.1"},
			MinVersion:         tls.VersionTLS12,
		}
		if curves != nil {
			cfg.CurvePreferences = curves
		}
		start := time.Now()
		raw, err := s.dialContext(ctx, "tcp", destination.address())
		if err != nil {
			return nil, err
		}
		if deadline, ok := ctx.Deadline(); ok {
			if err := raw.SetDeadline(deadline); err != nil {
				_ = raw.Close()
				return nil, err
			}
		}
		conn := tls.Client(raw, cfg)
		if err := conn.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return nil, err
		}
		res.LatencyMs = time.Since(start).Milliseconds()
		return conn, nil
	}

	conn, err := dial([]tls.CurveID{tls.X25519})
	if err != nil {
		if errors.Is(err, ErrRealityScanProbeBudget) || ctx.Err() != nil {
			res.Error = err.Error()
			return res
		}
		// Retry without a curve preference so a server that only negotiates
		// other groups still gets its chain reported, just not "Feasible".
		conn, err = dial(nil)
		if err != nil {
			res.Error = err.Error()
			return res
		}
	} else {
		res.KeyExchange = "X25519"
	}
	defer conn.Close()

	state := conn.ConnectionState()
	res.SNITested = sni != "" && state.HandshakeComplete
	res.TLSVersion = tlsVersionName(state.Version)
	res.ALPN = state.NegotiatedProtocol
	if len(state.PeerCertificates) == 0 {
		res.Error = "no certificate presented"
		return res
	}
	certs := state.PeerCertificates
	leaf := certs[0]
	res.Certificate = leaf.Subject.CommonName
	if org := leaf.Subject.Organization; len(org) > 0 {
		res.Certificate = strings.TrimSpace(res.Certificate + " (" + org[0] + ")")
	}
	res.Issuer = leaf.Issuer.CommonName
	res.CertExpires = leaf.NotAfter.UTC().Format("2006-01-02 15:04")
	for _, c := range certs {
		res.CertChain += len(c.Raw)
	}
	res.ServerNames = append(res.ServerNames, leaf.DNSNames...)
	res.SNICandidates = realitySNICandidates(res.ServerNames)

	// REALITY feasibility: TLS 1.3 with the forced-X25519 handshake proven
	// above — the pair a REALITY steal-yourself target needs.
	res.Feasible = state.Version == tls.VersionTLS13 && res.KeyExchange != ""
	return res
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS10:
		return "1.0"
	case tls.VersionTLS11:
		return "1.1"
	case tls.VersionTLS12:
		return "1.2"
	case tls.VersionTLS13:
		return "1.3"
	}
	return ""
}

// ScanRealityTarget validates one operator-typed destination for the Target
// field, its SNI defaulting to the host itself. An explicitly selected SNI is
// passed through so the probe tests the same fronting name the form will save.
func (s *ServerService) ScanRealityTarget(target string, requestedSNI ...string) (*RealityScanResult, error) {
	return s.ScanRealityTargetContext(context.Background(), target, requestedSNI...)
}

func (s *ServerService) ScanRealityTargetContext(ctx context.Context, target string, requestedSNI ...string) (*RealityScanResult, error) {
	return newRealityScanner(nil, nil).scan(ctx, target, requestedSNI...)
}

func (s realityScanner) scan(ctx context.Context, target string, requestedSNI ...string) (*RealityScanResult, error) {
	release, err := beginRealityScan(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	host, port, err := normalizeRealityTarget(target)
	if err != nil {
		return nil, err
	}
	sni := host
	if _, err := netip.ParseAddr(host); err == nil {
		sni = "" // certificates for IPs come back via SANs, not SNI
	}
	if len(requestedSNI) > 0 && strings.TrimSpace(requestedSNI[0]) != "" {
		sni, err = normalizeRealityServerName(requestedSNI[0])
		if err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, realityScanTimeout)
	defer cancel()
	destination, err := s.prepare(ctx, host, port)
	if err != nil {
		return nil, err
	}
	result := s.probe(ctx, destination, sni, newRealityProbeBudget(2))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return result, nil
}

// FindRealityTargets probes many destinations at once: an empty query walks
// the common-candidate list, a domain is tried bare and with www., and an IP
// or CIDR is swept on 443 and its first usable SAN is re-probed as the SNI.
func (s *ServerService) FindRealityTargets(query string) ([]*RealityScanResult, error) {
	return s.FindRealityTargetsContext(context.Background(), query)
}

func (s *ServerService) FindRealityTargetsContext(ctx context.Context, query string) ([]*RealityScanResult, error) {
	return newRealityScanner(nil, nil).find(ctx, query)
}

func (s realityScanner) find(ctx context.Context, query string) ([]*RealityScanResult, error) {
	release, err := beginRealityScan(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	type job struct {
		host, port, sni string
		discover        bool
	}

	var jobs []job
	query = strings.TrimSpace(query)
	switch {
	case query == "":
		for _, t := range realityCandidateTargets {
			jobs = append(jobs, job{host: t, port: "443", sni: t})
		}
	case strings.Contains(query, "/"):
		network, err := netip.ParsePrefix(query)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q", query)
		}
		bits, total := network.Bits(), network.Addr().BitLen()
		if total-bits > 8 {
			return nil, fmt.Errorf("range /%d too large, scan at most %d hosts (use a /%d or smaller)",
				bits, realityMaxScanHosts, total-8)
		}
		for ip, count := network.Masked().Addr(), 0; count < 1<<(total-bits); ip, count = ip.Next(), count+1 {
			jobs = append(jobs, job{host: ip.Unmap().String(), port: "443", discover: true})
		}
	default:
		host, port, err := normalizeRealityTarget(query)
		if err != nil {
			return nil, err
		}
		if _, err := netip.ParseAddr(host); err == nil {
			jobs = append(jobs, job{host: host, port: port, discover: true})
			break
		}
		jobs = append(jobs, job{host: host, port: port, sni: host})
		if !strings.HasPrefix(host, "www.") {
			jobs = append(jobs, job{host: "www." + host, port: port, sni: "www." + host})
		}
	}

	results := make([]*RealityScanResult, len(jobs))
	destinations := make([]realityScanDestination, len(jobs))
	prepareErrors := make([]error, len(jobs))
	budget := newRealityProbeBudget(realityScanProbeBudget)
	// Finish all resolution/policy checks before the first dial. In particular,
	// a CIDR cannot start a partially permitted sweep.
	runRealityScanJobs(ctx, len(jobs), func(i int) {
		j := jobs[i]
		destinations[i], prepareErrors[i] = s.prepare(ctx, j.host, j.port)
		if prepareErrors[i] != nil {
			results[i] = &RealityScanResult{Target: net.JoinHostPort(j.host, j.port), Error: prepareErrors[i].Error()}
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if query != "" {
		for i, err := range prepareErrors {
			if err != nil && (i == 0 || strings.Contains(query, "/")) {
				return nil, err
			}
		}
	}
	runRealityScanJobs(ctx, len(jobs), func(i int) {
		if prepareErrors[i] != nil {
			return
		}
		probeCtx, cancel := context.WithTimeout(ctx, realityScanTimeout)
		defer cancel()
		res := s.probe(probeCtx, destinations[i], jobs[i].sni, budget)
		if jobs[i].discover && res.Error == "" && len(res.SNICandidates) > 0 && probeCtx.Err() == nil {
			// A SAN is only a hint until a second handshake with that exact SNI
			// completes. Reuse the same numeric destination, not candidate DNS.
			discoveryCandidates := res.SNICandidates
			res = s.probe(probeCtx, destinations[i], discoveryCandidates[0], budget)
			if res.Error != "" {
				res.SNICandidates = discoveryCandidates
			}
		}
		results[i] = res
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	sort.Slice(results, func(a, b int) bool {
		if results[a].Feasible != results[b].Feasible {
			return results[a].Feasible
		}
		return results[a].LatencyMs < results[b].LatencyMs
	})
	return results, nil
}

func runRealityScanJobs(ctx context.Context, count int, work func(int)) {
	indices := make(chan int)
	var wg sync.WaitGroup
	for worker := 0; worker < realityScanWorkers && worker < count; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range indices {
				if ctx.Err() != nil {
					return
				}
				work(i)
			}
		}()
	}
schedule:
	for i := 0; i < count; i++ {
		select {
		case <-ctx.Done():
			break schedule
		case indices <- i:
		}
	}
	close(indices)
	wg.Wait()
}
