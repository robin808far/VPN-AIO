package controller

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestManagementCredentialsDecisionAndBootstrapBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"enrolled_current", nil, http.StatusOK},
		{"explicit_bootstrap_missing_row", store.ErrNotFound, http.StatusOK},
		{"revoked_or_rotated", store.ErrPeerDenied, http.StatusForbidden},
		{"wrapped_denial", fmt.Errorf("credential: %w", store.ErrPeerDenied), http.StatusForbidden},
		{"conflict_is_not_bootstrap", store.ErrConflict, http.StatusServiceUnavailable},
		{"canceled", context.Canceled, http.StatusServiceUnavailable},
		{"uncertain_missing_row", errors.Join(store.ErrNotFound, errors.New("database read failed")), http.StatusServiceUnavailable},
		{"wrapped_missing_row_is_uncertain", fmt.Errorf("unconfirmed lookup: %w", store.ErrNotFound), http.StatusServiceUnavailable},
		{"denial_over_missing_row", errors.Join(store.ErrPeerDenied, store.ErrNotFound), http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := &credentialBackends{}
			registry := &credentialRegistry{err: tc.err}
			h := New(Options{Role: contract.RoleController, AllowedPeers: []string{"b8229940-1234-4234-9234-123456789abc"}, Repository: backend, PeerCredentials: registry})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, credentialRequest(t, http.MethodGet, "/api/v1/nodes"))
			wantCalls := int32(0)
			if tc.want == http.StatusOK {
				wantCalls = 1
			}
			if w.Code != tc.want || registry.calls != 1 || backend.calls.Load() != wantCalls {
				t.Fatalf("status=%d want=%d checks=%d backend calls=%d want=%d", w.Code, tc.want, registry.calls, backend.calls.Load(), wantCalls)
			}
		})
	}
}

func TestManagementCredentialsCannotGrantIdentityOrAllowlistScope(t *testing.T) {
	for _, name := range []string{"no_tls", "unverified", "expired_chain", "future_chain", "outside_allowlist", "wrong_role", "ambiguous_identity"} {
		t.Run(name, func(t *testing.T) {
			backend := &credentialBackends{}
			// Even a successful/missing registry entry cannot grant TLS/UUID scope.
			registry := &credentialRegistry{err: store.ErrNotFound}
			o := Options{Role: contract.RoleController, AllowedPeers: []string{"b8229940-1234-4234-9234-123456789abc"}, Repository: backend, PeerCredentials: registry}
			r := credentialRequest(t, http.MethodGet, "/api/v1/nodes")
			want := http.StatusForbidden
			switch name {
			case "no_tls":
				r.TLS = nil
				want = http.StatusUnauthorized
			case "unverified":
				r.TLS.VerifiedChains = nil
				want = http.StatusUnauthorized
			case "expired_chain":
				r.TLS.VerifiedChains[0] = append(r.TLS.VerifiedChains[0], &x509.Certificate{NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(-time.Minute)})
				want = http.StatusUnauthorized
			case "future_chain":
				r.TLS.VerifiedChains[0] = append(r.TLS.VerifiedChains[0], &x509.Certificate{NotBefore: time.Now().Add(time.Hour), NotAfter: time.Now().Add(2 * time.Hour)})
				want = http.StatusUnauthorized
			case "outside_allowlist":
				o.AllowedPeers = nil
			case "wrong_role":
				u, err := identity.URI(identity.Identity{NodeID: o.AllowedPeers[0], Role: contract.RoleRelay})
				if err != nil {
					t.Fatal(err)
				}
				r.TLS.PeerCertificates[0].URIs[0] = u
			case "ambiguous_identity":
				leaf := r.TLS.PeerCertificates[0]
				leaf.URIs = append(leaf.URIs, leaf.URIs[0])
			}
			w := httptest.NewRecorder()
			New(o).ServeHTTP(w, r)
			if w.Code != want || registry.calls != 0 || backend.calls.Load() != 0 {
				t.Fatalf("scope bypass: status=%d want=%d checks=%d backend calls=%d", w.Code, want, registry.calls, backend.calls.Load())
			}
		})
	}
}

func TestManagementCredentialsHealthRemainsIndependent(t *testing.T) {
	registry := &credentialRegistry{err: store.ErrPeerDenied}
	backend := &credentialBackends{}
	h := New(Options{Role: contract.RoleController, Repository: backend, PeerCredentials: registry})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != http.StatusOK || registry.calls != 0 || backend.calls.Load() != 0 {
		t.Fatal("liveness depends on credentials/backend")
	}
}

// This fixture supplies mutable authorization decisions only. Persisted SQL
// pinning/CAS is exercised by TestNativeManagementCredentialTransition below.
type credentialPinRegistry struct {
	mu      sync.Mutex
	pinned  []byte
	revoked bool
}

func (p *credentialPinRegistry) AuthorizePeer(ctx context.Context, cert *x509.Certificate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if cert == nil || p.revoked || !bytes.Equal(p.pinned, cert.Raw) {
		return store.ErrPeerDenied
	}
	return nil
}

type credentialAdmissionRepository struct {
	credentialBackends
	admitted chan struct{}
	release  chan struct{}
}

func (b *credentialAdmissionRepository) ListNodes(ctx context.Context, _ int) ([]contract.Node, error) {
	if b.calls.Add(1) == 1 {
		close(b.admitted)
		select {
		case <-b.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []contract.Node{}, nil
}

type credentialHTTPResult struct {
	status     int
	connection net.Conn
	reused     bool
	err        error
}

func credentialHTTPCall(client *http.Client, url string) credentialHTTPResult {
	r, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return credentialHTTPResult{err: err}
	}
	var got httptrace.GotConnInfo
	r = r.WithContext(httptrace.WithClientTrace(r.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { got = info }}))
	response, err := client.Do(r)
	if err != nil {
		return credentialHTTPResult{err: err}
	}
	_, readErr := io.Copy(io.Discard, response.Body)
	closeErr := response.Body.Close()
	return credentialHTTPResult{status: response.StatusCode, connection: got.Conn, reused: got.Reused, err: errors.Join(readErr, closeErr)}
}

// The mutable fixture or SQLite commit is completed while one request is
// blocked inside the repository, strictly after its successful admission read.
// Rejected subsequent requests must not enter the repository. No timing sleeps
// or assumptions about which of two racing database writes wins are required.
func exerciseCredentialTransition(t *testing.T, rotation bool, registryFactory func(t *testing.T, old, next tls.Certificate) (PeerCredentials, func() error)) {
	t.Helper()
	issued := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	ca, key, err := identity.NewCA(issued)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		t.Fatal("invalid fixture roots")
	}
	serverID := identity.Identity{NodeID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	peerID := identity.Identity{NodeID: "b8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	old, next := credentialTimeCertificate(t, ca, key, peerID, issued), credentialTimeCertificate(t, ca, key, peerID, issued)
	registry, commit := registryFactory(t, old, next)
	backend := &credentialAdmissionRepository{admitted: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(backend.release) }) }
	s := httptest.NewUnstartedServer(New(Options{Role: contract.RoleController, AllowedPeers: []string{peerID.NodeID}, Repository: backend, PeerCredentials: registry}))
	s.TLS, err = identity.ServerTLS(credentialTimeCertificate(t, ca, key, serverID, issued), roots, contract.RoleController)
	if err != nil {
		t.Fatal(err)
	}
	s.StartTLS()
	defer s.Close()
	defer release()
	makeClient := func(pair tls.Certificate) *http.Client {
		t.Helper()
		config, err := identity.ClientTLS(pair, roots, serverID)
		if err != nil {
			t.Fatal(err)
		}
		transport := &http.Transport{TLSClientConfig: config, MaxConnsPerHost: 1}
		t.Cleanup(transport.CloseIdleConnections)
		return &http.Client{Transport: transport, Timeout: 5 * time.Second}
	}
	oldClient, otherOldClient, newClient := makeClient(old), makeClient(old), makeClient(next)
	first := credentialHTTPCall(oldClient, s.URL+"/api/v1/status")
	if first.err != nil || first.status != http.StatusOK {
		t.Fatalf("initial management request: %+v", first)
	}
	inflight := make(chan credentialHTTPResult, 1)
	go func() { inflight <- credentialHTTPCall(oldClient, s.URL+"/api/v1/nodes") }()
	select {
	case <-backend.admitted:
	case result := <-inflight:
		t.Fatalf("request failed before admission barrier: %+v", result)
	case <-time.After(5 * time.Second):
		t.Fatal("request never reached repository")
	}
	if err = commit(); err != nil {
		t.Fatalf("credential transition failed: %v", err)
	}
	denied := credentialHTTPCall(otherOldClient, s.URL+"/api/v1/nodes")
	if denied.err != nil || denied.status != http.StatusForbidden || backend.calls.Load() != 1 {
		t.Fatalf("post-transition request reached repository: response=%+v calls=%d", denied, backend.calls.Load())
	}
	release()
	result := <-inflight
	if result.err != nil || result.status != http.StatusOK || !result.reused || result.connection != first.connection {
		t.Fatalf("admitted in-flight request could not finish on its existing TLS connection: %+v", result)
	}
	denied = credentialHTTPCall(oldClient, s.URL+"/api/v1/nodes")
	if denied.err != nil || denied.status != http.StatusForbidden || !denied.reused || denied.connection != first.connection || backend.calls.Load() != 1 {
		t.Fatalf("old keep-alive credential survived transition: response=%+v calls=%d", denied, backend.calls.Load())
	}
	replacement := credentialHTTPCall(newClient, s.URL+"/api/v1/nodes")
	wantStatus, wantCalls := http.StatusForbidden, int32(1)
	if rotation {
		wantStatus, wantCalls = http.StatusOK, 2
	}
	if replacement.err != nil || replacement.status != wantStatus || backend.calls.Load() != wantCalls {
		t.Fatalf("replacement admission: response=%+v want=%d calls=%d want=%d", replacement, wantStatus, backend.calls.Load(), wantCalls)
	}
}

func TestManagementCredentialsConcurrentTransitionOnTLSKeepAlive(t *testing.T) {
	for _, rotation := range []bool{false, true} {
		name := "revocation"
		if rotation {
			name = "rotation"
		}
		t.Run(name, func(t *testing.T) {
			exerciseCredentialTransition(t, rotation, func(t *testing.T, old, next tls.Certificate) (PeerCredentials, func() error) {
				registry := &credentialPinRegistry{pinned: old.Certificate[0]}
				return registry, func() error {
					registry.mu.Lock()
					defer registry.mu.Unlock()
					if rotation {
						registry.pinned = next.Certificate[0]
					} else {
						registry.revoked = true
					}
					return nil
				}
			})
		})
	}
}
