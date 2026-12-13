//go:build cgo

package store

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/enrollment"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

func TestNativeEnrollmentSingleUseAndDurability(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	id := identity.Identity{NodeID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleRelay}
	token, grant, err := enrollment.NewGrant(id, now, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RegisterGrant(ctx, grant); err != nil {
		t.Fatal(err)
	}
	ca, key, err := identity.NewCA(now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "untrusted-name"}}, private)
	if err != nil {
		t.Fatal(err)
	}
	body := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr})
	cert, err := enrollment.Enroll(ctx, s, grant, token, body, ca, key, now)
	if err != nil || len(cert) == 0 {
		t.Fatalf("enrollment %v", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if cert, err = enrollment.Enroll(ctx, s, grant, token, body, ca, key, now); err == nil || len(cert) != 0 {
		t.Fatal("consumed grant replayed after restart")
	}
	if err = s.RevokeIdentity(ctx, id.NodeID); err != nil {
		t.Fatal(err)
	}
	var revoked bool
	if err = s.db.QueryRowContext(ctx, "SELECT revoked FROM enrolled_identities WHERE node_id=?", id.NodeID).Scan(&revoked); err != nil || !revoked {
		t.Fatal("revocation not persisted")
	}
}
