package controller

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

type credentialTimeRepository struct{ calls atomic.Int32 }

func (r *credentialTimeRepository) ListNodes(context.Context, int) ([]contract.Node, error) {
	r.calls.Add(1)
	return []contract.Node{}, nil
}
func (r *credentialTimeRepository) CreateNode(context.Context, contract.Node) error {
	r.calls.Add(1)
	return nil
}
func (r *credentialTimeRepository) GetNode(context.Context, string) (contract.Node, error) {
	r.calls.Add(1)
	return contract.Node{}, nil
}
func (r *credentialTimeRepository) UpdateNode(context.Context, contract.Node, uint64) error {
	r.calls.Add(1)
	return nil
}

func credentialTimeCertificate(t *testing.T, ca, key []byte, id identity.Identity, issued time.Time) tls.Certificate {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := identity.Issue(ca, key, id, pub, issued, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(cert, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

func TestManagementCredentialTimeOnTLSKeepAlive(t *testing.T) {
	for _, expired := range []bool{false, true} {
		name := "current"
		if expired {
			name = "expired_after_verified_handshake"
		}
		t.Run(name, func(t *testing.T) {
			issued := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
			if expired {
				issued = issued.Add(-2 * time.Hour)
			}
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
			repo := &credentialTimeRepository{}
			management := New(Options{Role: contract.RoleController, AllowedPeers: []string{clientID.NodeID}, Repository: repo})
			verified := make(chan bool, 2)
			s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				verified <- r.TLS != nil && len(r.TLS.VerifiedChains) > 0
				management.ServeHTTP(w, r)
			}))
			s.TLS, err = identity.ServerTLS(credentialTimeCertificate(t, ca, key, serverID, issued), roots, contract.RoleController)
			if err != nil {
				t.Fatal(err)
			}
			// Only the TLS handshake clock is historical. The real HTTP handler
			// must use the current request time, even on the established session.
			handshakeTime := issued.Add(time.Minute)
			s.TLS.Time = func() time.Time { return handshakeTime }
			s.StartTLS()
			defer s.Close()
			clientTLS, err := identity.ClientTLS(credentialTimeCertificate(t, ca, key, clientID, issued), roots, serverID)
			if err != nil {
				t.Fatal(err)
			}
			clientTLS.Time = func() time.Time { return handshakeTime }
			transport := &http.Transport{TLSClientConfig: clientTLS, MaxConnsPerHost: 1}
			defer transport.CloseIdleConnections()
			client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
			var firstConn net.Conn
			call := func(method, path, body string, reused bool) int {
				t.Helper()
				req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/json")
				var got httptrace.GotConnInfo
				req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
					GotConn: func(info httptrace.GotConnInfo) { got = info },
				}))
				res, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				_, readErr := io.Copy(io.Discard, res.Body)
				closeErr := res.Body.Close()
				if readErr != nil || closeErr != nil {
					t.Fatalf("response drain: %v, close: %v", readErr, closeErr)
				}
				if !<-verified {
					t.Fatal("fixture request did not have a normally verified TLS chain")
				}
				if reused {
					if !got.Reused || got.Conn != firstConn {
						t.Fatal("mutation did not reuse the authenticated TLS connection")
					}
				} else {
					firstConn = got.Conn
				}
				return res.StatusCode
			}
			if code := call(http.MethodGet, "/healthz", "", false); code != http.StatusOK {
				t.Fatalf("initial connection health: %d", code)
			}
			body := `{"id":"d8229940-1234-4234-9234-123456789abc","role":"relay","name":"Relay","endpoint":"https://relay.example.test","trustRef":"relay-ca","revision":1}`
			code := call(http.MethodPost, "/api/v1/nodes", body, true)
			wantCode, wantCalls := http.StatusCreated, int32(1)
			if expired {
				wantCode, wantCalls = http.StatusUnauthorized, 0
			}
			if code != wantCode || repo.calls.Load() != wantCalls {
				t.Fatalf("request after handshake: status=%d want=%d repository calls=%d want=%d", code, wantCode, repo.calls.Load(), wantCalls)
			}
		})
	}
}

func TestManagementCredentialTimeChecksEveryChainCertificate(t *testing.T) {
	now := time.Now()
	clientID := identity.Identity{NodeID: "b8229940-1234-4234-9234-123456789abc", Role: contract.RoleController}
	uri, err := identity.URI(clientID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func([]*x509.Certificate) [][]*x509.Certificate
		want   int
	}{
		{"current", func(c []*x509.Certificate) [][]*x509.Certificate { return [][]*x509.Certificate{c} }, http.StatusOK},
		{"leaf_expired", func(c []*x509.Certificate) [][]*x509.Certificate {
			c[0].NotAfter = now.Add(-time.Minute)
			return [][]*x509.Certificate{c}
		}, http.StatusUnauthorized},
		{"intermediate_expired", func(c []*x509.Certificate) [][]*x509.Certificate {
			c[1].NotAfter = now.Add(-time.Minute)
			return [][]*x509.Certificate{c}
		}, http.StatusUnauthorized},
		{"root_expired", func(c []*x509.Certificate) [][]*x509.Certificate {
			c[2].NotAfter = now.Add(-time.Minute)
			return [][]*x509.Certificate{c}
		}, http.StatusUnauthorized},
		{"leaf_future", func(c []*x509.Certificate) [][]*x509.Certificate {
			c[0].NotBefore = now.Add(time.Hour)
			return [][]*x509.Certificate{c}
		}, http.StatusUnauthorized},
		{"intermediate_future", func(c []*x509.Certificate) [][]*x509.Certificate {
			c[1].NotBefore = now.Add(time.Hour)
			return [][]*x509.Certificate{c}
		}, http.StatusUnauthorized},
		{"root_future", func(c []*x509.Certificate) [][]*x509.Certificate {
			c[2].NotBefore = now.Add(time.Hour)
			return [][]*x509.Certificate{c}
		}, http.StatusUnauthorized},
		{"nil_certificate", func(c []*x509.Certificate) [][]*x509.Certificate { c[1] = nil; return [][]*x509.Certificate{c} }, http.StatusUnauthorized},
		{"empty_chain", func(c []*x509.Certificate) [][]*x509.Certificate { return [][]*x509.Certificate{{}} }, http.StatusUnauthorized},
		{"another_current_chain", func(c []*x509.Certificate) [][]*x509.Certificate {
			expiredRoot := *c[2]
			expiredRoot.NotAfter = now.Add(-time.Minute)
			return [][]*x509.Certificate{{c[0], c[1], &expiredRoot}, c}
		}, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chain := make([]*x509.Certificate, 3)
			for i := range chain {
				chain[i] = &x509.Certificate{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
			}
			chain[0].URIs = append(chain[0].URIs, uri)
			chains := tc.mutate(chain)
			repo := &credentialTimeRepository{}
			h := New(Options{Role: contract.RoleController, AllowedPeers: []string{clientID.NodeID}, Repository: repo})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/nodes", nil)
			req.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{chain[0]}, VerifiedChains: chains}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			wantCalls := int32(0)
			if tc.want == http.StatusOK {
				wantCalls = 1
			}
			if w.Code != tc.want || repo.calls.Load() != wantCalls {
				t.Fatalf("status=%d want=%d repository calls=%d want=%d", w.Code, tc.want, repo.calls.Load(), wantCalls)
			}
		})
	}
}
