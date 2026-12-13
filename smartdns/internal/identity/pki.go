package identity

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"time"
)

const (
	maxLeafLifetime = 24 * time.Hour
	caLifetime      = 365 * 24 * time.Hour
)

// NewCA creates a self-signed Ed25519 root valid for 365 days. The returned key
// is unencrypted PKCS#8 PEM; its storage and protection belong to the caller.
func NewCA(now time.Time) (certPEM, keyPEM []byte, err error) {
	if !validTime(now) {
		return nil, nil, errors.New("invalid CA issuance time")
	}
	now = now.UTC().Truncate(time.Second)
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate CA key: %w", err)
	}
	serial, err := newSerial()
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "SmartDNS root CA"},
		NotBefore:    now, NotAfter: now.Add(caLifetime),
		BasicConstraintsValid: true, IsCA: true, MaxPathLenZero: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		return nil, nil, fmt.Errorf("create CA certificate: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("encode CA key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}

// Issue signs a dual-use TLS leaf for id and publicKey without creating a node
// private key. Validity uses whole X.509 seconds, with no backdating, and must
// remain within the CA validity interval. lifetime must be between 1s and 24h.
func Issue(caCertPEM, caKeyPEM []byte, id Identity, publicKey crypto.PublicKey, now time.Time, lifetime time.Duration) (certPEM []byte, err error) {
	u, err := URI(id)
	if err != nil {
		return nil, err
	}
	if !validTime(now) || lifetime < time.Second || lifetime > maxLeafLifetime {
		return nil, errors.New("invalid leaf issuance time or lifetime")
	}
	if _, err := publicKeyDER(publicKey); err != nil {
		return nil, err
	}
	ca, key, err := parseAuthority(caCertPEM, caKeyPEM)
	if err != nil {
		return nil, err
	}
	now = now.UTC().Truncate(time.Second)
	expires := now.Add(lifetime).Truncate(time.Second)
	if now.Before(ca.NotBefore) || !now.Before(ca.NotAfter) || expires.After(ca.NotAfter) {
		return nil, errors.New("leaf validity exceeds CA validity")
	}
	serial, err := newSerial()
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber: serial, NotBefore: now, NotAfter: expires,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		URIs:                  []*url.URL{u},
		DNSNames:              []string{id.NodeID + ".smartdns.internal"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, publicKey, key)
	if err != nil {
		return nil, fmt.Errorf("issue SmartDNS certificate: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// Verify validates the signed leaf, explicit trust roots, validity, dual TLS
// usage and the exact expected role and node UUID. It does not discover or fetch
// intermediates. Certificate fields are reparsed from signed DER before use.
func Verify(cert *x509.Certificate, roots *x509.CertPool, expected Identity, now time.Time) error {
	if err := expected.Validate(); err != nil {
		return err
	}
	if err := validRoots(roots); err != nil {
		return err
	}
	if !validTime(now) {
		return errors.New("invalid verification time")
	}
	leaf, err := parsedLeaf(cert)
	if err != nil {
		return err
	}
	id, err := leafIdentity(leaf)
	if err != nil {
		return err
	}
	if id != expected {
		return errors.New("certificate does not match expected SmartDNS role and node UUID")
	}
	for _, usage := range []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth} {
		chains, err := leaf.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{usage}})
		if err != nil {
			return fmt.Errorf("verify SmartDNS certificate chain: %w", err)
		}
		if err := validChains(leaf, chains); err != nil {
			return err
		}
	}
	return nil
}

func parseAuthority(certPEM, keyPEM []byte) (*x509.Certificate, ed25519.PrivateKey, error) {
	certDER, err := singlePEM(certPEM, "CERTIFICATE")
	if err != nil {
		return nil, nil, errors.New("invalid CA certificate PEM")
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, nil, errors.New("invalid CA certificate")
	}
	if !cert.IsCA || !cert.BasicConstraintsValid || cert.KeyUsage&x509.KeyUsageCertSign == 0 || cert.CheckSignatureFrom(cert) != nil {
		return nil, nil, errors.New("signer must be a self-signed CA with certificate signing usage")
	}
	keyDER, err := singlePEM(keyPEM, "PRIVATE KEY")
	if err != nil {
		return nil, nil, errors.New("invalid CA private key PEM")
	}
	parsedKey, err := x509.ParsePKCS8PrivateKey(keyDER)
	if err != nil {
		return nil, nil, errors.New("invalid CA private key")
	}
	key, ok := parsedKey.(ed25519.PrivateKey)
	if !ok || len(key) != ed25519.PrivateKeySize {
		return nil, nil, errors.New("CA private key must be Ed25519")
	}
	pub, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok || !pub.Equal(key.Public()) {
		return nil, nil, errors.New("CA key does not match certificate")
	}
	return cert, key, nil
}

func singlePEM(data []byte, kind string) ([]byte, error) {
	data = bytes.TrimSpace(data)
	if !bytes.HasPrefix(data, []byte("-----BEGIN "+kind+"-----")) {
		return nil, errors.New("unexpected PEM block")
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != kind || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("expected one unencrypted PEM block")
	}
	return block.Bytes, nil
}

func newSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, fmt.Errorf("generate certificate serial: %w", err)
	}
	return serial.Add(serial, big.NewInt(1)), nil
}

func validTime(now time.Time) bool {
	return !now.IsZero() && now.Year() >= 1 && now.Year() <= 9999
}

func validRoots(roots *x509.CertPool) error {
	if roots == nil || len(roots.Subjects()) == 0 {
		return errors.New("explicit nonempty SmartDNS trust roots are required")
	}
	return nil
}

func parsedLeaf(cert *x509.Certificate) (*x509.Certificate, error) {
	if cert == nil || len(cert.Raw) == 0 {
		return nil, errors.New("missing peer certificate")
	}
	leaf, err := x509.ParseCertificate(cert.Raw)
	if err != nil {
		return nil, errors.New("invalid peer certificate DER")
	}
	return leaf, nil
}

func leafIdentity(cert *x509.Certificate) (Identity, error) {
	id, err := FromCertificate(cert)
	if err != nil {
		return Identity{}, err
	}
	if !cert.BasicConstraintsValid || cert.KeyUsage != x509.KeyUsageDigitalSignature ||
		!cert.NotAfter.After(cert.NotBefore) || cert.NotAfter.Sub(cert.NotBefore) > maxLeafLifetime {
		return Identity{}, errors.New("invalid SmartDNS leaf constraints or lifetime")
	}
	client, server := false, false
	for _, usage := range cert.ExtKeyUsage {
		switch usage {
		case x509.ExtKeyUsageClientAuth:
			client = true
		case x509.ExtKeyUsageServerAuth:
			server = true
		}
	}
	if !client || !server || len(cert.ExtKeyUsage) != 2 || len(cert.UnknownExtKeyUsage) != 0 {
		return Identity{}, errors.New("SmartDNS leaf requires explicit client and server TLS usages")
	}
	return id, nil
}

func validChains(leaf *x509.Certificate, chains [][]*x509.Certificate) error {
	for _, chain := range chains {
		if len(chain) < 2 || chain[0] == nil || !bytes.Equal(chain[0].Raw, leaf.Raw) {
			continue
		}
		valid := true
		for _, parent := range chain[1:] {
			if parent == nil || !parent.IsCA || leaf.NotBefore.Before(parent.NotBefore) || leaf.NotAfter.After(parent.NotAfter) {
				valid = false
				break
			}
		}
		if valid {
			return nil
		}
	}
	return errors.New("missing verified CA chain within leaf validity")
}

func publicKeyDER(publicKey crypto.PublicKey) ([]byte, error) {
	// Validate concrete TLS signing key shapes before x509 marshaling: malformed
	// or typed-nil keys must return errors rather than panic inside a key method.
	switch key := publicKey.(type) {
	case ed25519.PublicKey:
		if len(key) != ed25519.PublicKeySize {
			return nil, errors.New("invalid Ed25519 public key")
		}
	case *rsa.PublicKey:
		if key == nil || key.N == nil || key.N.Sign() <= 0 || key.E < 3 || key.E%2 == 0 {
			return nil, errors.New("invalid RSA public key")
		}
	case *ecdsa.PublicKey:
		if key == nil || key.X == nil || key.Y == nil {
			return nil, errors.New("invalid ECDSA public key")
		}
		switch key.Curve {
		case elliptic.P224(), elliptic.P256(), elliptic.P384(), elliptic.P521():
		default:
			return nil, errors.New("unsupported ECDSA curve")
		}
		if !key.Curve.IsOnCurve(key.X, key.Y) {
			return nil, errors.New("invalid ECDSA public point")
		}
	default:
		return nil, errors.New("unsupported TLS public key")
	}
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return nil, errors.New("invalid TLS public key")
	}
	return der, nil
}
