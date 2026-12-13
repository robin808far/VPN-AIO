package controller

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

type fakeRepository struct{ calls int }

func (f *fakeRepository) ListNodes(context.Context, int) ([]contract.Node, error) {
	f.calls++
	return []contract.Node{}, nil
}
func (f *fakeRepository) CreateNode(context.Context, contract.Node) error { f.calls++; return nil }
func (f *fakeRepository) GetNode(context.Context, string) (contract.Node, error) {
	f.calls++
	return contract.Node{}, nil
}
func (f *fakeRepository) UpdateNode(context.Context, contract.Node, uint64) error {
	f.calls++
	return nil
}

func TestAPIWithoutIdentityFailsBeforeRepository(t *testing.T) {
	repo := &fakeRepository{}
	h := New(Options{Role: contract.RoleController, Version: "dev", Repository: repo})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/nodes", nil))
	if w.Code != http.StatusUnauthorized || repo.calls != 0 {
		t.Fatalf("auth bypass: %d calls=%d", w.Code, repo.calls)
	}
}

func TestFoundationHealthDoesNotAdvertiseForwarding(t *testing.T) {
	h := New(Options{Role: contract.RoleRelay, Version: "dev"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"forwarding":true`) {
		t.Fatalf("invalid health: %d %s", w.Code, w.Body.String())
	}
}

func TestTLSStateWithoutVerifiedChainIsRejected(t *testing.T) {
	h := New(Options{Role: contract.RoleController, Version: "dev"})
	r := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{{}}}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unverified cert admitted: %d", w.Code)
	}
}
