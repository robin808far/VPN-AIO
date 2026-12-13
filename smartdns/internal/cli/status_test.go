package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/controller"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

const (
	statusTargetID = "a8229940-1234-4234-9234-123456789abc"
	statusClientID = "b8229940-1234-4234-9234-123456789abc"
	statusOtherID  = "c8229940-1234-4234-9234-123456789abc"
	statusSecret   = "PRIVATE-STATUS-RESPONSE-MUST-NOT-LEAK"
)

type statusFixture struct {
	dir, file, certFile, keyFile string
	cfg                          config.Bootstrap
	ca, caKey                    []byte
	server                       *httptest.Server
	calls                        atomic.Int32
	tlsVersion                   atomic.Uint32
}

func newStatusFixture(t *testing.T, role contract.Role, handler http.Handler) *statusFixture {
	t.Helper()
	f := &statusFixture{dir: t.TempDir()}
	var err error
	f.ca, f.caKey, err = identity.NewCA(time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal("create fixture CA")
	}
	serverPEM, serverKey, serverCert := statusCertificate(t, f.ca, f.caKey, identity.Identity{NodeID: statusTargetID, Role: role}, nil)
	clientPEM, clientKey, _ := statusCertificate(t, f.ca, f.caKey, identity.Identity{NodeID: statusClientID, Role: contract.RoleController}, nil)
	f.certFile = filepath.Join(f.dir, "client.pem")
	f.keyFile = filepath.Join(f.dir, "client.key")
	f.file = filepath.Join(f.dir, "bootstrap.json")
	f.cfg = config.Bootstrap{SchemaVersion: 1, NodeID: statusTargetID, Role: role,
		StateDir: filepath.Join(f.dir, "absent-state"), CertFile: filepath.Join(f.dir, "server.pem"),
		KeyFile: filepath.Join(f.dir, "server.key"), CAFile: filepath.Join(f.dir, "ca.pem"), AllowedPeers: []string{statusClientID}}
	for path, body := range map[string][]byte{f.certFile: clientPEM, f.keyFile: clientKey, f.cfg.CertFile: serverPEM, f.cfg.KeyFile: serverKey, f.cfg.CAFile: f.ca} {
		statusWrite(t, path, body)
	}
	if handler == nil {
		handler = controller.New(controller.Options{Role: role, Version: "fixture-remote-7.8.9", AllowedPeers: f.cfg.AllowedPeers})
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(f.ca) {
		t.Fatal("fixture trust roots")
	}
	serverTLS, err := identity.ServerTLS(serverCert, roots, contract.RoleController)
	if err != nil {
		t.Fatal("fixture server TLS")
	}
	f.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.TLS != nil {
			f.tlsVersion.Store(uint32(r.TLS.Version))
		}
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/api/v1/status" || r.ContentLength > 0 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("request exceeded the fixed read-only status route")
		}
		handler.ServeHTTP(w, r)
	}))
	f.server.TLS = serverTLS
	f.server.Config.ErrorLog = log.New(io.Discard, "", 0)
	f.server.StartTLS()
	t.Cleanup(f.server.Close)
	f.cfg.Listen = f.server.Listener.Addr().String()
	f.writeConfig(t)
	return f
}

func statusCertificate(t *testing.T, ca, caKey []byte, id identity.Identity, mutate func(*x509.Certificate)) ([]byte, []byte, tls.Certificate) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal("fixture key generation")
	}
	certPEM, err := identity.Issue(ca, caKey, id, public, time.Now().Add(-time.Minute), time.Hour)
	if err != nil {
		t.Fatal("fixture certificate issuance")
	}
	if mutate != nil {
		block, _ := pem.Decode(certPEM)
		leaf, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal("fixture leaf")
		}
		mutate(leaf)
		caBlock, _ := pem.Decode(ca)
		parent, err := x509.ParseCertificate(caBlock.Bytes)
		if err != nil {
			t.Fatal("fixture parent")
		}
		keyBlock, _ := pem.Decode(caKey)
		signer, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
		if err != nil {
			t.Fatal("fixture signer")
		}
		der, err := x509.CreateCertificate(rand.Reader, leaf, parent, public, signer)
		if err != nil {
			t.Fatal("fixture certificate mutation")
		}
		certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal("fixture key encoding")
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal("fixture key pair")
	}
	return certPEM, keyPEM, pair
}

func statusWrite(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal("write fixture input")
	}
}

func (f *statusFixture) writeConfig(t *testing.T) {
	t.Helper()
	body, err := json.Marshal(f.cfg)
	if err != nil {
		t.Fatal("encode fixture bootstrap")
	}
	statusWrite(t, f.file, body)
}

func (f *statusFixture) args() []string {
	return []string{"status", "--file", f.file, "--client-cert", f.certFile, "--client-key", f.keyFile}
}

func statusRun(t *testing.T, ctx context.Context, args []string, wantCode int, forbidden ...string) []byte {
	t.Helper()
	var out, stderr bytes.Buffer
	code := Run(ctx, args, &out, &stderr)
	if code != wantCode {
		t.Errorf("status exit=%d; want=%d (stdout bytes=%d stderr bytes=%d)", code, wantCode, out.Len(), stderr.Len())
	}
	if wantCode != 0 {
		if out.Len() != 0 || stderr.Len() == 0 || stderr.Len() > 200 {
			t.Error("failure must have empty stdout and a small explicit diagnostic")
		}
		for _, value := range append(forbidden, statusSecret, "-----BEGIN", "PRIVATE KEY") {
			if value != "" && (strings.Contains(stderr.String(), value) || strings.Contains(out.String(), value)) {
				t.Error("status leaked a path, credential, or response body")
			}
		}
	} else if stderr.Len() != 0 {
		t.Error("successful status wrote stderr")
	}
	return out.Bytes()
}

func TestCLIStatusVerifiedRemoteForEveryRole(t *testing.T) {
	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		t.Run(string(role), func(t *testing.T) {
			f := newStatusFixture(t, role, nil)
			// Only the explicit Controller credentials may be used, even when the
			// target's own certificate and private key do not exist locally.
			if os.Remove(f.cfg.CertFile) != nil || os.Remove(f.cfg.KeyFile) != nil {
				t.Fatal("remove target-only credential files")
			}
			before := statusSnapshot(t, f.dir)
			body := statusRun(t, t.Context(), f.args(), 0)
			var got contract.Status
			if err := contract.DecodeJSON(bytes.NewReader(body), &got); err != nil || got.Version != "fixture-remote-7.8.9" || got.Version == Version || got.Role != role || got.APIMajor != 1 || got.SchemaVersion != 1 || got.ObservedAt.IsZero() || got.Runtime != "running" || got.Installation != "installed" || got.Health.Control != "ready" || got.Health.Data != "not_available" || !got.Capabilities.Management || got.Capabilities.NodeInventory || got.Capabilities.Forwarding || got.Capabilities.RemoteLifecycle {
				t.Error("status did not preserve the verified management-only remote response")
			}
			if f.calls.Load() != 1 || f.tlsVersion.Load() != tls.VersionTLS13 {
				t.Error("status must make one TLS 1.3 request")
			}
			statusUnchanged(t, f, before)
		})
	}
}

func TestCLIStatusControllerInventoryIsRemoteCapability(t *testing.T) {
	for _, available := range []bool{false, true} {
		name := "without repository"
		if available {
			name = "with repository"
		}
		t.Run(name, func(t *testing.T) {
			remote := contract.FoundationStatus(contract.RoleController, "fixture-remote-7.8.9")
			remote.Capabilities.NodeInventory = available
			f := newStatusFixture(t, contract.RoleController, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(remote)
			}))
			body := statusRun(t, t.Context(), f.args(), 0)
			var got contract.Status
			if contract.DecodeJSON(bytes.NewReader(body), &got) != nil || got != remote || f.calls.Load() != 1 {
				t.Error("status did not preserve the Controller's advertised inventory capability")
			}
		})
	}
}

func TestCLIStatusRequiresExplicitArguments(t *testing.T) {
	f := newStatusFixture(t, contract.RoleRelay, nil)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing all", []string{"status"}},
		{"missing bootstrap", []string{"status", "--client-cert", f.certFile, "--client-key", f.keyFile}},
		{"missing cert", []string{"status", "--file", f.file, "--client-key", f.keyFile}},
		{"missing key", []string{"status", "--file", f.file, "--client-cert", f.certFile}},
		{"missing flag value", []string{"status", "--file"}},
		{"unknown flag", append(f.args(), "--"+statusSecret)},
		{"positional", append(f.args(), statusSecret)},
		{"relative cert", []string{"status", "--file", f.file, "--client-cert", "relative.pem", "--client-key", f.keyFile}},
		{"relative key", []string{"status", "--file", f.file, "--client-cert", f.certFile, "--client-key", "relative.key"}},
		{"unclean cert", []string{"status", "--file", f.file, "--client-cert", f.dir + string(os.PathSeparator) + "." + string(os.PathSeparator) + "client.pem", "--client-key", f.keyFile}},
		{"unclean key", []string{"status", "--file", f.file, "--client-cert", f.certFile, "--client-key", f.dir + string(os.PathSeparator) + "." + string(os.PathSeparator) + "client.key"}},
	} {
		t.Run(tc.name, func(t *testing.T) { statusRun(t, t.Context(), tc.args, 2, f.dir) })
	}
	if f.calls.Load() != 0 {
		t.Error("invalid invocation contacted the server")
	}
}

func TestCLIStatusInvalidBootstrap(t *testing.T) {
	for _, name := range []string{"missing", "malformed", "unknown", "duplicate", "schema", "nonloopback", "identity"} {
		t.Run(name, func(t *testing.T) {
			f := newStatusFixture(t, contract.RoleRelay, nil)
			switch name {
			case "missing":
				if err := os.Remove(f.file); err != nil {
					t.Fatal("remove bootstrap")
				}
			case "malformed":
				statusWrite(t, f.file, []byte(statusSecret))
			case "unknown":
				statusWrite(t, f.file, []byte(`{"secret":"`+statusSecret+`"}`))
			case "duplicate":
				statusWrite(t, f.file, []byte(`{"schemaVersion":1,"schemaVersion":1}`))
			case "schema":
				f.cfg.SchemaVersion = 2
				f.writeConfig(t)
			case "nonloopback":
				f.cfg.Listen = "192.0.2.1:9443"
				f.writeConfig(t)
			case "identity":
				f.cfg.NodeID = "invalid"
				f.writeConfig(t)
			}
			before := statusSnapshot(t, f.dir)
			statusRun(t, t.Context(), f.args(), 1, f.dir)
			if f.calls.Load() != 0 {
				t.Error("invalid bootstrap contacted the server")
			}
			statusUnchanged(t, f, before)
		})
	}
}

func TestCLIStatusRejectsUntrustedServer(t *testing.T) {
	for _, name := range []string{"CA", "UUID", "role", "URI UUID with correct DNS", "URI role with correct DNS", "wrong DNS", "TLS 1.2"} {
		t.Run(name, func(t *testing.T) {
			f := newStatusFixture(t, contract.RoleRelay, nil)
			switch name {
			case "CA":
				ca, key, err := identity.NewCA(time.Now().Add(-time.Hour))
				if err != nil {
					t.Fatal("untrusted CA")
				}
				// Client validation and server client-auth still trust the original
				// CA; only the presented server certificate uses an unknown signer.
				_, _, pair := statusCertificate(t, ca, key, identity.Identity{NodeID: statusTargetID, Role: contract.RoleRelay}, nil)
				f.server.TLS.Certificates = []tls.Certificate{pair}
			case "UUID":
				f.cfg.NodeID = statusOtherID
				f.writeConfig(t)
			case "role":
				f.cfg.Role = contract.RoleExit
				f.writeConfig(t)
			case "URI UUID with correct DNS", "URI role with correct DNS", "wrong DNS":
				id := identity.Identity{NodeID: statusTargetID, Role: contract.RoleRelay}
				if name == "URI UUID with correct DNS" {
					id.NodeID = statusOtherID
				} else if name == "URI role with correct DNS" {
					id.Role = contract.RoleExit
				}
				_, _, pair := statusCertificate(t, f.ca, f.caKey, id, func(c *x509.Certificate) {
					c.DNSNames = []string{statusTargetID + ".smartdns.internal"}
					if name == "wrong DNS" {
						c.DNSNames = []string{"wrong.smartdns.internal"}
					}
				})
				f.server.TLS.Certificates = []tls.Certificate{pair}
			case "TLS 1.2":
				f.server.TLS.MinVersion = tls.VersionTLS12
				f.server.TLS.MaxVersion = tls.VersionTLS12
			}
			statusRun(t, t.Context(), f.args(), 1, f.dir, f.cfg.Listen)
			if f.calls.Load() != 0 {
				t.Error("untrusted TLS peer reached the HTTP route")
			}
		})
	}
}

func TestCLIStatusRequiresAllowedControllerCredentials(t *testing.T) {
	for _, name := range []string{"non-controller", "unlisted", "wrong CA", "expired", "missing cert", "missing key", "malformed cert", "mismatched key", "key directory", "key symlink", "public key permissions"} {
		t.Run(name, func(t *testing.T) {
			f := newStatusFixture(t, contract.RoleRelay, nil)
			switch name {
			case "non-controller", "unlisted", "wrong CA", "expired":
				id := identity.Identity{NodeID: statusClientID, Role: contract.RoleController}
				ca, key := f.ca, f.caKey
				if name == "non-controller" {
					id.Role = contract.RoleRelay
				} else if name == "unlisted" {
					id.NodeID = statusOtherID
				} else if name == "wrong CA" {
					var err error
					ca, key, err = identity.NewCA(time.Now().Add(-time.Hour))
					if err != nil {
						t.Fatal("client CA")
					}
				}
				cert, private, _ := statusCertificate(t, ca, key, id, func(c *x509.Certificate) {
					if name == "expired" {
						c.NotBefore = time.Now().Add(-30 * time.Minute)
						c.NotAfter = time.Now().Add(-time.Minute)
					}
				})
				statusWrite(t, f.certFile, cert)
				statusWrite(t, f.keyFile, private)
			case "missing cert":
				if os.Remove(f.certFile) != nil {
					t.Fatal("remove client cert")
				}
			case "missing key", "key directory", "key symlink":
				if os.Remove(f.keyFile) != nil {
					t.Fatal("remove client key")
				}
				if name == "key directory" && os.Mkdir(f.keyFile, 0700) != nil {
					t.Fatal("create key directory")
				}
				if name == "key symlink" {
					if err := os.Symlink(f.cfg.KeyFile, f.keyFile); err != nil {
						t.Skip("OS does not permit creation of a test key symlink")
					}
				}
			case "malformed cert":
				statusWrite(t, f.certFile, []byte(statusSecret))
			case "mismatched key":
				_, key, _ := statusCertificate(t, f.ca, f.caKey, identity.Identity{NodeID: statusClientID, Role: contract.RoleController}, nil)
				statusWrite(t, f.keyFile, key)
			case "public key permissions":
				if runtime.GOOS == "windows" {
					t.Skip("Unix permission bits do not validate Windows ACLs")
				}
				if os.Chmod(f.keyFile, 0644) != nil {
					t.Fatal("set shared key permissions")
				}
			}
			before := statusSnapshot(t, f.dir)
			statusRun(t, t.Context(), f.args(), 1, f.dir, f.cfg.Listen)
			if f.calls.Load() != 0 {
				t.Error("invalid client credentials reached the HTTP route")
			}
			statusUnchanged(t, f, before)
		})
	}
}

func TestCLIStatusRejectsRedirectAndIgnoresProxy(t *testing.T) {
	var redirected, proxied atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1) }))
	t.Cleanup(target.Close)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { proxied.Add(1) }))
	t.Cleanup(proxy.Close)
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(name, proxy.URL)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	t.Run("verified response", func(t *testing.T) {
		f := newStatusFixture(t, contract.RoleController, nil)
		statusRun(t, t.Context(), f.args(), 0)
		if f.calls.Load() != 1 {
			t.Error("expected one direct status request")
		}
	})
	for _, code := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			f := newStatusFixture(t, contract.RoleController, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", target.URL+"/"+statusSecret)
				w.WriteHeader(code)
				_, _ = io.WriteString(w, statusSecret)
			}))
			statusRun(t, t.Context(), f.args(), 1, f.dir, target.URL, proxy.URL)
			if f.calls.Load() != 1 {
				t.Error("redirect must receive exactly one original request")
			}
		})
	}
	if redirected.Load() != 0 || proxied.Load() != 0 {
		t.Error("status contacted a redirect or proxy target")
	}
}

func TestCLIStatusRejectsInvalidResponses(t *testing.T) {
	valid := contract.FoundationStatus(contract.RoleRelay, "fixture-remote-7.8.9")
	base, err := json.Marshal(valid)
	if err != nil {
		t.Fatal("fixture status JSON")
	}
	mutate := func(change func(*contract.Status)) string {
		s := valid
		change(&s)
		body, err := json.Marshal(s)
		if err != nil {
			t.Fatal("fixture response")
		}
		return string(body)
	}
	for _, tc := range []struct{ name, body string }{
		{"malformed", string(base[:len(base)-1])},
		{"array", "[]"},
		{"null", "null"},
		{"empty", "{}"},
		{"oversized", strings.Repeat(" ", contract.MaxJSONBytes) + string(base)},
		{"unknown", strings.Replace(string(base), `"apiMajor":1`, `"secret":"`+statusSecret+`","apiMajor":1`, 1)},
		{"duplicate", strings.Replace(string(base), `"apiMajor":1`, `"apiMajor":1,"apiMajor":1`, 1)},
		{"case alias", strings.Replace(string(base), `"apiMajor"`, `"APIMajor"`, 1)},
		{"nested case alias", strings.Replace(string(base), `"data"`, `"Data"`, 1)},
		{"nested unknown", strings.Replace(string(base), `"data":`, `"secret":true,"data":`, 1)},
		{"nested duplicate", strings.Replace(string(base), `"forwarding":false`, `"forwarding":false,"forwarding":false`, 1)},
		{"missing capability", strings.Replace(string(base), `,"forwarding":false`, "", 1)},
		{"null capability", strings.Replace(string(base), `"forwarding":false`, `"forwarding":null`, 1)},
		{"trailing JSON", string(base) + "{}"},
		{"api incompatible", mutate(func(s *contract.Status) { s.APIMajor = 2 })},
		{"schema incompatible", mutate(func(s *contract.Status) { s.SchemaVersion = 2 })},
		{"mismatched role", mutate(func(s *contract.Status) { s.Role = contract.RoleExit })},
		{"empty version", mutate(func(s *contract.Status) { s.Version = "" })},
		{"invalid version", mutate(func(s *contract.Status) { s.Version = "version\n" + statusSecret })},
		{"missing observation", mutate(func(s *contract.Status) { s.ObservedAt = time.Time{} })},
		{"invalid observation", strings.Replace(string(base), valid.ObservedAt.Format(time.RFC3339Nano), "not-a-time", 1)},
		{"installation unavailable", mutate(func(s *contract.Status) { s.Installation = "unknown" })},
		{"runtime unavailable", mutate(func(s *contract.Status) { s.Runtime = "stopped" })},
		{"control unavailable", mutate(func(s *contract.Status) { s.Health.Control = "not_probed" })},
		{"data capability", mutate(func(s *contract.Status) { s.Health.Data = "ready" })},
		{"management unavailable", mutate(func(s *contract.Status) { s.Capabilities.Management = false })},
		{"wrong inventory capability", mutate(func(s *contract.Status) { s.Capabilities.NodeInventory = true })},
		{"unsupported forwarding", mutate(func(s *contract.Status) { s.Capabilities.Forwarding = true })},
		{"unsupported lifecycle", mutate(func(s *contract.Status) { s.Capabilities.RemoteLifecycle = true })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStatusFixture(t, contract.RoleRelay, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, tc.body)
			}))
			statusRun(t, t.Context(), f.args(), 1, f.dir)
			if f.calls.Load() != 1 {
				t.Error("response test did not reach the real TLS fixture")
			}
		})
	}
}

func TestCLIStatusUnavailableHasNoFallbackOrMutation(t *testing.T) {
	for _, name := range []string{"closed", "HTTP failure", "truncated body"} {
		t.Run(name, func(t *testing.T) {
			f := newStatusFixture(t, contract.RoleController, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if name == "truncated body" {
					w.Header().Set("Content-Length", "4096")
				} else {
					w.WriteHeader(http.StatusServiceUnavailable)
				}
				_, _ = io.WriteString(w, statusSecret)
			}))
			// A live-looking local database, journal and ownership marker must
			// neither be read as fallback status nor migrated/recovered/locked.
			if os.Mkdir(f.cfg.StateDir, 0700) != nil {
				t.Fatal("fixture state directory")
			}
			for _, file := range []string{"smartdns.db", "smartdns.db-wal", "owner.lock", "journal.json"} {
				statusWrite(t, filepath.Join(f.cfg.StateDir, file), []byte(statusSecret))
			}
			if name == "closed" {
				f.server.Close()
			}
			before := statusSnapshot(t, f.dir)
			statusRun(t, t.Context(), f.args(), 1, f.dir, f.cfg.Listen)
			if name == "closed" && f.calls.Load() != 0 {
				t.Error("closed server received a request")
			}
			statusUnchanged(t, f, before)
		})
	}
}

func TestCLIStatusCancellationAndDeadline(t *testing.T) {
	for _, name := range []string{"cancelled", "caller deadline", "hard deadline", "body deadline"} {
		t.Run(name, func(t *testing.T) {
			deadlineSeen := make(chan struct{}, 1)
			f := newStatusFixture(t, contract.RoleRelay, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if name == "body deadline" {
					w.WriteHeader(http.StatusOK)
					_, _ = io.WriteString(w, `{"apiMajor":`)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
				deadlineSeen <- struct{}{}
			}))
			ctx := t.Context()
			cancel := func() {}
			switch name {
			case "cancelled":
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "caller deadline", "body deadline":
				ctx, cancel = context.WithTimeout(ctx, 250*time.Millisecond)
			}
			defer cancel()
			before := statusSnapshot(t, f.dir)
			started := time.Now()
			statusRun(t, ctx, f.args(), 1, f.dir, f.cfg.Listen)
			if elapsed := time.Since(started); elapsed > 6*time.Second {
				t.Error("status exceeded the five-second network deadline plus scheduling allowance")
			}
			if name == "cancelled" {
				if f.calls.Load() != 0 {
					t.Error("cancelled command contacted the server")
				}
			} else {
				select {
				case <-deadlineSeen:
				case <-time.After(time.Second):
					t.Error("deadline did not cancel the actual HTTP request")
				}
			}
			statusUnchanged(t, f, before)
		})
	}
}

func statusSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case info.Mode().IsRegular():
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			digest := sha256.Sum256(body)
			result[path] = string(digest[:]) + info.Mode().String()
		case entry.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			result[path] = "symlink:" + target
		default:
			result[path] = info.Mode().String()
		}
		return nil
	})
	if err != nil {
		t.Fatal("snapshot fixture files")
	}
	return result
}

func statusUnchanged(t *testing.T, f *statusFixture, before map[string]string) {
	t.Helper()
	if !reflect.DeepEqual(before, statusSnapshot(t, f.dir)) {
		t.Error("status changed local file hashes, permissions, or directory entries")
	}
	if _, existed := before[f.cfg.StateDir]; !existed {
		if _, err := os.Lstat(f.cfg.StateDir); !os.IsNotExist(err) {
			t.Error("status created local runtime/SQLite state")
		}
	}
}
