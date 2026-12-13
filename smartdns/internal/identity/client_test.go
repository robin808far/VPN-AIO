package identity

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestClientTLSRejectsInvalidConfigurationAndUnverifiedServer(t *testing.T) {
	ca := testAuthority(t)
	_, local := testIssuedLeaf(t, ca, Identity{NodeID: testNodeID, Role: contract.RoleController}, testNow, time.Hour)
	expected := Identity{NodeID: otherNodeID, Role: contract.RoleRelay}
	_, mismatchedKey := testKey(t)
	for name, input := range map[string]struct {
		cert     tls.Certificate
		roots    *x509.CertPool
		expected Identity
	}{
		"nil roots":           {local, nil, expected},
		"empty roots":         {local, x509.NewCertPool(), expected},
		"invalid expected":    {local, ca.roots, Identity{}},
		"missing certificate": {tls.Certificate{}, ca.roots, expected},
		"missing key":         {tls.Certificate{Certificate: local.Certificate}, ca.roots, expected},
		"mismatched key":      {tls.Certificate{Certificate: local.Certificate, PrivateKey: mismatchedKey}, ca.roots, expected},
	} {
		t.Run(name, func(t *testing.T) {
			if config, err := ClientTLS(input.cert, input.roots, input.expected); err == nil || config != nil {
				t.Fatal("invalid client TLS configuration admitted")
			}
		})
	}
	config, err := ClientTLS(local, ca.roots, expected)
	if err != nil {
		t.Fatal(err)
	}
	if config.MinVersion != tls.VersionTLS13 || config.ServerName != expected.NodeID+".smartdns.internal" || config.InsecureSkipVerify || config.VerifyConnection == nil || len(config.Certificates) != 1 || config.RootCAs == nil {
		t.Fatal("missing client TLS identity/name verification")
	}
	if config.VerifyConnection(tls.ConnectionState{}) == nil {
		t.Fatal("absent server admitted")
	}
	peer, _ := testIssuedLeaf(t, ca, expected, testNow, time.Hour)
	if config.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{peer}}) == nil {
		t.Fatal("unverified server admitted")
	}
}

func TestMutualTLSHTTPBindsServerIdentityAndControllerScope(t *testing.T) {
	ca := testAuthority(t)
	serverID := Identity{NodeID: otherNodeID, Role: contract.RoleRelay}
	controllerID := Identity{NodeID: testNodeID, Role: contract.RoleController}
	_, serverCert := testIssuedLeaf(t, ca, serverID, testNow, time.Hour)
	_, controllerCert := testIssuedLeaf(t, ca, controllerID, testNow, time.Hour)
	_, relayCert := testIssuedLeaf(t, ca, Identity{NodeID: testNodeID, Role: contract.RoleRelay}, testNow, time.Hour)
	_, otherController := testIssuedLeaf(t, ca, Identity{NodeID: otherNodeID, Role: contract.RoleController}, testNow, time.Hour)
	_, wrongCAClient := testIssuedLeaf(t, testAuthority(t), controllerID, testNow, time.Hour)
	// These names pass ordinary hostname verification. The URI still must match
	// the full expected identity; a DNS SAN or trusted signer alone is not enough.
	_, wrongRoleServer := testSignedLeaf(t, ca, Identity{NodeID: otherNodeID, Role: contract.RoleExit}, func(c *x509.Certificate) {
		c.DNSNames = []string{serverID.NodeID + ".smartdns.internal"}
	})
	_, wrongUUIDServer := testSignedLeaf(t, ca, Identity{NodeID: testNodeID, Role: contract.RoleRelay}, func(c *x509.Certificate) {
		c.DNSNames = []string{serverID.NodeID + ".smartdns.internal"}
	})
	_, wrongDNSServer := testSignedLeaf(t, ca, serverID, func(c *x509.Certificate) { c.DNSNames = []string{"wrong.smartdns.internal"} })
	for _, tc := range []struct {
		name           string
		server, client tls.Certificate
		expected       Identity
		roots          *x509.CertPool
		wantStatus     int
	}{
		{"controller to relay", serverCert, controllerCert, serverID, ca.roots, http.StatusOK},
		{"wrong expected role", serverCert, controllerCert, Identity{NodeID: otherNodeID, Role: contract.RoleExit}, ca.roots, 0},
		{"wrong expected UUID", serverCert, controllerCert, Identity{NodeID: testNodeID, Role: contract.RoleRelay}, ca.roots, 0},
		{"wrong server URI role", wrongRoleServer, controllerCert, serverID, ca.roots, 0},
		{"wrong server URI UUID", wrongUUIDServer, controllerCert, serverID, ca.roots, 0},
		{"wrong DNS SAN", wrongDNSServer, controllerCert, serverID, ca.roots, 0},
		{"untrusted server", serverCert, controllerCert, serverID, testAuthority(t).roots, 0},
		{"wrong client role", serverCert, relayCert, serverID, ca.roots, 0},
		{"untrusted client", serverCert, wrongCAClient, serverID, ca.roots, 0},
		{"unlisted controller UUID", serverCert, otherController, serverID, ca.roots, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			serverConfig, err := ServerTLS(tc.server, ca.roots, contract.RoleController)
			if err != nil {
				t.Fatal(err)
			}
			serverConfig.Time = func() time.Time { return testNow }
			var calls atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 {
					http.Error(w, "verified client required", http.StatusUnauthorized)
					return
				}
				id, err := FromCertificate(r.TLS.PeerCertificates[0])
				if err != nil || id.Role != contract.RoleController || id.NodeID != controllerID.NodeID {
					http.Error(w, "controller scope denied", http.StatusForbidden)
					return
				}
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, "authorized")
			}))
			server.TLS = serverConfig
			server.Config.ErrorLog = log.New(io.Discard, "", 0)
			server.StartTLS()
			defer server.Close()
			clientConfig, err := ClientTLS(tc.client, tc.roots, tc.expected)
			if err != nil {
				t.Fatal(err)
			}
			clientConfig.Time = func() time.Time { return testNow }
			transport := &http.Transport{
				TLSClientConfig: clientConfig, TLSHandshakeTimeout: 2 * time.Second,
				DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
				},
			}
			defer transport.CloseIdleConnections()
			client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
			serverURL, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			serverURL.Host = net.JoinHostPort(tc.expected.NodeID+".smartdns.internal", serverURL.Port())
			response, err := client.Get(serverURL.String())
			if tc.wantStatus == 0 {
				if response != nil {
					response.Body.Close()
				}
				if err == nil || calls.Load() != 0 {
					t.Fatalf("invalid TLS peer reached HTTP handler: error=%v calls=%d", err, calls.Load())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != tc.wantStatus || calls.Load() != 1 {
				t.Fatalf("HTTP status=%d calls=%d; want status=%d calls=1", response.StatusCode, calls.Load(), tc.wantStatus)
			}
		})
	}
}
