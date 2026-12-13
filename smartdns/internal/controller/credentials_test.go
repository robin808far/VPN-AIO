package controller

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

type credentialRegistry struct {
	mu    sync.Mutex
	err   error
	calls int
	peer  *x509.Certificate
	ctx   context.Context
}

func (c *credentialRegistry) AuthorizePeer(ctx context.Context, peer *x509.Certificate) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.peer, c.ctx = peer, ctx
	return c.err
}

func (c *credentialRegistry) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

type credentialBackends struct{ calls atomic.Int32 }

func (b *credentialBackends) ListNodes(context.Context, int) ([]contract.Node, error) {
	b.calls.Add(1)
	return []contract.Node{}, nil
}
func (b *credentialBackends) CreateNode(context.Context, contract.Node) error {
	b.calls.Add(1)
	return nil
}
func (b *credentialBackends) GetNode(context.Context, string) (contract.Node, error) {
	b.calls.Add(1)
	return contract.Node{}, nil
}
func (b *credentialBackends) UpdateNode(context.Context, contract.Node, uint64) error {
	b.calls.Add(1)
	return nil
}
func (b *credentialBackends) GetConfig(context.Context) (store.ConfigRevision, error) {
	b.calls.Add(1)
	return store.ConfigRevision{}, nil
}
func (b *credentialBackends) SetConfig(context.Context, store.ConfigRevision, uint64) error {
	b.calls.Add(1)
	return nil
}
func (b *credentialBackends) GetOperation(context.Context, string) (contract.Operation, error) {
	b.calls.Add(1)
	return contract.Operation{}, nil
}

// Optional reflection lets this regression execute against the original Options:
// the missing hook must cause a behavioral failure, not a compilation failure.
func credentialOptions(o Options, registry *credentialRegistry) Options {
	field := reflect.ValueOf(&o).Elem().FieldByName("PeerCredentials")
	if field.IsValid() {
		field.Set(reflect.ValueOf(registry))
	}
	return o
}

func credentialRequest(t *testing.T, method, path string) *http.Request {
	t.Helper()
	id := identity.Identity{NodeID: "b8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	uri, err := identity.URI(id)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	leaf := &x509.Certificate{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	leaf.URIs = append(leaf.URIs, uri)
	r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
	r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}, VerifiedChains: [][]*x509.Certificate{{leaf}}}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("If-Match", `"1"`)
	return r
}

func TestManagementCredentialsLookupFailureStopsEveryRoute(t *testing.T) {
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/v1/status"}, {"GET", "/api/v1/capabilities"},
		{"GET", "/api/v1/nodes"}, {"POST", "/api/v1/nodes"},
		{"GET", "/api/v1/nodes/c8229940-1234-4234-9234-123456789abc"},
		{"PUT", "/api/v1/nodes/c8229940-1234-4234-9234-123456789abc"},
		{"GET", "/api/v1/config"}, {"PUT", "/api/v1/config"},
		{"GET", "/api/v1/jobs/c8229940-1234-4234-9234-123456789abc"},
		{"GET", "/api/v1/unknown"}, {"POST", "/healthz"},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			const privateError = "private SQLite path must never be returned"
			registry := &credentialRegistry{err: errors.New(privateError)}
			backend := &credentialBackends{}
			r := credentialRequest(t, route.method, route.path)
			h := New(credentialOptions(Options{Role: contract.RoleController, AllowedPeers: []string{"b8229940-1234-4234-9234-123456789abc"}, Repository: backend, Config: backend, Jobs: backend}, registry))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusServiceUnavailable || backend.calls.Load() != 0 {
				t.Fatalf("credential read failure admitted request: status=%d want=503 backend calls=%d want=0", w.Code, backend.calls.Load())
			}
			if registry.calls != 1 || registry.peer != r.TLS.PeerCertificates[0] || registry.ctx != r.Context() {
				t.Fatalf("credential check did not receive this request and peer: calls=%d", registry.calls)
			}
			if strings.Contains(w.Body.String(), privateError) || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("credential failure disclosed details or became cacheable")
			}
		})
	}
}

func TestManagementCredentialsRechecksEstablishedTLS(t *testing.T) {
	issued := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	ca, key, err := identity.NewCA(issued)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		t.Fatal("invalid fixture CA")
	}
	serverID := identity.Identity{NodeID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	clientID := identity.Identity{NodeID: "b8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	registry := &credentialRegistry{}
	backend := &credentialBackends{}
	s := httptest.NewUnstartedServer(New(credentialOptions(Options{Role: contract.RoleController, AllowedPeers: []string{clientID.NodeID}, Repository: backend}, registry)))
	s.TLS, err = identity.ServerTLS(credentialTimeCertificate(t, ca, key, serverID, issued), roots, contract.RoleController)
	if err != nil {
		t.Fatal(err)
	}
	s.StartTLS()
	defer s.Close()
	clientTLS, err := identity.ClientTLS(credentialTimeCertificate(t, ca, key, clientID, issued), roots, serverID)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{TLSClientConfig: clientTLS, MaxConnsPerHost: 1}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	var first net.Conn
	for i := range 2 {
		if i == 1 {
			registry.fail(errors.New("registry unavailable after handshake"))
		}
		req, err := http.NewRequest(http.MethodGet, s.URL+"/api/v1/nodes", nil)
		if err != nil {
			t.Fatal(err)
		}
		var got httptrace.GotConnInfo
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { got = info }}))
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, readErr := io.Copy(io.Discard, res.Body)
		closeErr := res.Body.Close()
		if readErr != nil || closeErr != nil {
			t.Fatalf("response drain: %v, close: %v", readErr, closeErr)
		}
		want := http.StatusOK
		if i == 0 {
			first = got.Conn
		} else {
			want = http.StatusServiceUnavailable
			if !got.Reused || first != got.Conn {
				t.Fatal("request did not reuse its authenticated TLS connection")
			}
		}
		if res.StatusCode != want || backend.calls.Load() != 1 {
			t.Fatalf("request %d: status=%d want=%d backend calls=%d want=1", i+1, res.StatusCode, want, backend.calls.Load())
		}
	}
}

func TestManagementCredentialValidityInclusiveBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	for _, index := range []int{0, 1, 2} {
		for _, tc := range []struct {
			name        string
			from, until time.Time
			want        bool
		}{
			{"not_before_inclusive", now, now.Add(time.Hour), true},
			{"not_after_inclusive", now.Add(-time.Hour), now, true},
			{"before_not_before", now.Add(time.Nanosecond), now.Add(time.Hour), false},
			{"after_not_after", now.Add(-time.Hour), now.Add(-time.Nanosecond), false},
		} {
			t.Run(tc.name+string(rune('0'+index)), func(t *testing.T) {
				chain := []*x509.Certificate{
					{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)},
					{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)},
					{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)},
				}
				chain[index].NotBefore, chain[index].NotAfter = tc.from, tc.until
				if got := currentVerifiedChain([][]*x509.Certificate{chain}, now); got != tc.want {
					t.Fatalf("chain validity=%t want=%t", got, tc.want)
				}
			})
		}
	}
}
