package enrollment_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/enrollment"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

const (
	nodeID      = "a8229940-1234-4234-9234-123456789abc"
	otherNodeID = "b8229940-1234-4234-9234-123456789abc"
)

var now = time.Date(2026, time.December, 12, 12, 0, 0, 123456789, time.UTC)

func TestNewGrantCreatesBoundedHashedTokens(t *testing.T) {
	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		t.Run(string(role), func(t *testing.T) {
			id := identity.Identity{NodeID: nodeID, Role: role}
			for _, lifetime := range []time.Duration{time.Nanosecond, time.Second, 15 * time.Minute} {
				token, grant, err := enrollment.NewGrant(id, now, lifetime)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
				if err != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != token {
					t.Fatal("token must be canonical raw URL base64 of 32 random bytes")
				}
				if grant.TokenHash != digest([]byte(token)) || grant.TokenHash == token || grant.NodeID != id.NodeID || grant.Role != id.Role || !grant.ExpiresAt.Equal(now.Add(lifetime)) {
					t.Fatal("grant must contain only the token hash, bound identity and exact expiry")
				}
				second, secondGrant, err := enrollment.NewGrant(id, now, lifetime)
				if err != nil || token == second || grant.TokenHash == secondGrant.TokenHash {
					t.Fatal("new grants must use fresh randomness")
				}
			}
		})
	}
}

func TestNewGrantRejectsInvalidInputs(t *testing.T) {
	validID := identity.Identity{NodeID: nodeID, Role: contract.RoleRelay}
	for name, input := range map[string]struct {
		id       identity.Identity
		now      time.Time
		lifetime time.Duration
	}{
		"missing identity":  {identity.Identity{}, now, time.Minute},
		"invalid UUID":      {identity.Identity{NodeID: "../node", Role: contract.RoleRelay}, now, time.Minute},
		"uppercase UUID":    {identity.Identity{NodeID: strings.ToUpper(nodeID), Role: contract.RoleRelay}, now, time.Minute},
		"unknown role":      {identity.Identity{NodeID: nodeID, Role: "admin"}, now, time.Minute},
		"zero time":         {validID, time.Time{}, time.Minute},
		"year zero":         {validID, time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC), time.Minute},
		"year overflow":     {validID, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), time.Minute},
		"expiry overflow":   {validID, time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), time.Minute},
		"zero lifetime":     {validID, now, 0},
		"negative lifetime": {validID, now, -time.Nanosecond},
		"excess lifetime":   {validID, now, 15*time.Minute + time.Nanosecond},
	} {
		t.Run(name, func(t *testing.T) {
			token, grant, err := enrollment.NewGrant(input.id, input.now, input.lifetime)
			if err == nil || token != "" || grant != (enrollment.Grant{}) {
				t.Fatal("invalid input must not yield a token or grant")
			}
		})
	}
}

func TestEnrollCommitsOnlyGrantedIdentityAndCSRPublicKey(t *testing.T) {
	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		t.Run(string(role), func(t *testing.T) {
			f := fixture(t, role)
			attackerURI, err := identity.URI(identity.Identity{NodeID: otherNodeID, Role: contract.RoleController})
			if err != nil {
				t.Fatal(err)
			}
			caConstraint, err := asn1.Marshal(struct{ IsCA bool }{true})
			if err != nil {
				t.Fatal(err)
			}
			csrPEM, pub := makeCSR(t, &x509.CertificateRequest{
				Subject:        pkix.Name{CommonName: attackerURI.String(), Organization: []string{"attacker"}},
				URIs:           []*url.URL{attackerURI},
				DNSNames:       []string{"attacker.example"},
				EmailAddresses: []string{"attacker@example.test"},
				IPAddresses:    []net.IP{net.ParseIP("127.0.0.1")},
				ExtraExtensions: []pkix.Extension{{
					Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Critical: true, Value: caConstraint,
				}},
			})
			ctx := context.WithValue(context.Background(), contextKey{}, "request context")
			certPEM, err := enrollment.Enroll(ctx, f.registry, f.grant, f.token, csrPEM, f.caCert, f.caKey, now)
			if err != nil {
				t.Fatal(err)
			}
			cert := parseCertificate(t, certPEM)
			roots := x509.NewCertPool()
			if !roots.AppendCertsFromPEM(f.caCert) {
				t.Fatal("invalid fixture CA")
			}
			if err := identity.Verify(cert, roots, f.id, now); err != nil {
				t.Fatal(err)
			}
			if cert.Subject.CommonName != "" || len(cert.Subject.Organization) != 0 || len(cert.URIs) != 1 || len(cert.DNSNames) != 1 || cert.DNSNames[0] != nodeID+".smartdns.internal" || len(cert.IPAddresses) != 0 || len(cert.EmailAddresses) != 0 || cert.IsCA {
				t.Fatal("CSR-supplied names and CA privileges must not reach the issued certificate")
			}
			if !bytes.Equal(cert.RawSubjectPublicKeyInfo, publicKeyDER(t, pub)) {
				t.Fatal("issued certificate must bind the key proven by the CSR")
			}
			if !cert.NotBefore.Equal(now.Truncate(time.Second)) || !cert.NotAfter.Equal(now.Truncate(time.Second).Add(24*time.Hour)) {
				t.Fatal("certificate must use the trusted time and a 24-hour leaf lifetime")
			}
			commit := f.registry.last
			if f.registry.calls != 1 || !f.registry.consumed || len(f.registry.nodes) != 1 || f.registry.lastContext != ctx || commit.TokenHash != f.grant.TokenHash || commit.NodeID != f.id.NodeID || commit.Role != f.id.Role || commit.PublicKeyHash != digest(publicKeyDER(t, pub)) || !commit.Now.Equal(now) || !bytes.Equal(commit.CertPEM, certPEM) {
				t.Fatal("atomic registry commit must receive the granted identity, SPKI hash, signed leaf and trusted time")
			}
		})
	}
}

func TestEnrollRejectsWrongOrNoncanonicalTokenBeforeCommit(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	wrong, _, err := enrollment.NewGrant(f.id, now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	lastIndex := strings.IndexByte(alphabet, f.token[len(f.token)-1])
	aliased := f.token[:len(f.token)-1] + string(alphabet[lastIndex+1])
	for name, token := range map[string]string{
		"wrong token": wrong, "empty token": "", "short token": f.token[:42],
		"padded token": f.token + "=", "newline": f.token + "\n",
		"invalid alphabet": strings.Repeat("!", 43), "nonzero pad bits": aliased,
		"oversized token": strings.Repeat("a", 16385),
	} {
		t.Run(name, func(t *testing.T) {
			grant := f.grant
			if name != "wrong token" {
				// Even a matching stored digest must not admit a malformed token.
				grant.TokenHash = digest([]byte(token))
			}
			registry := newRegistry(grant)
			cert, err := enrollment.Enroll(context.Background(), registry, grant, token, f.csr, f.caCert, f.caKey, now)
			if err == nil || cert != nil || registry.calls != 0 || registry.consumed {
				t.Fatal("invalid token must fail before committing or returning a certificate")
			}
			if name == "wrong token" && strings.Contains(err.Error(), token) {
				t.Fatal("error disclosed the enrollment token")
			}
		})
	}
}

func TestEnrollRejectsInvalidGrantAndTrustedTimeBeforeCommit(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	for name, mutate := range map[string]func(*enrollment.Grant, *time.Time){
		"invalid UUID":       func(g *enrollment.Grant, _ *time.Time) { g.NodeID = "not-a-uuid" },
		"unknown role":       func(g *enrollment.Grant, _ *time.Time) { g.Role = "admin" },
		"missing digest":     func(g *enrollment.Grant, _ *time.Time) { g.TokenHash = "" },
		"short digest":       func(g *enrollment.Grant, _ *time.Time) { g.TokenHash = "00" },
		"nonhex digest":      func(g *enrollment.Grant, _ *time.Time) { g.TokenHash = strings.Repeat("z", 64) },
		"uppercase digest":   func(g *enrollment.Grant, _ *time.Time) { g.TokenHash = strings.ToUpper(g.TokenHash) },
		"zero expiry":        func(g *enrollment.Grant, _ *time.Time) { g.ExpiresAt = time.Time{} },
		"excess pending TTL": func(g *enrollment.Grant, _ *time.Time) { g.ExpiresAt = now.Add(15*time.Minute + time.Nanosecond) },
		"at expiry":          func(g *enrollment.Grant, current *time.Time) { *current = g.ExpiresAt },
		"after expiry":       func(g *enrollment.Grant, current *time.Time) { *current = g.ExpiresAt.Add(time.Nanosecond) },
		"zero trusted time":  func(_ *enrollment.Grant, current *time.Time) { *current = time.Time{} },
		"invalid year":       func(_ *enrollment.Grant, current *time.Time) { *current = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) },
	} {
		t.Run(name, func(t *testing.T) {
			grant, current := f.grant, now
			mutate(&grant, &current)
			registry := newRegistry(grant)
			cert, err := enrollment.Enroll(context.Background(), registry, grant, f.token, f.csr, f.caCert, f.caKey, current)
			if err == nil || cert != nil || registry.calls != 0 || registry.consumed {
				t.Fatal("invalid grant or trusted time must fail before registry commit")
			}
		})
	}
}

func TestEnrollRejectsInvalidCSRBeforeCommit(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	block, _ := pem.Decode(f.csr)
	corrupt := bytes.Clone(block.Bytes)
	corrupt[len(corrupt)-1] ^= 1
	for name, csr := range map[string][]byte{
		"empty":                   nil,
		"garbage":                 []byte("not a CSR"),
		"raw DER":                 block.Bytes,
		"wrong PEM type":          pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: block.Bytes}),
		"legacy PEM type":         pem.EncodeToMemory(&pem.Block{Type: "NEW CERTIFICATE REQUEST", Bytes: block.Bytes}),
		"malformed DER":           pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: []byte("invalid")}),
		"trailing DER":            pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: append(bytes.Clone(block.Bytes), 0)}),
		"invalid proof of key":    pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: corrupt}),
		"headers":                 pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: block.Bytes, Headers: map[string]string{"Comment": "ignored"}}),
		"two CSRs":                append(bytes.Clone(f.csr), f.csr...),
		"trailing garbage":        append(bytes.Clone(f.csr), []byte("garbage")...),
		"leading garbage":         append([]byte("garbage\n"), f.csr...),
		"skipped malformed block": append([]byte("-----BEGIN CERTIFICATE REQUEST-----\ninvalid\n-----END CERTIFICATE REQUEST-----\n"), f.csr...),
		"nested BEGIN":            append([]byte("-----BEGIN CERTIFICATE REQUEST-----\ninvalid\n"), f.csr...),
		"over 16 KiB":             append(bytes.Clone(f.csr), bytes.Repeat([]byte(" "), 16385-len(f.csr))...),
	} {
		t.Run(name, func(t *testing.T) {
			registry := newRegistry(f.grant)
			cert, err := enrollment.Enroll(context.Background(), registry, f.grant, f.token, csr, f.caCert, f.caKey, now)
			if err == nil || cert != nil || registry.calls != 0 || registry.consumed {
				t.Fatal("malformed, oversized or unsigned CSR must fail before registry commit")
			}
		})
	}
}

func TestEnrollAcceptsCSRAt16KiBBoundAndJustBeforeExpiry(t *testing.T) {
	f := fixture(t, contract.RoleExit)
	csr := append(bytes.Clone(f.csr), bytes.Repeat([]byte(" "), 16384-len(f.csr))...)
	current := f.grant.ExpiresAt.Add(-time.Nanosecond)
	cert, err := enrollment.Enroll(context.Background(), f.registry, f.grant, f.token, csr, f.caCert, f.caKey, current)
	if err != nil || len(cert) == 0 || !f.registry.last.Now.Equal(current) || !f.registry.consumed {
		t.Fatalf("valid CSR at size bound before trusted expiry rejected: %v", err)
	}
}

func TestEnrollCommitFailureWithholdsCertificateAndAllowsRetry(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	failure := errors.New("durable commit unavailable")
	f.registry.fail = failure
	cert, err := enrollment.Enroll(context.Background(), f.registry, f.grant, f.token, f.csr, f.caCert, f.caKey, now)
	if !errors.Is(err, failure) || cert != nil || f.registry.calls != 1 || f.registry.consumed || len(f.registry.nodes) != 0 {
		t.Fatal("failed commit must return its error without returning a certificate or consuming the grant")
	}
	// The leaf has to exist before CommitEnrollment, but remains withheld.
	parseCertificate(t, f.registry.last.CertPEM)
	f.registry.fail = nil
	cert, err = enrollment.Enroll(context.Background(), f.registry, f.grant, f.token, f.csr, f.caCert, f.caKey, now)
	if err != nil || len(cert) == 0 || !f.registry.consumed || len(f.registry.nodes) != 1 {
		t.Fatalf("retry after rolled-back commit failed: %v", err)
	}
}

func TestEnrollReplayReturnsCertificateOnlyOnce(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	first, err := enrollment.Enroll(context.Background(), f.registry, f.grant, f.token, f.csr, f.caCert, f.caKey, now)
	if err != nil || len(first) == 0 {
		t.Fatalf("first enrollment failed: %v", err)
	}
	second, err := enrollment.Enroll(context.Background(), f.registry, f.grant, f.token, f.csr, f.caCert, f.caKey, now)
	if err == nil || second != nil || f.registry.calls != 2 || len(f.registry.nodes) != 1 {
		t.Fatal("replay must fail atomically and withhold its newly signed certificate")
	}
}

func TestEnrollConcurrentReplayReturnsOnlyOneCertificate(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	type result struct {
		cert []byte
		err  error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			<-start
			cert, err := enrollment.Enroll(context.Background(), f.registry, f.grant, f.token, f.csr, f.caCert, f.caKey, now)
			results <- result{cert: cert, err: err}
		})
	}
	close(start)
	workers.Wait()
	close(results)
	successes := 0
	for result := range results {
		if result.err == nil {
			if len(result.cert) == 0 {
				t.Fatal("successful commit returned no certificate")
			}
			successes++
		} else if result.cert != nil {
			t.Fatal("concurrent loser leaked a certificate")
		}
	}
	if successes != 1 || len(f.registry.nodes) != 1 || !f.registry.consumed {
		t.Fatal("only one enrollment may commit and return a certificate for a grant")
	}
}

func TestEnrollRegistryRechecksStoredIdentityAndExpiry(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	for name, mutate := range map[string]func(*enrollment.Grant, *time.Time, *string){
		"substituted node": func(g *enrollment.Grant, _ *time.Time, _ *string) { g.NodeID = otherNodeID },
		"substituted role": func(g *enrollment.Grant, _ *time.Time, _ *string) { g.Role = contract.RoleController },
		"extended expiry": func(g *enrollment.Grant, current *time.Time, _ *string) {
			*current = g.ExpiresAt
			g.ExpiresAt = g.ExpiresAt.Add(time.Minute)
		},
		"unregistered token": func(g *enrollment.Grant, _ *time.Time, token *string) {
			var err error
			*token, *g, err = enrollment.NewGrant(f.id, now, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			presented, current, token := f.grant, now, f.token
			mutate(&presented, &current, &token)
			registry := newRegistry(f.grant)
			cert, err := enrollment.Enroll(context.Background(), registry, presented, token, f.csr, f.caCert, f.caKey, current)
			if err == nil || cert != nil || registry.calls != 1 || registry.consumed || len(registry.nodes) != 0 {
				t.Fatal("registry must recheck persisted token, identity and expiry in the same transaction")
			}
		})
	}
}

func TestEnrollExistingNodeDoesNotConsumeGrant(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	f.registry.nodes[nodeID] = enrollment.Commit{NodeID: nodeID, Role: contract.RoleRelay}
	cert, err := enrollment.Enroll(context.Background(), f.registry, f.grant, f.token, f.csr, f.caCert, f.caKey, now)
	if err == nil || cert != nil || f.registry.consumed || len(f.registry.nodes) != 1 {
		t.Fatal("inventory insertion failure must not consume the token or return a certificate")
	}
}

func TestEnrollSigningFailureDoesNotCommit(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	otherCert, otherKey, err := identity.NewCA(now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for name, authority := range map[string]struct{ cert, key []byte }{
		"invalid certificate": {[]byte("invalid"), f.caKey},
		"invalid key":         {f.caCert, []byte("invalid")},
		"mismatched key":      {f.caCert, otherKey},
		"mismatched CA":       {otherCert, f.caKey},
	} {
		t.Run(name, func(t *testing.T) {
			registry := newRegistry(f.grant)
			cert, err := enrollment.Enroll(context.Background(), registry, f.grant, f.token, f.csr, authority.cert, authority.key, now)
			if err == nil || cert != nil || registry.calls != 0 || registry.consumed {
				t.Fatal("signing failure must not commit or return a certificate")
			}
		})
	}
}

func TestEnrollRejectsMissingDependenciesAndCanceledContext(t *testing.T) {
	f := fixture(t, contract.RoleRelay)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for name, input := range map[string]struct {
		ctx      context.Context
		registry enrollment.Registry
	}{
		"missing context":  {nil, f.registry},
		"missing registry": {context.Background(), nil},
		"canceled context": {canceled, f.registry},
	} {
		t.Run(name, func(t *testing.T) {
			cert, err := enrollment.Enroll(input.ctx, input.registry, f.grant, f.token, f.csr, f.caCert, f.caKey, now)
			if err == nil || cert != nil || f.registry.calls != 0 {
				t.Fatal("missing dependency or canceled context must not sign and commit")
			}
			if name == "canceled context" && !errors.Is(err, context.Canceled) {
				t.Fatal("context cancellation must be preserved")
			}
		})
	}
}

type contextKey struct{}

type testFixture struct {
	id            identity.Identity
	token         string
	grant         enrollment.Grant
	csr           []byte
	caCert, caKey []byte
	registry      *fakeRegistry
}

func fixture(t *testing.T, role contract.Role) testFixture {
	t.Helper()
	id := identity.Identity{NodeID: nodeID, Role: role}
	token, grant, err := enrollment.NewGrant(id, now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	caCert, caKey, err := identity.NewCA(now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := makeCSR(t, &x509.CertificateRequest{})
	return testFixture{id: id, token: token, grant: grant, csr: csr, caCert: caCert, caKey: caKey, registry: newRegistry(grant)}
}

func makeCSR(t *testing.T, template *x509.CertificateRequest) ([]byte, ed25519.PublicKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, template, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), pub
}

func parseCertificate(t *testing.T, certPEM []byte) *x509.Certificate {
	t.Helper()
	block, rest := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		t.Fatal("expected exactly one certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func publicKeyDER(t *testing.T, key any) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// fakeRegistry models atomic token consumption and inventory insertion only for
// this package's tests. It is deliberately not a production persistence adapter.
type fakeRegistry struct {
	mu          sync.Mutex
	grant       enrollment.Grant
	consumed    bool
	nodes       map[string]enrollment.Commit
	fail        error
	calls       int
	last        enrollment.Commit
	lastContext context.Context
}

func newRegistry(grant enrollment.Grant) *fakeRegistry {
	return &fakeRegistry{grant: grant, nodes: make(map[string]enrollment.Commit)}
}

func (r *fakeRegistry) CommitEnrollment(ctx context.Context, commit enrollment.Commit) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	r.last, r.lastContext = commit, ctx
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.fail != nil {
		return r.fail
	}
	if r.consumed || commit.TokenHash != r.grant.TokenHash || commit.NodeID != r.grant.NodeID || commit.Role != r.grant.Role || !commit.Now.Before(r.grant.ExpiresAt) {
		return errors.New("pending enrollment is absent, expired or bound to another identity")
	}
	if _, exists := r.nodes[commit.NodeID]; exists {
		return errors.New("node already enrolled")
	}
	if len(commit.CertPEM) == 0 || len(commit.PublicKeyHash) != 64 {
		return errors.New("missing enrollment credentials")
	}
	r.nodes[commit.NodeID] = commit
	r.consumed = true
	return nil
}
