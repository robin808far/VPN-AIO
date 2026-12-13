package identity

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"reflect"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

// ServerTLS requires TLS 1.3, normal client-certificate chain verification and
// one canonical SmartDNS identity of allowedRole. The application must still
// authorize that identity's NodeID for each operation and target.
func ServerTLS(cert tls.Certificate, roots *x509.CertPool, allowedRole contract.Role) (*tls.Config, error) {
	if err := validRoots(roots); err != nil {
		return nil, err
	}
	if !allowedRole.Valid() {
		return nil, errors.New("invalid allowed SmartDNS peer role")
	}
	if len(cert.Certificate) == 0 {
		return nil, errors.New("missing server certificate")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, errors.New("invalid server certificate DER")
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
		Certificates: []tls.Certificate{cert},
		ClientCAs:    roots.Clone(),
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}
	config.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 || len(state.VerifiedChains) == 0 {
			return errors.New("missing verified SmartDNS peer certificate")
		}
		leaf, err := parsedLeaf(state.PeerCertificates[0])
		if err != nil {
			return err
		}
		id, err := leafIdentity(leaf)
		if err != nil {
			return err
		}
		if id.Role != allowedRole {
			return errors.New("SmartDNS peer role is not allowed")
		}
		return validChains(leaf, state.VerifiedChains)
	}
	return config, nil
}

func matchingPrivateKey(privateKey crypto.PrivateKey, publicKey crypto.PublicKey) error {
	signer, ok := privateKey.(crypto.Signer)
	if !ok || signer == nil {
		return errors.New("missing TLS private signing key")
	}
	value := reflect.ValueOf(signer)
	if (value.Kind() == reflect.Pointer || value.Kind() == reflect.Slice) && value.IsNil() {
		return errors.New("nil TLS private signing key")
	}
	if key, ok := signer.(ed25519.PrivateKey); ok && len(key) != ed25519.PrivateKeySize {
		return errors.New("invalid TLS Ed25519 private key")
	}
	certKey, err := publicKeyDER(publicKey)
	if err != nil {
		return err
	}
	privatePublicKey, err := publicKeyDER(signer.Public())
	if err != nil {
		return err
	}
	if !bytes.Equal(certKey, privatePublicKey) {
		return errors.New("TLS private key does not match server certificate")
	}
	return nil
}
