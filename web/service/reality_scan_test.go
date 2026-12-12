package service

import (
	"context"
	"crypto/tls"
	"strings"
	"testing"
)

func TestNormalizeRealityTarget(t *testing.T) {
	cases := []struct {
		in, host, port string
		wantErr        bool
	}{
		{in: "example.com", host: "example.com", port: "443"},
		{in: "example.com:8443", host: "example.com", port: "8443"},
		{in: " https://example.com:443/ ", host: "example.com", port: "443"},
		{in: "2001:db8::1", host: "2001:db8::1", port: "443"},
		{in: "example.com:0", wantErr: true},
		{in: "example.com:99999", wantErr: true},
		{in: "", wantErr: true},
	}
	for _, c := range cases {
		host, port, err := normalizeRealityTarget(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("normalizeRealityTarget(%q) = %q:%q, want error", c.in, host, port)
			}
			continue
		}
		if err != nil || host != c.host || port != c.port {
			t.Errorf("normalizeRealityTarget(%q) = %q:%q, %v; want %q:%q",
				c.in, host, port, err, c.host, c.port)
		}
	}
}

func TestFindRealityTargetsRejectsHugeCIDR(t *testing.T) {
	// A /0 sweep would probe 4 billion hosts: the cap must turn it away
	// before any probe starts, not just cap the loop.
	if _, err := (&ServerService{}).FindRealityTargets("0.0.0.0/0"); err == nil {
		t.Fatal("FindRealityTargets(0.0.0.0/0) = no error, want range-too-large")
	}
}

// A local TLS 1.3 + h2 endpoint: the probe must mark it Feasible, read the
// leaf's CN and SANs, and time the handshake.
func TestProbeRealityTargetFeasible(t *testing.T) {
	cert := realityTestCertificate(t, "target.local", "target.local", "alt.target.local")
	address := realityTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"h2", "http/1.1"},
	})
	scanner := newRealityScanner(nil, realityTestPublicDial(t, address))
	res, err := scanner.scan(context.Background(), "1.1.1.1", "target.local")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Feasible {
		t.Fatalf("probe of TLS 1.3 + X25519 endpoint not Feasible: %+v", res)
	}
	if res.KeyExchange != "X25519" || res.TLSVersion != "1.3" || res.ALPN != "h2" {
		t.Errorf("unexpected negotiation: %+v", res)
	}
	if res.Certificate != "target.local" || !strings.Contains(strings.Join(res.ServerNames, ","), "alt.target.local") {
		t.Errorf("unexpected certificate data: %+v", res)
	}
	if res.CertChain != len(cert.Certificate[0]) {
		t.Errorf("CertChain = %d, want %d", res.CertChain, len(cert.Certificate[0]))
	}
}

func TestScanRealityTargetUsesRequestedSNI(t *testing.T) {
	serverNames := make(chan string, 2)
	address := realityTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{realityTestCertificate(t, "target.local", "target.local", "selected.local")},
		NextProtos:   []string{"h2"},
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			serverNames <- hello.ServerName
			return nil, nil
		},
	})
	scanner := newRealityScanner(nil, realityTestPublicDial(t, address))
	res, err := scanner.scan(context.Background(), "1.1.1.1", " Selected.Local. ")
	if err != nil {
		t.Fatal(err)
	}
	if res.SNI != "selected.local" {
		t.Fatalf("ScanRealityTarget SNI = %q, want selected.local", res.SNI)
	}
	if got := <-serverNames; got != "selected.local" {
		t.Fatalf("TLS ClientHello SNI = %q, want selected.local", got)
	}
	if !res.SNITested {
		t.Fatal("completed non-empty SNI handshake was not marked tested")
	}
}
