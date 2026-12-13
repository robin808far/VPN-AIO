package identity

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
)

// ClientTLS configures TLS 1.3 mTLS with normal chain and DNS name verification,
// then binds the authenticated server to its complete expected SmartDNS identity.
// The expected node UUID also determines ServerName, independently of the dial
// address. The returned configuration must not be changed after first use.
func ClientTLS(cert tls.Certificate, roots *x509.CertPool, expected Identity) (*tls.Config, error) {
	if err := expected.Validate(); err != nil {
		return nil, err
	}
	if err := validRoots(roots); err != nil {
		return nil, err
	}
	if len(cert.Certificate) == 0 {
		return nil, errors.New("missing client certificate")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, errors.New("invalid client certificate DER")
	}
	if _, err := leafIdentity(leaf); err != nil {
		return nil, err
	}
	if err := matchingPrivateKey(cert.PrivateKey, leaf.PublicKey); err != nil {
		return nil, err
	}
	cert.Leaf = leaf
	config := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      roots.Clone(),
		ServerName:   expected.NodeID + ".smartdns.internal",
		Certificates: []tls.Certificate{cert},
	}
	config.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 || len(state.VerifiedChains) == 0 {
			return errors.New("missing verified SmartDNS server certificate")
		}
		leaf, err := parsedLeaf(state.PeerCertificates[0])
		if err != nil {
			return err
		}
		id, err := leafIdentity(leaf)
		if err != nil {
			return err
		}
		if id != expected {
			return errors.New("server certificate does not match expected SmartDNS role and node UUID")
		}
		return validChains(leaf, state.VerifiedChains)
	}
	return config, nil
}
