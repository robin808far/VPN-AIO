package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func realityTestCertificate(t *testing.T, commonName string, names ...string) tls.Certificate {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: commonName},
		DNSNames:     names,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, publicKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: privateKey}
}

// All test traffic stays on loopback. The production address policy is never
// weakened to accommodate a TLS fixture.
func realityTestTLSServer(t *testing.T, cfg *tls.Config) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var connections sync.WaitGroup
	acceptDone := make(chan struct{})
	go func() {
		defer close(acceptDone)
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go func() {
				defer connections.Done()
				defer raw.Close()
				_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
				conn := tls.Server(raw, cfg)
				if err := conn.Handshake(); err != nil {
					return
				}
				var data [1]byte
				if n, err := conn.Read(data[:]); n != 0 || err != io.EOF {
					t.Errorf("scanner sent application data or failed to close: n=%d err=%v", n, err)
				}
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-acceptDone
		connections.Wait()
	})
	return listener.Addr().String()
}

func TestRealityScannerRejectsLoopbackAtPublicEntrypoints(t *testing.T) {
	address := realityTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{realityTestCertificate(t, "target.local", "target.local")},
		NextProtos:   []string{"h2"},
	})
	svc := &ServerService{}
	if _, err := svc.ScanRealityTarget(address); err == nil {
		t.Error("single-target scanner accepted a loopback TLS destination")
	}
	if _, err := svc.FindRealityTargets(address); err == nil {
		t.Error("finder accepted a loopback TLS destination")
	}
}

func TestRealityProbeReportsActualEmptySNI(t *testing.T) {
	hellos := make(chan string, 2)
	address := realityTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{realityTestCertificate(t, "target.local", "target.local")},
		NextProtos:   []string{"h2"},
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			hellos <- hello.ServerName
			return nil, nil
		},
	})
	scanner := newRealityScanner(nil, realityTestPublicDial(t, address))
	result, err := scanner.scan(context.Background(), "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Feasible {
		t.Fatalf("TLS fixture did not complete: %+v", result)
	}
	if got := <-hellos; got != "" {
		t.Fatalf("wire SNI=%q, want empty", got)
	}
	if result.SNI != "" {
		t.Fatalf("result claimed untested SNI %q after an empty-SNI ClientHello", result.SNI)
	}
	if result.SNITested || !reflect.DeepEqual(result.SNICandidates, []string{"target.local"}) {
		t.Fatalf("discovered SAN must remain a candidate: %+v", result)
	}
}

func realityTestPublicDial(t *testing.T, localAddress string) func(context.Context, string, string) (net.Conn, error) {
	t.Helper()
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			t.Errorf("dial address is not host:port: %q", address)
			return nil, err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.Is4In6() {
			t.Errorf("dial destination is not a canonical public numeric IP: %q", address)
			return nil, errors.New("invalid test dial destination")
		}
		if network != "tcp" {
			t.Errorf("network=%q, want tcp", network)
		}
		return (&net.Dialer{}).DialContext(ctx, network, localAddress)
	}
}

func TestRealityScannerRejectsNonPublicAddresses(t *testing.T) {
	addresses := []string{
		"0.0.0.0", "0.1.2.3", "10.1.2.3", "100.64.0.1", "100.127.255.254",
		"127.0.0.1", "127.255.255.254", "169.254.169.254", "172.16.0.1", "172.31.255.254",
		"192.0.0.1", "192.0.0.9", "192.0.2.1", "192.88.99.1", "192.168.1.1",
		"198.18.0.1", "198.19.255.254", "198.51.100.1", "203.0.113.1",
		"224.0.0.1", "239.255.255.254", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::127.0.0.1", "::ffff:127.0.0.1", "::ffff:10.1.2.3",
		"::ffff:100.64.0.1", "::ffff:192.0.2.1", "::ffff:198.18.0.1", "::ffff:224.0.0.1",
		"64:ff9b::7f00:1", "64:ff9b:1::1", "100::1", "2001::1", "2001:2::1", "2001:20::1",
		"2001:1ff:ffff::1", "2001:db8::1", "2002:7f00:1::1", "3fff::1", "3fff:fff:ffff::1",
		"4000::1", "5f00::1", "fc00::1", "fd00::1", "fe80::1", "fec0::1", "ff02::1",
		"fe80::1%zone", "2606:4700:4700::1111%zone",
	}
	for _, address := range addresses {
		t.Run(address, func(t *testing.T) {
			svc := &ServerService{}
			if result, err := svc.ScanRealityTargetContext(context.Background(), address); err == nil || result != nil {
				t.Fatalf("single scan accepted prohibited address: result=%+v err=%v", result, err)
			}
			if rows, err := svc.FindRealityTargetsContext(context.Background(), address); err == nil || rows != nil {
				t.Fatalf("finder accepted prohibited address: rows=%+v err=%v", rows, err)
			}
		})
	}
}

func TestRealityScannerRejectsRetired6boneAllocation(t *testing.T) {
	var dials atomic.Int32
	scanner := newRealityScanner(nil, func(context.Context, string, string) (net.Conn, error) {
		dials.Add(1)
		return nil, errors.New("must not dial")
	})
	for _, finder := range []bool{false, true} {
		var err error
		if finder {
			_, err = scanner.find(context.Background(), "3ffe::1")
		} else {
			_, err = scanner.scan(context.Background(), "3ffe::1")
		}
		if err == nil || dials.Load() != 0 {
			t.Fatalf("retired 6bone allocation accepted: finder=%t err=%v dials=%d", finder, err, dials.Load())
		}
	}
}

func TestRealityScannerRejectsCIDRBeforeAnyDial(t *testing.T) {
	for _, query := range []string{
		"127.0.0.0/24", "10.1.2.0/24", "198.18.0.0/24", "192.0.2.0/24",
		"::ffff:127.0.0.0/120", "2001:db8::/120", "3fff::/120", "0.0.0.0/0", "::/0",
	} {
		t.Run(query, func(t *testing.T) {
			var dials atomic.Int32
			scanner := newRealityScanner(nil, func(context.Context, string, string) (net.Conn, error) {
				dials.Add(1)
				return nil, errors.New("must not dial")
			})
			rows, err := scanner.find(context.Background(), query)
			if err == nil || rows != nil || dials.Load() != 0 {
				t.Fatalf("unsafe CIDR was not rejected before all dials: rows=%v err=%v dials=%d", rows, err, dials.Load())
			}
		})
	}
}

func TestRealityScannerRejectsMixedAndEmptyDNSAnswers(t *testing.T) {
	for _, answer := range [][]netip.Addr{
		nil,
		{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("127.0.0.1")},
		{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("1.1.1.1")},
		{netip.MustParseAddr("2606:4700:4700::1111"), netip.MustParseAddr("fd00::1")},
		{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("::ffff:10.0.0.1")},
		{netip.MustParseAddr("1.1.1.1"), {}},
		{netip.MustParseAddr("2606:4700:4700::1111%zone")},
	} {
		for _, finder := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/finder=%t", answer, finder), func(t *testing.T) {
				var dials atomic.Int32
				scanner := newRealityScanner(func(context.Context, string, string) ([]netip.Addr, error) {
					return answer, nil
				}, func(context.Context, string, string) (net.Conn, error) {
					dials.Add(1)
					return nil, errors.New("must not dial")
				})
				var err error
				if finder {
					_, err = scanner.find(context.Background(), "edge.example")
				} else {
					_, err = scanner.scan(context.Background(), "edge.example")
				}
				if err == nil || dials.Load() != 0 {
					t.Fatalf("unsafe/empty DNS set accepted: err=%v dials=%d", err, dials.Load())
				}
			})
		}
	}
}

func TestRealityScannerPinsDNSAcrossCurveRetries(t *testing.T) {
	hellos := make(chan string, 2)
	local := realityTestTLSServer(t, &tls.Config{
		Certificates:     []tls.Certificate{realityTestCertificate(t, "fallback", "edge.example")},
		NextProtos:       []string{"h2"},
		CurvePreferences: []tls.CurveID{tls.CurveP256},
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			hellos <- hello.ServerName
			return nil, nil
		},
	})
	lookupCalls, dialCalls := 0, 0
	scanner := newRealityScanner(func(ctx context.Context, network, host string) ([]netip.Addr, error) {
		lookupCalls++
		if network != "ip" || host != "edge.example" {
			t.Errorf("unexpected lookup %s %s", network, host)
		}
		if lookupCalls > 1 {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, func(ctx context.Context, network, address string) (net.Conn, error) {
		dialCalls++
		if address != "1.1.1.1:8443" {
			t.Errorf("DNS was not pinned: %q", address)
		}
		return realityTestPublicDial(t, local)(ctx, network, address)
	})
	result, err := scanner.scan(context.Background(), "edge.example:8443")
	if err != nil || result.Error != "" || result.Feasible || result.KeyExchange != "" || !result.SNITested {
		t.Fatalf("unexpected fallback result: %+v err=%v", result, err)
	}
	if lookupCalls != 1 || dialCalls != 2 {
		t.Fatalf("lookups=%d dials=%d, want one lookup and two pinned curve attempts", lookupCalls, dialCalls)
	}
	for i := 0; i < 2; i++ {
		if got := <-hellos; got != result.SNI {
			t.Fatalf("wire SNI=%q result.SNI=%q", got, result.SNI)
		}
	}
}

func TestRealityScannerCanonicalizesPublicMappedAndIPv6Dial(t *testing.T) {
	for _, test := range []struct{ target, want string }{
		{"::ffff:1.1.1.1", "1.1.1.1:443"},
		{"[::ffff:1.1.1.1]:8443", "1.1.1.1:8443"},
		{"2606:4700:4700::1111", "[2606:4700:4700::1111]:443"},
		{"[2606:4700:4700::1111]:8443", "[2606:4700:4700::1111]:8443"},
	} {
		t.Run(test.target, func(t *testing.T) {
			dials := 0
			scanner := newRealityScanner(func(context.Context, string, string) ([]netip.Addr, error) {
				t.Error("numeric address was resolved")
				return nil, errors.New("unexpected lookup")
			}, func(_ context.Context, _, address string) (net.Conn, error) {
				dials++
				if address != test.want {
					t.Errorf("dial=%q want=%q", address, test.want)
				}
				return nil, errors.New("test refusal")
			})
			result, err := scanner.scan(context.Background(), test.target)
			if err != nil || result.SNI != "" || result.SNITested || dials != 2 {
				t.Fatalf("unexpected numeric result: %+v err=%v dials=%d", result, err, dials)
			}
		})
	}
}

func TestRealityFinderReprobesCandidateAndReportsLatestHandshake(t *testing.T) {
	hellos := make(chan string, 4)
	discovery := realityTestCertificate(t, "discovery", "*.wild.example", "192.0.2.1", "bad..name", "Selected.Example.")
	selected := realityTestCertificate(t, "selected", "final.example")
	local := realityTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{discovery},
		NextProtos:   []string{"h2"},
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			hellos <- hello.ServerName
			if hello.ServerName == "" {
				return nil, nil
			}
			return &tls.Config{
				Certificates: []tls.Certificate{selected},
				NextProtos:   []string{"http/1.1"},
				MaxVersion:   tls.VersionTLS12,
			}, nil
		},
	})
	dials := 0
	scanner := newRealityScanner(func(context.Context, string, string) ([]netip.Addr, error) {
		t.Error("numeric discovery or candidate re-probe reached DNS")
		return nil, errors.New("unexpected lookup")
	}, func(ctx context.Context, network, address string) (net.Conn, error) {
		dials++
		if address != "1.1.1.1:8443" {
			t.Errorf("re-probe changed pinned address: %q", address)
		}
		return realityTestPublicDial(t, local)(ctx, network, address)
	})
	rows, err := scanner.find(context.Background(), "1.1.1.1:8443")
	if err != nil || len(rows) != 1 {
		t.Fatalf("finder rows=%+v err=%v", rows, err)
	}
	result := rows[0]
	if result.SNI != "selected.example" || !result.SNITested || result.Feasible || result.TLSVersion != "1.2" || result.ALPN != "http/1.1" || result.Certificate != "selected" {
		t.Fatalf("finder did not report candidate handshake state: %+v", result)
	}
	if !reflect.DeepEqual(result.ServerNames, []string{"final.example"}) || !reflect.DeepEqual(result.SNICandidates, []string{"final.example"}) {
		t.Fatalf("finder kept the discovery certificate after candidate handshake: %+v", result)
	}
	if dials != 2 {
		t.Fatalf("discovery and candidate dials=%d, want 2", dials)
	}
	for _, want := range []string{"", "selected.example"} {
		if got := <-hellos; got != want {
			t.Fatalf("ClientHello=%q, want %q", got, want)
		}
	}
}

func TestRealityFinderRefusedCandidateRemainsUnverified(t *testing.T) {
	hellos := make(chan string, 4)
	local := realityTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{realityTestCertificate(t, "discovery", "selected.example")},
		NextProtos:   []string{"h2"},
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			hellos <- hello.ServerName
			if hello.ServerName != "" {
				return nil, errors.New("candidate rejected")
			}
			return nil, nil
		},
	})
	scanner := newRealityScanner(nil, realityTestPublicDial(t, local))
	rows, err := scanner.find(context.Background(), "1.1.1.1/32")
	if err != nil || len(rows) != 1 {
		t.Fatalf("finder rows=%+v err=%v", rows, err)
	}
	result := rows[0]
	if result.Feasible || result.SNITested || result.Error == "" || result.SNI != "selected.example" || result.Certificate != "" || result.TLSVersion != "" {
		t.Fatalf("failed candidate was presented as verified or retained discovery state: %+v", result)
	}
	if !reflect.DeepEqual(result.SNICandidates, []string{"selected.example"}) {
		t.Fatalf("failed candidate lost discovery hints: %+v", result)
	}
	for _, want := range []string{"", "selected.example", "selected.example"} {
		if got := <-hellos; got != want {
			t.Fatalf("ClientHello=%q, want %q", got, want)
		}
	}
}

func TestRealityFinderDoesNotSelectWildcardOrInvalidSAN(t *testing.T) {
	local := realityTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{realityTestCertificate(t, "discovery", "*.wild.example", "127.0.0.1", "bad..name")},
		NextProtos:   []string{"h2"},
	})
	dials := 0
	scanner := newRealityScanner(nil, func(ctx context.Context, network, address string) (net.Conn, error) {
		dials++
		return realityTestPublicDial(t, local)(ctx, network, address)
	})
	rows, err := scanner.find(context.Background(), "1.1.1.1")
	if err != nil || len(rows) != 1 || rows[0].SNI != "" || rows[0].SNITested || dials != 1 {
		t.Fatalf("invalid SAN selected: rows=%+v err=%v dials=%d", rows, err, dials)
	}
}

func TestRealityScannerRejectsInvalidSNIWithoutResolving(t *testing.T) {
	for _, name := range []string{
		"*.example.com", "127.0.0.1", "::1", "bad..name", "-bad.example", "bad-.example",
		"bad_name.example", "a/b.example", "a\x00.example", "a\n.example", "bad name.example", "نام.example",
		strings.Repeat("a", 64) + ".example", strings.Repeat("a.", 128) + "example",
	} {
		t.Run(name, func(t *testing.T) {
			scanner := newRealityScanner(func(context.Context, string, string) ([]netip.Addr, error) {
				t.Error("invalid SNI reached DNS")
				return nil, errors.New("unexpected lookup")
			}, func(context.Context, string, string) (net.Conn, error) {
				t.Error("invalid SNI reached dial")
				return nil, errors.New("unexpected dial")
			})
			if _, err := scanner.scan(context.Background(), "edge.example", name); err == nil {
				t.Fatal("invalid SNI accepted")
			}
		})
	}
}

func TestRealityScannerCancellationAtEveryNetworkStage(t *testing.T) {
	for _, finder := range []bool{false, true} {
		for _, stage := range []string{"before", "resolve", "dial", "handshake"} {
			t.Run(fmt.Sprintf("finder=%t/%s", finder, stage), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				var peers sync.WaitGroup
				scanner := newRealityScanner(func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
					if stage == "before" {
						t.Error("pre-cancelled request reached resolver")
					}
					if stage == "resolve" {
						cancel()
						<-ctx.Done()
						return nil, ctx.Err()
					}
					return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
				}, func(ctx context.Context, _, _ string) (net.Conn, error) {
					if stage == "dial" {
						cancel()
						<-ctx.Done()
						return nil, ctx.Err()
					}
					if stage != "handshake" {
						t.Errorf("unexpected dial in stage %s", stage)
						return nil, errors.New("unexpected dial")
					}
					client, server := net.Pipe()
					peers.Add(1)
					go func() {
						defer peers.Done()
						defer server.Close()
						_ = server.SetDeadline(time.Now().Add(3 * time.Second))
						var one [1]byte
						_, _ = server.Read(one[:])
						cancel()
						_, _ = io.Copy(io.Discard, server)
					}()
					return client, nil
				})
				if stage == "before" {
					cancel()
				}
				var err error
				if finder {
					_, err = scanner.find(ctx, "edge.example")
				} else {
					_, err = scanner.scan(ctx, "edge.example")
				}
				peers.Wait()
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancellation did not propagate: %v", err)
				}
			})
		}
	}
}

func TestRealityScannerRejectsConcurrentScanOverload(t *testing.T) {
	started := make(chan struct{}, realityMaxConcurrentScans+1)
	release := make(chan struct{})
	var lookups atomic.Int32
	scanner := newRealityScanner(func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
		lookups.Add(1)
		started <- struct{}{}
		select {
		case <-release:
			return nil, errors.New("fixture resolution stopped")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}, func(context.Context, string, string) (net.Conn, error) {
		t.Error("overloaded scan reached dial")
		return nil, errors.New("unexpected dial")
	})

	done := make(chan struct{}, realityMaxConcurrentScans)
	for i := 0; i < realityMaxConcurrentScans; i++ {
		go func() {
			_, _ = scanner.scan(context.Background(), "edge.example")
			done <- struct{}{}
		}()
	}
	for i := 0; i < realityMaxConcurrentScans; i++ {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			close(release)
			t.Fatal("concurrent scans did not occupy the configured global slots")
		}
	}

	extraDone := make(chan error, 1)
	go func() {
		_, err := scanner.scan(context.Background(), "edge.example")
		extraDone <- err
	}()
	select {
	case <-started:
		close(release)
		for i := 0; i < realityMaxConcurrentScans; i++ {
			<-done
		}
		<-extraDone
		t.Fatalf("overloaded request reached resolver; lookups=%d", lookups.Load())
	case err := <-extraDone:
		if !errors.Is(err, ErrRealityScanBusy) {
			close(release)
			for i := 0; i < realityMaxConcurrentScans; i++ {
				<-done
			}
			t.Fatalf("overloaded scan error=%v, want ErrRealityScanBusy", err)
		}
	case <-time.After(3 * time.Second):
		close(release)
		for i := 0; i < realityMaxConcurrentScans; i++ {
			<-done
		}
		t.Fatal("overloaded scan neither failed fast nor reached resolver")
	}
	if got := lookups.Load(); got != int32(realityMaxConcurrentScans) {
		t.Fatalf("overloaded request reached resolver; lookups=%d", got)
	}
	close(release)
	for i := 0; i < realityMaxConcurrentScans; i++ {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("admitted scan did not release its slot")
		}
	}
}

func TestRealityFinderEnforcesGlobalProbeBudget(t *testing.T) {
	local := realityTestTLSServer(t, &tls.Config{
		Certificates:     []tls.Certificate{realityTestCertificate(t, "discovery", "selected.example")},
		NextProtos:       []string{"h2"},
		CurvePreferences: []tls.CurveID{tls.CurveP256},
	})
	var dials atomic.Int32
	scanner := newRealityScanner(nil, func(ctx context.Context, network, address string) (net.Conn, error) {
		dials.Add(1)
		if network != "tcp" {
			t.Errorf("network=%q, want tcp", network)
		}
		return realityTestPublicDial(t, local)(ctx, network, address)
	})
	rows, err := scanner.find(context.Background(), "1.1.1.0/24")
	if err != nil || len(rows) != realityMaxScanHosts {
		t.Fatalf("bounded /24 result count=%d err=%v", len(rows), err)
	}
	if got := dials.Load(); got > int32(realityScanProbeBudget) {
		t.Fatalf("TLS dial attempts=%d exceed per-request hard budget %d", got, realityScanProbeBudget)
	}
	if got := dials.Load(); got != int32(realityScanProbeBudget) {
		t.Fatalf("TLS dial attempts=%d, want the budget to stop the otherwise larger fallback/re-probe workload at %d", got, realityScanProbeBudget)
	}
}

func TestRealityFinderBoundsWorkersAndScansEntireAllowedCIDR(t *testing.T) {
	var active, maximum, total atomic.Int32
	entered := make(chan struct{}, realityScanWorkers)
	release := make(chan struct{})
	scanner := newRealityScanner(nil, func(ctx context.Context, _, address string) (net.Conn, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); n > old && !maximum.CompareAndSwap(old, n); old = maximum.Load() {
		}
		total.Add(1)
		select {
		case entered <- struct{}{}:
		default:
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("dial has no timeout")
		}
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return nil, errors.New("test refusal")
	})
	done := make(chan error, 1)
	go func() {
		rows, err := scanner.find(context.Background(), "1.1.1.0/24")
		if err == nil && len(rows) != realityMaxScanHosts {
			err = fmt.Errorf("rows=%d, want %d", len(rows), realityMaxScanHosts)
		}
		done <- err
	}()
	for i := 0; i < realityScanWorkers; i++ {
		<-entered
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if maximum.Load() != realityScanWorkers || total.Load() != 2*realityMaxScanHosts {
		t.Fatalf("max concurrent=%d total dials=%d", maximum.Load(), total.Load())
	}
}

func TestRealityScannerResultJSONAddsEvidenceWithoutRemovingLegacyFields(t *testing.T) {
	data, err := json.Marshal(&RealityScanResult{SNI: "selected.example", SNITested: true, SNICandidates: []string{"selected.example"}, ServerNames: []string{"selected.example"}})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"target", "feasible", "sni", "serverNames", "sniTested", "sniCandidates"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("missing legacy/additive JSON field %s", name)
		}
	}
}

func TestRealityScannerAllowsPublicBoundaryAddresses(t *testing.T) {
	for _, target := range []string{
		"1.1.1.1", "8.8.8.8", "100.63.255.255", "100.128.0.1", "172.15.255.255", "172.32.0.1",
		"192.0.1.1", "192.88.98.255", "192.88.100.1", "198.17.255.255", "198.20.0.1",
		"2001:200::1", "2001:4860:4860::8888", "2606:4700:4700::1111", "3fff:1000::1",
	} {
		t.Run(target, func(t *testing.T) {
			dials := 0
			scanner := newRealityScanner(nil, func(context.Context, string, string) (net.Conn, error) {
				dials++
				return nil, errors.New("test refusal")
			})
			if result, err := scanner.scan(context.Background(), target); err != nil || result.Error == "" || dials != 2 {
				t.Fatalf("public boundary rejected: result=%+v err=%v dials=%d", result, err, dials)
			}
		})
	}
}

func TestRealityFinderRejectsTypedForbiddenHostBeforeAllowedAlternativeDial(t *testing.T) {
	var dials atomic.Int32
	scanner := newRealityScanner(func(_ context.Context, _, host string) ([]netip.Addr, error) {
		ip := "1.1.1.1"
		if host == "edge.example" {
			ip = "127.0.0.1"
		}
		return []netip.Addr{netip.MustParseAddr(ip)}, nil
	}, func(context.Context, string, string) (net.Conn, error) {
		dials.Add(1)
		return nil, errors.New("must not dial")
	})
	if _, err := scanner.find(context.Background(), "edge.example"); err == nil || dials.Load() != 0 {
		t.Fatalf("typed forbidden destination hidden by www alternative: err=%v dials=%d", err, dials.Load())
	}
}

func TestRealityFinderDefaultCandidatesCanReportIndividualFailures(t *testing.T) {
	var lookups, dials atomic.Int32
	scanner := newRealityScanner(func(ctx context.Context, _, host string) ([]netip.Addr, error) {
		lookups.Add(1)
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > realityScanTimeout {
			t.Error("resolution is not bounded by the scanner timeout")
		}
		if host == "www.cloudflare.com" {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, func(ctx context.Context, _, address string) (net.Conn, error) {
		dials.Add(1)
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > realityScanTimeout {
			t.Error("dial is not bounded by the scanner timeout")
		}
		if address != "1.1.1.1:443" {
			t.Errorf("unsafe default candidate dial: %q", address)
		}
		return nil, errors.New("test refusal")
	})
	rows, err := scanner.find(context.Background(), "")
	if err != nil || len(rows) != len(realityCandidateTargets) || int(lookups.Load()) != len(realityCandidateTargets) || int(dials.Load()) != 2*(len(realityCandidateTargets)-1) {
		t.Fatalf("default failures suppressed other candidates: rows=%d err=%v lookups=%d dials=%d", len(rows), err, lookups.Load(), dials.Load())
	}
	for _, row := range rows {
		if row.Feasible || row.SNITested || row.Error == "" {
			t.Fatalf("failed candidate claimed a handshake: %+v", row)
		}
	}
}

func TestRealityScannerPublicContextMethodsPropagateCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc := &ServerService{}
	if result, err := svc.ScanRealityTargetContext(ctx, "1.1.1.1"); !errors.Is(err, context.Canceled) || result != nil {
		t.Fatalf("scan did not propagate cancellation: %+v err=%v", result, err)
	}
	if rows, err := svc.FindRealityTargetsContext(ctx, "1.1.1.0/24"); !errors.Is(err, context.Canceled) || rows != nil {
		t.Fatalf("finder did not propagate cancellation: %+v err=%v", rows, err)
	}
}

func TestRealityScannerRejectsAzureHostNodeAddress(t *testing.T) {
	platform := netip.MustParseAddr("168.63.129.16")
	mapped := netip.MustParseAddr("::ffff:168.63.129.16")
	public := netip.MustParseAddr("1.1.1.1")
	for _, test := range []struct {
		name, target string
		answers      []netip.Addr
		allowed      bool
	}{
		{name: "direct", target: "168.63.129.16:80"},
		{name: "mapped", target: "[::ffff:168.63.129.16]:32526"},
		{name: "dns-only", target: "edge.example", answers: []netip.Addr{platform}},
		{name: "dns-only-mapped", target: "edge.example", answers: []netip.Addr{mapped}},
		{name: "dns-mixed-public-first", target: "edge.example", answers: []netip.Addr{public, platform}},
		{name: "dns-mixed-platform-first", target: "edge.example", answers: []netip.Addr{platform, public}},
		{name: "dns-mixed-mapped-last", target: "edge.example", answers: []netip.Addr{public, mapped}},
		{name: "dns-mixed-mapped-first", target: "edge.example", answers: []netip.Addr{mapped, public}},
		{name: "adjacent-before", target: "168.63.129.15", allowed: true},
		{name: "adjacent-after", target: "168.63.129.17", allowed: true},
	} {
		for _, finder := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/finder=%t", test.name, finder), func(t *testing.T) {
				var dials atomic.Int32
				scanner := newRealityScanner(func(context.Context, string, string) ([]netip.Addr, error) {
					if test.answers == nil {
						t.Error("numeric target unexpectedly reached DNS")
					}
					return test.answers, nil
				}, func(context.Context, string, string) (net.Conn, error) {
					// Never contact the Azure host-node endpoint, even for RED.
					dials.Add(1)
					return nil, errors.New("test refusal")
				})
				var err error
				if finder {
					_, err = scanner.find(context.Background(), test.target)
				} else {
					_, err = scanner.scan(context.Background(), test.target)
				}
				if test.allowed {
					if err != nil || dials.Load() != 2 {
						t.Fatalf("narrow /32 policy rejected adjacent public address: err=%v dials=%d", err, dials.Load())
					}
				} else if err == nil || dials.Load() != 0 {
					t.Fatalf("Azure host-node destination accepted: err=%v dials=%d", err, dials.Load())
				}
			})
		}
	}
}
