//go:build cgo

package integration

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/controller"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestNativeSQLiteManagementRoundTrip(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().Add(-time.Minute)
	ca, key, err := identity.NewCA(now)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca)
	serverID := identity.Identity{NodeID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	clientID := identity.Identity{NodeID: "b8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	makeCert := func(id identity.Identity) tls.Certificate {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := identity.Issue(ca, key, id, pub, now, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		der, _ := x509.MarshalPKCS8PrivateKey(priv)
		pair, err := tls.X509KeyPair(cert, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
		if err != nil {
			t.Fatal(err)
		}
		return pair
	}
	s := httptest.NewUnstartedServer(controller.New(controller.Options{Role: contract.RoleController, Version: "test", AllowedPeers: []string{clientID.NodeID}, Repository: db, Config: db, Jobs: db}))
	s.TLS, err = identity.ServerTLS(makeCert(serverID), roots, contract.RoleController)
	if err != nil {
		t.Fatal(err)
	}
	s.StartTLS()
	defer s.Close()
	tlsConfig, err := identity.ClientTLS(makeCert(clientID), roots, serverID)
	if err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{TLSClientConfig: tlsConfig}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 3 * time.Second}
	n := contract.Node{ID: "c8229940-1234-4234-9234-123456789abc", Role: contract.RoleRelay, Name: "r", Endpoint: "https://relay.test", TrustRef: "ca", Revision: 1}
	body, _ := json.Marshal(n)
	r, err := client.Post(s.URL+"/api/v1/nodes", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, r.Body)
	r.Body.Close()
	if r.StatusCode != 201 {
		t.Fatalf("create: %d", r.StatusCode)
	}
	r, err = client.Get(s.URL + "/api/v1/nodes/" + n.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var got contract.Node
	if err = json.NewDecoder(r.Body).Decode(&got); err != nil || got.ID != n.ID || r.Header.Get("ETag") != `"1"` {
		t.Fatalf("roundtrip: %+v %v", got, err)
	}
}
