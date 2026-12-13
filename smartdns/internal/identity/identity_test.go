package identity

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

var testNow = time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)

const (
	testNodeID  = "a8229940-1234-4234-9234-123456789abc"
	otherNodeID = "b8229940-1234-4234-9234-123456789abc"
)

func TestIdentityValidationAndURI(t *testing.T) {
	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		t.Run(string(role), func(t *testing.T) {
			id := Identity{NodeID: testNodeID, Role: role}
			if err := id.Validate(); err != nil {
				t.Fatal(err)
			}
			u, err := URI(id)
			if err != nil {
				t.Fatal(err)
			}
			if want := "spiffe://smartdns/" + string(role) + "/" + testNodeID; u.String() != want {
				t.Fatalf("URI = %q; want %q", u, want)
			}
			got, err := FromCertificate(&x509.Certificate{URIs: []*url.URL{u}, Subject: pkix.Name{CommonName: "unrelated name"}})
			if err != nil || got != id {
				t.Fatalf("identity round trip = %+v, %v", got, err)
			}
		})
	}
	for _, id := range []Identity{
		{},
		{NodeID: testNodeID, Role: "admin"},
		{NodeID: testNodeID, Role: ""},
		{NodeID: "../controller", Role: contract.RoleRelay},
		{NodeID: strings.ToUpper(testNodeID), Role: contract.RoleRelay},
		{NodeID: "00000000-0000-0000-0000-000000000000", Role: contract.RoleRelay},
	} {
		if id.Validate() == nil {
			t.Fatalf("invalid identity admitted: %+v", id)
		}
		if u, err := URI(id); err == nil || u != nil {
			t.Fatalf("invalid identity produced URI: %v, %v", u, err)
		}
	}
}

func TestFromCertificateRejectsAmbiguousOrNoncanonicalIdentity(t *testing.T) {
	canonical := "spiffe://smartdns/relay/" + testNodeID
	for _, raw := range []string{
		"https://smartdns/relay/" + testNodeID,
		"spiffe://elsewhere/relay/" + testNodeID,
		"spiffe://SMARTDNS/relay/" + testNodeID,
		"spiffe://smartdns:443/relay/" + testNodeID,
		"spiffe://user@smartdns/relay/" + testNodeID,
		"spiffe://smartdns/admin/" + testNodeID,
		"spiffe://smartdns/relay/not-a-uuid",
		"spiffe://smartdns/relay/" + strings.ToUpper(testNodeID),
		"spiffe://smartdns//relay/" + testNodeID,
		canonical + "/",
		canonical + "/extra",
		canonical + "?role=controller",
		canonical + "?",
		canonical + "#controller",
		"spiffe:smartdns/relay/" + testNodeID,
		"spiffe://smartdns/%72elay/" + testNodeID,
	} {
		t.Run(raw, func(t *testing.T) {
			if _, err := FromCertificate(&x509.Certificate{URIs: []*url.URL{testURL(t, raw)}}); err == nil {
				t.Fatal("noncanonical URI admitted")
			}
		})
	}
	u := testURL(t, canonical)
	for name, cert := range map[string]*x509.Certificate{
		"nil certificate": nil,
		"CN alone":        {Subject: pkix.Name{CommonName: canonical}},
		"nil URI":         {URIs: []*url.URL{nil}},
		"duplicate URI":   {URIs: []*url.URL{u, u}},
		"extra URI":       {URIs: []*url.URL{u, testURL(t, "https://example.test/identity")}},
		"CA identity":     {URIs: []*url.URL{u}, IsCA: true},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := FromCertificate(cert); err == nil {
				t.Fatal("invalid certificate identity admitted")
			}
		})
	}
}

func TestNewCAIsFreshEd25519Authority(t *testing.T) {
	ca := testAuthority(t)
	if !ca.cert.IsCA || !ca.cert.BasicConstraintsValid || ca.cert.KeyUsage&x509.KeyUsageCertSign == 0 {
		t.Fatal("missing CA constraints")
	}
	if !ca.cert.MaxPathLenZero || ca.cert.MaxPathLen != 0 {
		t.Fatal("CA must not delegate subordinate CAs")
	}
	if err := ca.cert.CheckSignatureFrom(ca.cert); err != nil {
		t.Fatal(err)
	}
	if ca.cert.SignatureAlgorithm != x509.PureEd25519 || !ca.cert.PublicKey.(ed25519.PublicKey).Equal(ca.key.Public()) {
		t.Fatal("CA certificate and Ed25519 key do not match")
	}
	if ca.cert.SerialNumber.Sign() <= 0 || ca.cert.NotBefore.After(testNow) || !ca.cert.NotAfter.After(testNow.Add(24*time.Hour)) {
		t.Fatal("invalid CA serial or validity")
	}
	other := testAuthority(t)
	if ca.cert.SerialNumber.Cmp(other.cert.SerialNumber) == 0 || bytes.Equal(ca.key, other.key) {
		t.Fatal("authorities reused serial or key")
	}
	if cert, key, err := NewCA(time.Time{}); err == nil || cert != nil || key != nil {
		t.Fatal("zero CA issuance time admitted")
	}
}

func TestIssueAndVerifyBindRoleAndNode(t *testing.T) {
	ca := testAuthority(t)
	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		t.Run(string(role), func(t *testing.T) {
			id := Identity{NodeID: testNodeID, Role: role}
			leaf, _ := testIssuedLeaf(t, ca, id, testNow, 24*time.Hour)
			if leaf.IsCA || !leaf.BasicConstraintsValid || leaf.KeyUsage != x509.KeyUsageDigitalSignature {
				t.Fatal("invalid leaf constraints")
			}
			if leaf.Subject.CommonName != "" || len(leaf.URIs) != 1 || len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != id.NodeID+".smartdns.internal" || len(leaf.IPAddresses) != 0 {
				t.Fatal("issued leaf must contain its identity URI and node-bound TLS DNS SAN")
			}
			if !leaf.NotBefore.Equal(testNow) || !leaf.NotAfter.Equal(testNow.Add(24*time.Hour)) || leaf.SerialNumber.Sign() <= 0 {
				t.Fatal("invalid leaf validity or serial")
			}
			for _, usage := range []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth} {
				if _, err := leaf.Verify(x509.VerifyOptions{Roots: ca.roots, CurrentTime: testNow, KeyUsages: []x509.ExtKeyUsage{usage}}); err != nil {
					t.Fatalf("missing TLS usage: %v", err)
				}
			}
			if err := Verify(leaf, ca.roots, id, testNow.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			other, _ := testIssuedLeaf(t, ca, id, testNow, time.Hour)
			if leaf.SerialNumber.Cmp(other.SerialNumber) == 0 {
				t.Fatal("leaf serial reused")
			}
		})
	}
}

func TestIssueRejectsInvalidRequestsAndAuthority(t *testing.T) {
	ca := testAuthority(t)
	other := testAuthority(t)
	pub, _ := testKey(t)
	id := Identity{NodeID: testNodeID, Role: contract.RoleRelay}
	for _, lifetime := range []time.Duration{-time.Second, 0, time.Nanosecond, 24*time.Hour + time.Second} {
		if cert, err := Issue(ca.certPEM, ca.keyPEM, id, pub, testNow, lifetime); err == nil || cert != nil {
			t.Fatalf("invalid lifetime admitted: %v", lifetime)
		}
	}
	for name, input := range map[string]struct {
		cert, key []byte
		now       time.Time
	}{
		"malformed certificate": {[]byte("invalid"), ca.keyPEM, testNow},
		"malformed key":         {ca.certPEM, []byte("invalid"), testNow},
		"mismatched key":        {ca.certPEM, other.keyPEM, testNow},
		"duplicate certificate": {append(append([]byte(nil), ca.certPEM...), ca.certPEM...), ca.keyPEM, testNow},
		"duplicate key":         {ca.certPEM, append(append([]byte(nil), ca.keyPEM...), ca.keyPEM...), testNow},
		"trailing certificate":  {append(append([]byte(nil), ca.certPEM...), []byte("garbage")...), ca.keyPEM, testNow},
		"trailing key":          {ca.certPEM, append(append([]byte(nil), ca.keyPEM...), []byte("garbage")...), testNow},
		"zero time":             {ca.certPEM, ca.keyPEM, time.Time{}},
		"not yet valid CA":      {ca.certPEM, ca.keyPEM, ca.cert.NotBefore.Add(-time.Hour)},
		"expired CA":            {ca.certPEM, ca.keyPEM, ca.cert.NotAfter.Add(time.Second)},
		"CA expiry overrun":     {ca.certPEM, ca.keyPEM, ca.cert.NotAfter.Add(-30 * time.Minute)},
	} {
		t.Run(name, func(t *testing.T) {
			if cert, err := Issue(input.cert, input.key, id, pub, input.now, time.Hour); err == nil || cert != nil {
				t.Fatal("invalid authority admitted")
			}
		})
	}
	for name, publicKey := range map[string]any{
		"nil": nil, "typed nil": ed25519.PublicKey(nil), "short Ed25519": ed25519.PublicKey{1}, "unsupported": struct{}{},
	} {
		t.Run(name, func(t *testing.T) {
			if cert, err := Issue(ca.certPEM, ca.keyPEM, id, publicKey, testNow, time.Hour); err == nil || cert != nil {
				t.Fatal("invalid public key admitted")
			}
		})
	}
	if cert, err := Issue(ca.certPEM, ca.keyPEM, Identity{NodeID: testNodeID, Role: "admin"}, pub, testNow, time.Hour); err == nil || cert != nil {
		t.Fatal("invalid identity admitted")
	}
	leaf, leafTLS := testIssuedLeaf(t, ca, id, testNow, time.Hour)
	leafKeyDER, err := x509.MarshalPKCS8PrivateKey(leafTLS.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	if cert, err := Issue(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: leafKeyDER}), id, pub, testNow, time.Minute); err == nil || cert != nil {
		t.Fatal("non-CA signer admitted")
	}
	if _, err := Issue(ca.certPEM, ca.keyPEM, id, pub, ca.cert.NotAfter.Add(-time.Hour), time.Hour); err != nil {
		t.Fatalf("leaf ending exactly at CA expiry rejected: %v", err)
	}
}

func TestVerifyRejectsWrongTrustIdentityAndTime(t *testing.T) {
	ca := testAuthority(t)
	id := Identity{NodeID: testNodeID, Role: contract.RoleRelay}
	leaf, _ := testIssuedLeaf(t, ca, id, testNow, time.Hour)
	for name, input := range map[string]struct {
		cert     *x509.Certificate
		roots    *x509.CertPool
		expected Identity
		now      time.Time
	}{
		"wrong CA":          {leaf, testAuthority(t).roots, id, testNow},
		"wrong role":        {leaf, ca.roots, Identity{NodeID: testNodeID, Role: contract.RoleExit}, testNow},
		"wrong UUID":        {leaf, ca.roots, Identity{NodeID: otherNodeID, Role: contract.RoleRelay}, testNow},
		"invalid expected":  {leaf, ca.roots, Identity{}, testNow},
		"expired leaf":      {leaf, ca.roots, id, testNow.Add(2 * time.Hour)},
		"future leaf":       {leaf, ca.roots, id, testNow.Add(-time.Second)},
		"nil roots":         {leaf, nil, id, testNow},
		"empty roots":       {leaf, x509.NewCertPool(), id, testNow},
		"nil certificate":   {nil, ca.roots, id, testNow},
		"empty certificate": {&x509.Certificate{}, ca.roots, id, testNow},
		"zero time":         {leaf, ca.roots, id, time.Time{}},
	} {
		t.Run(name, func(t *testing.T) {
			if Verify(input.cert, input.roots, input.expected, input.now) == nil {
				t.Fatal("invalid peer verified")
			}
		})
	}
	corruptDER := bytes.Clone(leaf.Raw)
	corruptDER[len(corruptDER)-1] ^= 1
	corrupt, err := x509.ParseCertificate(corruptDER)
	if err != nil {
		t.Fatal(err)
	}
	if Verify(corrupt, ca.roots, id, testNow) == nil {
		t.Fatal("invalid signature verified")
	}
}

func TestVerifyRejectsSignedInvalidIdentityAndProfile(t *testing.T) {
	ca := testAuthority(t)
	id := Identity{NodeID: testNodeID, Role: contract.RoleRelay}
	for name, mutate := range map[string]func(*x509.Certificate){
		"unknown URI":          func(c *x509.Certificate) { c.URIs = []*url.URL{testURL(t, "spiffe://smartdns/admin/"+testNodeID)} },
		"duplicate URI":        func(c *x509.Certificate) { c.URIs = append(c.URIs, c.URIs[0]) },
		"extra URI":            func(c *x509.Certificate) { c.URIs = append(c.URIs, testURL(t, "https://other.test/")) },
		"CN only":              func(c *x509.Certificate) { c.Subject.CommonName = c.URIs[0].String(); c.URIs = nil },
		"CA leaf":              func(c *x509.Certificate) { c.IsCA = true; c.KeyUsage |= x509.KeyUsageCertSign },
		"no digital signature": func(c *x509.Certificate) { c.KeyUsage = x509.KeyUsageKeyEncipherment },
		"missing EKUs":         func(c *x509.Certificate) { c.ExtKeyUsage = nil },
		"server only":          func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth} },
		"client only":          func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth} },
		"any usage":            func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageAny} },
		"excess lifetime":      func(c *x509.Certificate) { c.NotAfter = testNow.Add(25 * time.Hour) },
		"CA expiry overrun": func(c *x509.Certificate) {
			c.NotBefore = ca.cert.NotAfter.Add(-time.Hour)
			c.NotAfter = ca.cert.NotAfter.Add(time.Hour)
		},
	} {
		t.Run(name, func(t *testing.T) {
			leaf, _ := testSignedLeaf(t, ca, id, mutate)
			now := leaf.NotBefore.Add(time.Minute)
			if Verify(leaf, ca.roots, id, now) == nil {
				t.Fatal("signed invalid profile verified")
			}
		})
	}
}

func TestServerTLSRejectsInvalidConfigurationAndUnverifiedPeer(t *testing.T) {
	ca := testAuthority(t)
	_, local := testSignedLeaf(t, ca, Identity{NodeID: otherNodeID, Role: contract.RoleController}, nil)
	_, otherKey := testKey(t)
	for name, input := range map[string]struct {
		cert  tls.Certificate
		roots *x509.CertPool
		role  contract.Role
	}{
		"nil roots":           {local, nil, contract.RoleRelay},
		"empty roots":         {local, x509.NewCertPool(), contract.RoleRelay},
		"unknown role":        {local, ca.roots, "admin"},
		"missing certificate": {tls.Certificate{}, ca.roots, contract.RoleRelay},
		"missing key":         {tls.Certificate{Certificate: local.Certificate}, ca.roots, contract.RoleRelay},
		"mismatched key":      {tls.Certificate{Certificate: local.Certificate, PrivateKey: otherKey}, ca.roots, contract.RoleRelay},
		"invalid DER":         {tls.Certificate{Certificate: [][]byte{[]byte("invalid")}, PrivateKey: local.PrivateKey}, ca.roots, contract.RoleRelay},
	} {
		t.Run(name, func(t *testing.T) {
			if config, err := ServerTLS(input.cert, input.roots, input.role); err == nil || config != nil {
				t.Fatal("invalid TLS configuration admitted")
			}
		})
	}
	config, err := ServerTLS(local, ca.roots, contract.RoleRelay)
	if err != nil {
		t.Fatal(err)
	}
	if config.MinVersion != tls.VersionTLS13 || config.ClientAuth != tls.RequireAndVerifyClientCert || config.InsecureSkipVerify || config.VerifyConnection == nil {
		t.Fatal("missing mTLS protection")
	}
	if config.VerifyConnection(tls.ConnectionState{}) == nil {
		t.Fatal("absent peer admitted")
	}
	leaf, _ := testIssuedLeaf(t, ca, Identity{NodeID: testNodeID, Role: contract.RoleRelay}, testNow, time.Hour)
	if config.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}}) == nil {
		t.Fatal("unverified peer admitted")
	}
}

func TestServerTLSRealHandshakes(t *testing.T) {
	ca := testAuthority(t)
	serverID := Identity{NodeID: otherNodeID, Role: contract.RoleController}
	_, local := testSignedLeaf(t, ca, serverID, func(c *x509.Certificate) { c.DNSNames = []string{"controller.smartdns.test"} })
	relayID := Identity{NodeID: testNodeID, Role: contract.RoleRelay}
	_, relay := testIssuedLeaf(t, ca, relayID, testNow, time.Hour)
	_, exit := testIssuedLeaf(t, ca, Identity{NodeID: testNodeID, Role: contract.RoleExit}, testNow, time.Hour)
	_, wrongCA := testIssuedLeaf(t, testAuthority(t), relayID, testNow, time.Hour)
	_, unknown := testSignedLeaf(t, ca, relayID, func(c *x509.Certificate) { c.URIs = []*url.URL{testURL(t, "spiffe://smartdns/admin/"+testNodeID)} })
	_, duplicate := testSignedLeaf(t, ca, relayID, func(c *x509.Certificate) { c.URIs = append(c.URIs, c.URIs[0]) })
	_, cnOnly := testSignedLeaf(t, ca, relayID, func(c *x509.Certificate) { c.Subject.CommonName = c.URIs[0].String(); c.URIs = nil })
	_, expired := testIssuedLeaf(t, ca, relayID, testNow, time.Second)
	for _, tc := range []struct {
		name   string
		cert   *tls.Certificate
		now    time.Time
		maxTLS uint16
		wantOK bool
	}{
		{"valid relay", &relay, testNow, tls.VersionTLS13, true},
		{"absent peer", nil, testNow, tls.VersionTLS13, false},
		{"wrong role", &exit, testNow, tls.VersionTLS13, false},
		{"wrong CA", &wrongCA, testNow, tls.VersionTLS13, false},
		{"unknown URI", &unknown, testNow, tls.VersionTLS13, false},
		{"duplicate URI", &duplicate, testNow, tls.VersionTLS13, false},
		{"CN only", &cnOnly, testNow, tls.VersionTLS13, false},
		{"expired peer", &expired, testNow.Add(time.Minute), tls.VersionTLS13, false},
		{"TLS 1.2", &relay, testNow, tls.VersionTLS12, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, err := ServerTLS(local, ca.roots, contract.RoleRelay)
			if err != nil {
				t.Fatal(err)
			}
			server.Time = func() time.Time { return tc.now }
			client := &tls.Config{
				RootCAs: ca.roots, ServerName: "controller.smartdns.test", MaxVersion: tc.maxTLS,
				Time: func() time.Time { return tc.now },
				VerifyConnection: func(state tls.ConnectionState) error {
					return Verify(state.PeerCertificates[0], ca.roots, serverID, tc.now)
				},
			}
			if tc.cert != nil {
				client.Certificates = []tls.Certificate{*tc.cert}
			}
			serverErr, clientErr := testHandshake(t, server, client)
			if tc.wantOK && (serverErr != nil || clientErr != nil) {
				t.Fatalf("valid handshake failed: server=%v client=%v", serverErr, clientErr)
			}
			if !tc.wantOK && serverErr == nil {
				t.Fatalf("invalid peer admitted; client error=%v", clientErr)
			}
		})
	}
}

type testCA struct {
	certPEM, keyPEM []byte
	cert            *x509.Certificate
	key             ed25519.PrivateKey
	roots           *x509.CertPool
}

func testAuthority(t *testing.T) testCA {
	t.Helper()
	certPEM, keyPEM, err := NewCA(testNow)
	if err != nil {
		t.Fatal(err)
	}
	cert := testCertificate(t, certPEM)
	block, rest := pem.Decode(keyPEM)
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		t.Fatal("expected one PKCS#8 private key PEM block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		t.Fatal("CA key must be Ed25519")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("invalid CA PEM")
	}
	return testCA{certPEM: certPEM, keyPEM: keyPEM, cert: cert, key: key, roots: roots}
}

func testCertificate(t *testing.T, data []byte) *x509.Certificate {
	t.Helper()
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		t.Fatal("expected one certificate PEM block")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func testKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, key
}

func testIssuedLeaf(t *testing.T, ca testCA, id Identity, now time.Time, lifetime time.Duration) (*x509.Certificate, tls.Certificate) {
	t.Helper()
	pub, key := testKey(t)
	data, err := Issue(ca.certPEM, ca.keyPEM, id, pub, now, lifetime)
	if err != nil {
		t.Fatal(err)
	}
	cert := testCertificate(t, data)
	if !cert.PublicKey.(ed25519.PublicKey).Equal(pub) {
		t.Fatal("issued certificate changed public key")
	}
	return cert, tls.Certificate{Certificate: [][]byte{cert.Raw}, PrivateKey: key, Leaf: cert}
}

func testSignedLeaf(t *testing.T, ca testCA, id Identity, mutate func(*x509.Certificate)) (*x509.Certificate, tls.Certificate) {
	t.Helper()
	pub, key := testKey(t)
	u, err := URI(id)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(42), NotBefore: testNow, NotAfter: testNow.Add(time.Hour),
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		URIs:        []*url.URL{u},
	}
	if mutate != nil {
		mutate(template)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, pub, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: cert}
}

func testURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func testHandshake(t *testing.T, serverConfig, clientConfig *tls.Config) (error, error) {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	deadline := time.Now().Add(3 * time.Second)
	if err := serverConn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := clientConn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	serverResult := make(chan error, 1)
	go func() {
		serverResult <- tls.Server(serverConn, serverConfig).Handshake()
	}()
	clientErr := tls.Client(clientConn, clientConfig).Handshake()
	// Unblock the server when a TLS 1.3 client has already finished or rejected.
	clientConn.Close()
	return <-serverResult, clientErr
}
