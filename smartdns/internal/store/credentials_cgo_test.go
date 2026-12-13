//go:build cgo

package store

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/enrollment"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

type credentialFixture struct {
	s         *Store
	id        identity.Identity
	ca, caKey []byte
	certPEM   []byte
	cert      *x509.Certificate
	keyHash   string
	issued    time.Time
	publicKey ed25519.PublicKey
}

func newCredentialFixture(t *testing.T) credentialFixture {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	f := credentialFixture{s: s, id: identity.Identity{NodeID: "b8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}, issued: time.Now().UTC().Truncate(time.Second).Add(-time.Minute)}
	// Expired-leaf fixtures issue two hours before f.issued. Keep their entire
	// signed validity within the fixture CA so expiry reaches authorization.
	f.ca, f.caKey, err = identity.NewCA(f.issued.Add(-24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	f.publicKey, _, err = ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f.certPEM, err = identity.Issue(f.ca, f.caKey, f.id, f.publicKey, f.issued, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	f.cert, f.keyHash = parseCredentialFixture(t, f.certPEM)
	return f
}

func parseCredentialFixture(t *testing.T, data []byte) (*x509.Certificate, string) {
	t.Helper()
	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatal("fixture certificate PEM missing")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(key)
	return cert, hex.EncodeToString(sum[:])
}

func (f credentialFixture) enroll(t *testing.T) {
	t.Helper()
	_, grant, err := enrollment.NewGrant(f.id, f.issued, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = f.s.RegisterGrant(ctx, grant); err != nil {
		t.Fatal(err)
	}
	if err = f.s.CommitEnrollment(ctx, enrollment.Commit{TokenHash: grant.TokenHash, NodeID: f.id.NodeID, Role: f.id.Role, PublicKeyHash: f.keyHash, CertPEM: f.certPEM, Now: f.issued}); err != nil {
		t.Fatal(err)
	}
}

func (f credentialFixture) replacement(t *testing.T, id identity.Identity, issued time.Time, lifetime time.Duration) ([]byte, *x509.Certificate, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data, err := identity.Issue(f.ca, f.caKey, id, pub, issued, lifetime)
	if err != nil {
		t.Fatal(err)
	}
	cert, hash := parseCredentialFixture(t, data)
	return data, cert, hash
}

func TestNativeCredentialsPinCompleteCertificateAndKey(t *testing.T) {
	f := newCredentialFixture(t)
	ctx := context.Background()
	if err := f.s.AuthorizePeer(ctx, f.cert); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing bootstrap row: %v", err)
	}
	f.enroll(t)
	if err := f.s.AuthorizePeer(ctx, f.cert); err != nil {
		t.Fatalf("enrolled leaf rejected: %v", err)
	}
	// A new serial/signature with the same key is not the pinned credential.
	issuedAgain, err := identity.Issue(f.ca, f.caKey, f.id, f.publicKey, f.issued, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := parseCredentialFixture(t, issuedAgain)
	if err = f.s.AuthorizePeer(ctx, other); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("same-key alternate certificate accepted: %v", err)
	}
	_, replacement, _ := f.replacement(t, f.id, f.issued, time.Hour)
	if err = f.s.AuthorizePeer(ctx, replacement); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("unpinned replacement accepted: %v", err)
	}
	if err = f.s.RevokeIdentity(ctx, f.id.NodeID); err != nil {
		t.Fatal(err)
	}
	if err = f.s.AuthorizePeer(ctx, f.cert); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("revoked credential admitted: %v", err)
	}
}

func TestNativeCredentialsRejectCorruptBinding(t *testing.T) {
	for _, tc := range []struct{ name, sql string }{
		{"role", "UPDATE enrolled_identities SET role='relay'"},
		{"digest", "UPDATE enrolled_identities SET public_key_hash='" + strings.Repeat("0", 64) + "'"},
		{"noncanonical_digest", "UPDATE enrolled_identities SET public_key_hash=upper(public_key_hash)"},
		{"certificate", "UPDATE enrolled_identities SET certificate='invalid certificate'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCredentialFixture(t)
			f.enroll(t)
			if _, err := f.s.db.ExecContext(context.Background(), tc.sql); err != nil {
				t.Fatal(err)
			}
			if err := f.s.AuthorizePeer(context.Background(), f.cert); !errors.Is(err, ErrPeerDenied) {
				t.Fatalf("corrupt credential admitted or treated as absent: %v", err)
			}
		})
	}
}

func TestNativeCredentialsUseSignedDERAndValidity(t *testing.T) {
	f := newCredentialFixture(t)
	f.enroll(t)
	ctx := context.Background()
	_, expired, _ := f.replacement(t, f.id, f.issued.Add(-2*time.Hour), time.Hour)
	_, future, _ := f.replacement(t, f.id, f.issued.Add(2*time.Hour), time.Hour)
	for _, cert := range []*x509.Certificate{nil, {}, {Raw: []byte("invalid DER")}, expired, future} {
		if err := f.s.AuthorizePeer(ctx, cert); !errors.Is(err, ErrPeerDenied) {
			t.Fatalf("invalid/expired/future certificate authorized: %v", err)
		}
	}
	// Caller-mutated fields must not replace the signed identity or public key.
	_, foreign, _ := f.replacement(t, identity.Identity{NodeID: "c8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}, f.issued, time.Hour)
	forged := *f.cert
	forged.Raw = foreign.Raw
	if err := f.s.AuthorizePeer(ctx, &forged); !errors.Is(err, ErrNotFound) {
		t.Fatalf("request used unsigned fields instead of DER identity: %v", err)
	}
	// A caller cannot mark an otherwise expired signed certificate current.
	forged = *f.cert
	forged.Raw = expired.Raw
	if err := f.s.AuthorizePeer(ctx, &forged); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("unsigned validity bypass: %v", err)
	}
}

func TestNativeCredentialsRotationCASPersistsAcrossReopen(t *testing.T) {
	f := newCredentialFixture(t)
	f.enroll(t)
	ctx := context.Background()
	data, replacement, nextHash := f.replacement(t, f.id, f.issued, time.Hour)
	if err := f.s.RotateIdentity(ctx, f.id.NodeID, f.keyHash, data); err != nil {
		t.Fatal(err)
	}
	if err := f.s.AuthorizePeer(ctx, f.cert); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("old credential survived rotation: %v", err)
	}
	if err := f.s.AuthorizePeer(ctx, replacement); err != nil {
		t.Fatalf("new credential unavailable: %v", err)
	}
	other, _, _ := f.replacement(t, f.id, f.issued, time.Hour)
	if err := f.s.RotateIdentity(ctx, f.id.NodeID, f.keyHash, other); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale rotation accepted: %v", err)
	}
	var path string
	var sequence int
	if err := f.s.db.QueryRowContext(ctx, "SELECT seq,file FROM pragma_database_list WHERE name='main'").Scan(&sequence, &path); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.AuthorizePeer(ctx, replacement); err != nil {
		t.Fatalf("rotation lost on restart: %v", err)
	}
	if err = s.AuthorizePeer(ctx, f.cert); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("restart revived old credential: %v", err)
	}
	if err = s.RevokeIdentity(ctx, f.id.NodeID); err != nil {
		t.Fatal(err)
	}
	if err = s.RotateIdentity(ctx, f.id.NodeID, nextHash, other); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("rotation revived revoked identity: %v", err)
	}
	if err = s.AuthorizePeer(ctx, replacement); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("revocation lost: %v", err)
	}
}

func TestNativeCredentialsRotationValidatesReplacement(t *testing.T) {
	for _, name := range []string{"wrong_node", "wrong_role", "expired", "future", "same_key", "bad_pem", "leading_junk", "pem_headers", "multiple_pem", "oversized", "bad_expected_digest", "missing_row"} {
		t.Run(name, func(t *testing.T) {
			f := newCredentialFixture(t)
			if name != "missing_row" {
				f.enroll(t)
			}
			id, issued, lifetime := f.id, f.issued, time.Hour
			if name == "wrong_node" {
				id.NodeID = "c8229940-1234-4234-9234-123456789abc"
			}
			if name == "wrong_role" {
				id.Role = contract.RoleRelay
			}
			if name == "expired" {
				issued = issued.Add(-2 * time.Hour)
			}
			if name == "future" {
				issued = issued.Add(2 * time.Hour)
			}
			data, _, _ := f.replacement(t, id, issued, lifetime)
			expected := f.keyHash
			switch name {
			case "same_key":
				var err error
				data, err = identity.Issue(f.ca, f.caKey, f.id, f.publicKey, f.issued, time.Hour)
				if err != nil {
					t.Fatal(err)
				}
			case "bad_pem":
				data = []byte("invalid PEM")
			case "leading_junk":
				data = append([]byte("untrusted prefix\n"), data...)
			case "pem_headers":
				block, _ := pem.Decode(data)
				block.Headers = map[string]string{"Untrusted": "header"}
				data = pem.EncodeToMemory(block)
			case "multiple_pem":
				data = append(data, f.certPEM...)
			case "oversized":
				data = append(bytes.Repeat([]byte(" "), 16385), data...)
			case "bad_expected_digest":
				expected = strings.ToUpper(expected)
			}
			if err := f.s.RotateIdentity(context.Background(), f.id.NodeID, expected, data); err == nil {
				t.Fatal("invalid replacement authorized")
			}
			if name != "missing_row" {
				if err := f.s.AuthorizePeer(context.Background(), f.cert); err != nil {
					t.Fatalf("failed rotation changed existing credential: %v", err)
				}
			}
		})
	}
}

func TestNativeCredentialsRotationConcurrentCASAndRevocation(t *testing.T) {
	f := newCredentialFixture(t)
	f.enroll(t)
	ctx := context.Background()
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		data, _, _ := f.replacement(t, f.id, f.issued, time.Hour)
		wg.Add(1)
		go func() { defer wg.Done(); <-start; results <- f.s.RotateIdentity(ctx, f.id.NodeID, f.keyHash, data) }()
	}
	close(start)
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatalf("unexpected CAS failure: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("CAS winners=%d want=1", wins)
	}
	var currentHash string
	if err := f.s.db.QueryRowContext(ctx, "SELECT public_key_hash FROM enrolled_identities WHERE node_id=?", f.id.NodeID).Scan(&currentHash); err != nil {
		t.Fatal(err)
	}
	data, next, _ := f.replacement(t, f.id, f.issued, time.Hour)
	start = make(chan struct{})
	results = make(chan error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); <-start; results <- f.s.RotateIdentity(ctx, f.id.NodeID, currentHash, data) }()
	go func() { defer wg.Done(); <-start; results <- f.s.RevokeIdentity(ctx, f.id.NodeID) }()
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil && !errors.Is(err, ErrPeerDenied) && !errors.Is(err, ErrConflict) {
			t.Fatalf("concurrent revoke/rotate: %v", err)
		}
	}
	if err := f.s.AuthorizePeer(ctx, next); !errors.Is(err, ErrPeerDenied) {
		t.Fatalf("rotation overrode revocation: %v", err)
	}
}

func TestNativeCredentialsDatabaseAndCommitErrorsDeny(t *testing.T) {
	for _, name := range []string{"canceled", "closed", "query_error", "update_error", "commit_error"} {
		t.Run(name, func(t *testing.T) {
			f := newCredentialFixture(t)
			f.enroll(t)
			ctx := context.Background()
			data, next, _ := f.replacement(t, f.id, f.issued, time.Hour)
			switch name {
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "closed":
				if err := f.s.Close(); err != nil {
					t.Fatal(err)
				}
			case "query_error":
				if _, err := f.s.db.ExecContext(ctx, "ALTER TABLE enrolled_identities RENAME TO unavailable_fixture_identities"); err != nil {
					t.Fatal(err)
				}
			case "update_error":
				if _, err := f.s.db.ExecContext(ctx, "CREATE TRIGGER credential_update_failure BEFORE UPDATE ON enrolled_identities BEGIN SELECT RAISE(ABORT,'fixture update failure'); END"); err != nil {
					t.Fatal(err)
				}
			case "commit_error":
				for _, query := range []string{
					"CREATE TABLE credential_parent(id INTEGER PRIMARY KEY)",
					"CREATE TABLE credential_child(parent_id INTEGER REFERENCES credential_parent(id) DEFERRABLE INITIALLY DEFERRED)",
					"CREATE TRIGGER credential_commit_failure AFTER UPDATE ON enrolled_identities BEGIN INSERT INTO credential_child VALUES(99); END",
				} {
					if _, err := f.s.db.ExecContext(ctx, query); err != nil {
						t.Fatal(err)
					}
				}
			}
			if name == "canceled" || name == "closed" || name == "query_error" {
				if err := f.s.AuthorizePeer(ctx, f.cert); err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrPeerDenied) {
					t.Fatalf("database failure became authorization/fallback: %v", err)
				}
			}
			if err := f.s.RotateIdentity(ctx, f.id.NodeID, f.keyHash, data); err == nil {
				t.Fatal("uncertain/failed rotation reported success")
			}
			if name == "update_error" || name == "commit_error" {
				if err := f.s.AuthorizePeer(ctx, f.cert); err != nil {
					t.Fatalf("failed update lost old credential: %v", err)
				}
				if err := f.s.AuthorizePeer(ctx, next); !errors.Is(err, ErrPeerDenied) {
					t.Fatalf("failed update published replacement: %v", err)
				}
			}
		})
	}
}
