package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

// ErrPeerDenied means a credential is revoked, invalid or no longer pinned.
// It must never be interpreted as an absent bootstrap registry entry.
var ErrPeerDenied = errors.New("peer credential denied")

// AuthorizePeer reads the current enrollment row without caching. TLS chain
// verification and the management role/UUID allowlist remain the caller's job.
// Only a successful query with no row returns ErrNotFound: the caller may then
// explicitly allow its pre-enrolled offline bootstrap peer. Existing rows always
// require an unrevoked role, full leaf DER and canonical SPKI SHA-256 match.
// Admission linearizes at the row read; an already admitted request may finish
// after a concurrent rotation/revocation commits. Revocation rows are retained.
func (s *Store) AuthorizePeer(ctx context.Context, peer *x509.Certificate) error {
	if ctx == nil {
		return errors.New("peer authorization requires a context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if peer == nil {
		return ErrPeerDenied
	}
	leaf, id, digest, err := credentialDER(peer.Raw)
	if err != nil || !credentialCurrent(leaf, time.Now()) {
		return ErrPeerDenied
	}
	if s == nil || s.db == nil {
		return ErrUnavailable
	}
	var role, pinnedDigest string
	var certificate []byte
	var revoked bool
	err = s.db.QueryRowContext(ctx, "SELECT role,public_key_hash,certificate,revoked FROM enrolled_identities WHERE node_id=?", id.NodeID).Scan(&role, &pinnedDigest, &certificate, &revoked)
	if err := ctx.Err(); err != nil {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read peer credential: %w", err)
	}
	if revoked || role != string(id.Role) || !validDigest(pinnedDigest) || pinnedDigest != digest {
		return ErrPeerDenied
	}
	pinned, pinnedID, pinnedKey, err := credentialPEM(certificate)
	if err != nil || pinnedID != id || pinnedKey != pinnedDigest || !bytes.Equal(pinned.Raw, leaf.Raw) || !credentialCurrent(leaf, time.Now()) {
		return ErrPeerDenied
	}
	return nil
}

// RotateIdentity is a local, explicitly authorized registry operation, not a
// public enrollment endpoint. The caller obtains a correctly signed replacement
// and proves possession separately; normal TLS still verifies its trust chain.
// A new key is required so expectedKeyHash is a single-use CAS token. Rotation
// can replace an expired credential but never revive a revoked identity or change
// its role. Update, affected-row and commit errors all return failure; callers
// must reconcile uncertain results rather than blindly retry a stale digest.
func (s *Store) RotateIdentity(ctx context.Context, nodeID, expectedKeyHash string, newCertPEM []byte) error {
	if ctx == nil {
		return errors.New("identity rotation requires a context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validDigest(expectedKeyHash) {
		return ErrConflict
	}
	leaf, id, digest, err := credentialPEM(newCertPEM)
	if err != nil || id.NodeID != nodeID || digest == expectedKeyHash || !credentialCurrent(leaf, time.Now()) {
		return ErrConflict
	}
	if s == nil || s.db == nil {
		return ErrUnavailable
	}
	// Persist canonical public certificate bytes derived from the validated DER.
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw})
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin identity rotation: %w", err)
	}
	defer tx.Rollback()
	var role, pinnedDigest string
	var pinnedPEM []byte
	var revoked bool
	err = tx.QueryRowContext(ctx, "SELECT role,public_key_hash,certificate,revoked FROM enrolled_identities WHERE node_id=?", nodeID).Scan(&role, &pinnedDigest, &pinnedPEM, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read identity for rotation: %w", err)
	}
	if revoked {
		return ErrPeerDenied
	}
	pinned, pinnedID, pinnedKey, err := credentialPEM(pinnedPEM)
	if err != nil || pinned == nil || pinnedID != id || role != string(id.Role) || !validDigest(pinnedDigest) || pinnedKey != pinnedDigest {
		return ErrPeerDenied
	}
	if expectedKeyHash != pinnedDigest || !credentialCurrent(leaf, time.Now()) {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, "UPDATE enrolled_identities SET public_key_hash=?,certificate=? WHERE node_id=? AND role=? AND public_key_hash=? AND certificate=? AND revoked=0", digest, certificate, nodeID, role, expectedKeyHash, pinnedPEM)
	if err != nil {
		return fmt.Errorf("update identity credential: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("confirm identity rotation: %w", err)
	}
	if count != 1 {
		return ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit identity rotation: %w", err)
	}
	return nil
}

func credentialPEM(data []byte) (*x509.Certificate, identity.Identity, string, error) {
	if len(data) == 0 || len(data) > 16384 {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	data = bytes.TrimSpace(data)
	if !bytes.HasPrefix(data, []byte("-----BEGIN CERTIFICATE-----")) ||
		!bytes.HasSuffix(data, []byte("-----END CERTIFICATE-----")) ||
		bytes.Count(data, []byte("-----BEGIN ")) != 1 || bytes.Count(data, []byte("-----END ")) != 1 {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	return credentialDER(block.Bytes)
}

func credentialDER(data []byte) (*x509.Certificate, identity.Identity, string, error) {
	if len(data) == 0 || len(data) > 16384 {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	leaf, err := x509.ParseCertificate(data)
	if err != nil {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	id, err := identity.FromCertificate(leaf)
	if err != nil || !leaf.BasicConstraintsValid || leaf.KeyUsage != x509.KeyUsageDigitalSignature ||
		!leaf.NotAfter.After(leaf.NotBefore) || leaf.NotAfter.Sub(leaf.NotBefore) > 24*time.Hour {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	client, server := false, false
	for _, usage := range leaf.ExtKeyUsage {
		client = client || usage == x509.ExtKeyUsageClientAuth
		server = server || usage == x509.ExtKeyUsageServerAuth
	}
	if !client || !server || len(leaf.ExtKeyUsage) != 2 || len(leaf.UnknownExtKeyUsage) != 0 {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	publicKey, err := x509.MarshalPKIXPublicKey(leaf.PublicKey)
	if err != nil {
		return nil, identity.Identity{}, "", ErrPeerDenied
	}
	digest := sha256.Sum256(publicKey)
	return leaf, id, hex.EncodeToString(digest[:]), nil
}

func credentialCurrent(cert *x509.Certificate, now time.Time) bool {
	return cert != nil && !now.Before(cert.NotBefore) && !now.After(cert.NotAfter)
}
