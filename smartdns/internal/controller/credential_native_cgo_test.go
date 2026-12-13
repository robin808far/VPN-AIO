//go:build cgo

package controller

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/enrollment"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestNativeManagementCredentialTransition(t *testing.T) {
	for _, rotation := range []bool{false, true} {
		name := "revocation"
		if rotation {
			name = "rotation"
		}
		t.Run(name, func(t *testing.T) {
			exerciseCredentialTransition(t, rotation, func(t *testing.T, old, next tls.Certificate) (PeerCredentials, func() error) {
				ctx := context.Background()
				s, err := store.Open(ctx, t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { s.Close() })
				leaf, err := x509.ParseCertificate(old.Certificate[0])
				if err != nil {
					t.Fatal(err)
				}
				id, err := identity.FromCertificate(leaf)
				if err != nil {
					t.Fatal(err)
				}
				keyDER, err := x509.MarshalPKIXPublicKey(leaf.PublicKey)
				if err != nil {
					t.Fatal(err)
				}
				digest := sha256.Sum256(keyDER)
				keyHash := hex.EncodeToString(digest[:])
				now := time.Now()
				_, grant, err := enrollment.NewGrant(id, now, time.Minute)
				if err != nil {
					t.Fatal(err)
				}
				if err = s.RegisterGrant(ctx, grant); err != nil {
					t.Fatal(err)
				}
				cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: old.Certificate[0]})
				if err = s.CommitEnrollment(ctx, enrollment.Commit{TokenHash: grant.TokenHash, NodeID: id.NodeID, Role: id.Role, PublicKeyHash: keyHash, CertPEM: cert, Now: now}); err != nil {
					t.Fatal(err)
				}
				return s, func() error {
					if rotation {
						return s.RotateIdentity(ctx, id.NodeID, keyHash, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: next.Certificate[0]}))
					}
					return s.RevokeIdentity(ctx, id.NodeID)
				}
			})
		})
	}
}
