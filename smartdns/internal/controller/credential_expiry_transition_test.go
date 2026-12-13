package controller

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

func TestManagementCredentialExpiresBetweenRequestsOnSameConnection(t *testing.T) {
	issued := time.Now().UTC().Truncate(time.Second)
	ca, key, err := identity.NewCA(issued.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		t.Fatal("invalid CA fixture")
	}
	serverID := identity.Identity{NodeID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	peerID := identity.Identity{NodeID: "b8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := identity.Issue(ca, key, peerID, pub, issued, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(cert, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	backend := &credentialBackends{}
	s := httptest.NewUnstartedServer(New(Options{Role: contract.RoleController, AllowedPeers: []string{peerID.NodeID}, Repository: backend}))
	s.TLS, err = identity.ServerTLS(credentialTimeCertificate(t, ca, key, serverID, issued), roots, contract.RoleController)
	if err != nil {
		t.Fatal(err)
	}
	s.StartTLS()
	defer s.Close()
	clientTLS, err := identity.ClientTLS(pair, roots, serverID)
	if err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{TLSClientConfig: clientTLS, MaxConnsPerHost: 1}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	first := credentialHTTPCall(client, s.URL+"/api/v1/nodes")
	if first.err != nil || first.status != http.StatusOK || backend.calls.Load() != 1 {
		t.Fatalf("first management admission: %+v calls=%d", first, backend.calls.Load())
	}
	// No handshake clock override: this is a real transition after successful
	// management admission. The timer waits for the signed expiry boundary.
	timer := time.NewTimer(time.Until(leaf.NotAfter.Add(time.Millisecond)))
	defer timer.Stop()
	<-timer.C
	next := credentialHTTPCall(client, s.URL+"/api/v1/nodes")
	if next.err != nil || next.status != http.StatusUnauthorized || !next.reused || next.connection != first.connection || backend.calls.Load() != 1 {
		t.Fatalf("expired keep-alive admitted: %+v calls=%d", next, backend.calls.Load())
	}
}
