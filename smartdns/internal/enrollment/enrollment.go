package enrollment

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

const (
	tokenBytes       = 32
	maxGrantLifetime = 15 * time.Minute
	maxCSRBytes      = 16 << 10
	leafLifetime     = 24 * time.Hour
)

// Grant is a pending authorization bound to one node UUID and role. TokenHash
// is lowercase hexadecimal SHA-256 of the canonical token string, not its
// decoded random bytes. Only the hash belongs in persistent storage.
type Grant struct {
	TokenHash string
	NodeID    string
	Role      contract.Role
	ExpiresAt time.Time
}

// NewGrant generates a fresh 32-byte random raw URL base64 token and its grant.
// lifetime must be positive and at most 15 minutes. The caller must durably
// store the grant before delivering the secret token through a secure channel.
// now must come from a trusted clock; no wall-clock fallback is used.
func NewGrant(id identity.Identity, now time.Time, lifetime time.Duration) (token string, grant Grant, err error) {
	if err := id.Validate(); err != nil {
		return "", Grant{}, err
	}
	if !validTime(now) || lifetime <= 0 || lifetime > maxGrantLifetime || !validTime(now.Add(lifetime)) {
		return "", Grant{}, errors.New("invalid enrollment grant time or lifetime")
	}
	var random [tokenBytes]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", Grant{}, fmt.Errorf("generate enrollment token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(random[:])
	sum := sha256.Sum256([]byte(token))
	return token, Grant{
		TokenHash: hex.EncodeToString(sum[:]), NodeID: id.NodeID,
		Role: id.Role, ExpiresAt: now.Add(lifetime),
	}, nil
}

// Commit contains the complete enrollment transaction input. PublicKeyHash is
// lowercase hexadecimal SHA-256 of the CSR key's canonical PKIX/SPKI DER.
// CertPEM contains only the signed leaf, never a node or CA private key. Now is
// the trusted time supplied to Enroll and must be used for the expiry check.
type Commit struct {
	TokenHash     string
	NodeID        string
	Role          contract.Role
	PublicKeyHash string
	CertPEM       []byte
	Now           time.Time
}

// Registry must atomically recheck the persisted, unconsumed grant by TokenHash,
// require exactly matching NodeID and Role and Now strictly before its stored
// ExpiresAt, consume that grant and insert the node with PublicKeyHash/CertPEM.
// All checks and both writes belong in one durable transaction; an insertion
// conflict or other failure must roll back consumption. A replay must fail.
// Nil error means the entire transaction is durably committed. Implementations
// must honor context cancellation before committing and must not expose a leaf
// from a failed transaction. A production SQLite implementation is required.
type Registry interface {
	CommitEnrollment(context.Context, Commit) error
}

// Enroll proves possession of the CSR key and signs only the granted identity.
// The CSR must be one headerless CERTIFICATE REQUEST PEM block of at most 16 KiB
// including surrounding whitespace. CSR names and extensions grant no authority.
// The leaf lasts 24 hours, within the CA validity interval enforced by identity.
// Signing precedes the atomic registry commit; a certificate is returned only
// after durable commit success. On every error the returned certificate is nil.
// grant must be loaded from trusted storage, now from a trusted clock, and the
// registry must independently enforce its persisted binding and expiry.
func Enroll(ctx context.Context, registry Registry, grant Grant, token string, csrPEM []byte, caCertPEM, caKeyPEM []byte, now time.Time) ([]byte, error) {
	if ctx == nil || registry == nil {
		return nil, errors.New("enrollment requires a context and registry")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id := identity.Identity{NodeID: grant.NodeID, Role: grant.Role}
	if err := id.Validate(); err != nil {
		return nil, err
	}
	if !validTime(now) || !validTime(grant.ExpiresAt) || !now.Before(grant.ExpiresAt) || grant.ExpiresAt.Sub(now) > maxGrantLifetime {
		return nil, errors.New("invalid or expired enrollment grant")
	}
	if len(grant.TokenHash) != sha256.Size*2 {
		return nil, errors.New("invalid enrollment token hash")
	}
	expected, err := hex.DecodeString(grant.TokenHash)
	if err != nil || len(expected) != sha256.Size || hex.EncodeToString(expected) != grant.TokenHash {
		return nil, errors.New("invalid enrollment token hash")
	}
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return nil, errors.New("invalid enrollment token")
	}
	var rawToken [tokenBytes]byte
	if n, err := base64.RawURLEncoding.Strict().Decode(rawToken[:], []byte(token)); err != nil || n != tokenBytes {
		return nil, errors.New("invalid enrollment token")
	}
	actual := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(expected, actual[:]) != 1 {
		return nil, errors.New("invalid enrollment token")
	}
	csr, err := parseCSR(csrPEM)
	if err != nil {
		return nil, err
	}
	publicKeyDER, err := x509.MarshalPKIXPublicKey(csr.PublicKey)
	if err != nil {
		return nil, errors.New("invalid enrollment public key")
	}
	keyHash := sha256.Sum256(publicKeyDER)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	certPEM, err := identity.Issue(caCertPEM, caKeyPEM, id, csr.PublicKey, now, leafLifetime)
	if err != nil {
		return nil, fmt.Errorf("issue enrollment certificate: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := registry.CommitEnrollment(ctx, Commit{
		TokenHash: grant.TokenHash, NodeID: id.NodeID, Role: id.Role,
		PublicKeyHash: hex.EncodeToString(keyHash[:]), CertPEM: bytes.Clone(certPEM), Now: now,
	}); err != nil {
		return nil, fmt.Errorf("commit enrollment: %w", err)
	}
	return certPEM, nil
}

func parseCSR(data []byte) (*x509.CertificateRequest, error) {
	if len(data) == 0 || len(data) > maxCSRBytes {
		return nil, errors.New("enrollment CSR must be at most 16 KiB")
	}
	data = bytes.TrimSpace(data)
	const begin = "-----BEGIN CERTIFICATE REQUEST-----"
	const end = "-----END CERTIFICATE REQUEST-----"
	// pem.Decode may skip malformed or nested BEGIN lines. Require exactly one
	// complete block before decoding so it cannot silently accept a later CSR.
	if !bytes.HasPrefix(data, []byte(begin)) || !bytes.HasSuffix(data, []byte(end)) ||
		bytes.Count(data, []byte("-----BEGIN ")) != 1 || bytes.Count(data, []byte("-----END ")) != 1 {
		return nil, errors.New("expected exactly one enrollment CSR PEM block")
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("expected exactly one headerless enrollment CSR PEM block")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, errors.New("invalid enrollment CSR")
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, errors.New("invalid enrollment CSR proof of key possession")
	}
	return csr, nil
}

func validTime(now time.Time) bool {
	return !now.IsZero() && now.Year() >= 1 && now.Year() <= 9999
}
