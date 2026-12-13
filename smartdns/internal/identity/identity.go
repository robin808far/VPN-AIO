package identity

import (
	"crypto/x509"
	"errors"
	"net/url"
	"strings"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

// Identity binds a SmartDNS role to one canonical node UUID.
type Identity struct {
	NodeID string
	Role   contract.Role
}

// Validate rejects unknown roles and UUIDs outside the management contract.
func (id Identity) Validate() error {
	if !id.Role.Valid() || !contract.ValidID(id.NodeID) {
		return errors.New("invalid SmartDNS role or node UUID")
	}
	return nil
}

// URI returns the sole canonical URI SAN for id.
func URI(id Identity) (*url.URL, error) {
	if err := id.Validate(); err != nil {
		return nil, err
	}
	return &url.URL{Scheme: "spiffe", Host: "smartdns", Path: "/" + string(id.Role) + "/" + id.NodeID}, nil
}

// FromCertificate extracts an unambiguous identity, ignoring CommonName.
// It does not verify signatures, expiry or authorization; use Verify for trust.
func FromCertificate(cert *x509.Certificate) (Identity, error) {
	if cert == nil || cert.IsCA || len(cert.URIs) != 1 || cert.URIs[0] == nil {
		return Identity{}, errors.New("certificate must have exactly one SmartDNS identity URI")
	}
	u := cert.URIs[0]
	if u.Scheme != "spiffe" || u.Host != "smartdns" || u.User != nil || u.Opaque != "" || u.OmitHost ||
		u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return Identity{}, errors.New("noncanonical SmartDNS identity URI")
	}
	parts := strings.Split(u.Path, "/")
	if len(parts) != 3 || parts[0] != "" {
		return Identity{}, errors.New("invalid SmartDNS identity URI path")
	}
	id := Identity{NodeID: parts[2], Role: contract.Role(parts[1])}
	if err := id.Validate(); err != nil {
		return Identity{}, err
	}
	return id, nil
}
