package controller

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

func TestManagementMTLSAndInputGuards(t *testing.T) {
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
		leaf, err := identity.Issue(ca, key, id, pub, now, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(priv)
		if err != nil {
			t.Fatal(err)
		}
		pair, err := tls.X509KeyPair(leaf, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
		if err != nil {
			t.Fatal(err)
		}
		return pair
	}
	repo := &fakeRepository{}
	s := httptest.NewUnstartedServer(New(Options{Role: contract.RoleController, Version: "test", AllowedPeers: []string{clientID.NodeID}, Repository: repo}))
	s.TLS, err = identity.ServerTLS(makeCert(serverID), roots, contract.RoleController)
	if err != nil {
		t.Fatal(err)
	}
	s.StartTLS()
	defer s.Close()
	clientTLS, err := identity.ClientTLS(makeCert(clientID), roots, serverID)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{TLSClientConfig: clientTLS}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	call := func(method, path, body, match string) int {
		r, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		if match != "" {
			r.Header.Set("If-Match", match)
		}
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		io.Copy(io.Discard, res.Body)
		if res.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("private data cacheable")
		}
		return res.StatusCode
	}
	if code := call("GET", "/api/v1/nodes", "", ""); code != 200 || repo.calls != 1 {
		t.Fatalf("authorized read %d", code)
	}
	if code := call("PUT", "/api/v1/nodes/"+serverID.NodeID, `{}`, ""); code != 428 {
		t.Fatalf("missing ETag %d", code)
	}
	for _, body := range []string{`{"name":"a","name":"b"}`, string(bytes.Repeat([]byte(" "), contract.MaxJSONBytes+1))} {
		if code := call("POST", "/api/v1/nodes", body, ""); code != 400 {
			t.Fatalf("invalid JSON %d", code)
		}
	}
	if repo.calls != 1 {
		t.Fatal("invalid input reached repository")
	}
	unknown := clientID
	unknown.NodeID = "c8229940-1234-4234-9234-123456789abc"
	cfg, err := identity.ClientTLS(makeCert(unknown), roots, serverID)
	if err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{TLSClientConfig: cfg}
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Transport: tr, Timeout: 3 * time.Second}).Get(s.URL + "/api/v1/nodes")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 || repo.calls != 1 {
		t.Fatal("unlisted controller authorized")
	}
}
