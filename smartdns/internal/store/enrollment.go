package store

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"

	"github.com/robin808far/VPN-AIO/smartdns/internal/enrollment"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

func validDigest(value string) bool {
	b, err := hex.DecodeString(value)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == value
}

// RegisterGrant stores a hash only; the bearer token is returned by NewGrant and
// must travel over a separately authenticated bootstrap channel.
func (s *Store) RegisterGrant(ctx context.Context, g enrollment.Grant) error {
	id := identity.Identity{NodeID: g.NodeID, Role: g.Role}
	if !validDigest(g.TokenHash) || id.Validate() != nil || g.ExpiresAt.IsZero() {
		return ErrConflict
	}
	return s.transaction(ctx, func(tx queryTx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO enrollment_grants(token_hash,node_id,role,expires_at,consumed) VALUES(?,?,?,?,0)", g.TokenHash, g.NodeID, string(g.Role), g.ExpiresAt.UnixNano())
		return err
	})
}

// CommitEnrollment atomically consumes an unexpired node/role-bound token and
// inserts the public certificate. No successful certificate is returned before
// this commit by the enrollment service.
func (s *Store) CommitEnrollment(ctx context.Context, c enrollment.Commit) error {
	if !validDigest(c.TokenHash) || !validDigest(c.PublicKeyHash) || c.Now.IsZero() {
		return ErrConflict
	}
	block, rest := pem.Decode(c.CertPEM)
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 || len(c.CertPEM) > 16384 {
		return ErrConflict
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return ErrConflict
	}
	id, err := identity.FromCertificate(cert)
	if err != nil || id.NodeID != c.NodeID || id.Role != c.Role || c.Now.Before(cert.NotBefore) || !c.Now.Before(cert.NotAfter) {
		return ErrConflict
	}
	pub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(pub)
	if hex.EncodeToString(digest[:]) != c.PublicKeyHash {
		return ErrConflict
	}
	return s.transaction(ctx, func(tx queryTx) error {
		r, err := tx.ExecContext(ctx, "UPDATE enrollment_grants SET consumed=1 WHERE token_hash=? AND node_id=? AND role=? AND expires_at>? AND consumed=0", c.TokenHash, c.NodeID, string(c.Role), c.Now.UnixNano())
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("enrollment grant unavailable")
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO enrolled_identities(node_id,role,public_key_hash,certificate,revoked) VALUES(?,?,?,?,0)", c.NodeID, string(c.Role), c.PublicKeyHash, c.CertPEM)
		return err
	})
}

func (s *Store) RevokeIdentity(ctx context.Context, id string) error {
	return s.transaction(ctx, func(tx queryTx) error {
		r, err := tx.ExecContext(ctx, "UPDATE enrolled_identities SET revoked=1 WHERE node_id=?", id)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrNotFound
		}
		return nil
	})
}
