package test_unit

import (
	"bytes"
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The service package requires Linux. Run the actual Start declaration and the
// contiguous initRouter prefix through session registration with real Gin,
// cookie sessions and network listeners. Only settings, unrelated startup tasks,
// template/controller setup and logging are seams. No VPN service is started.
func TestPanelTLSSecurity(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate panel security test")
	}
	root := filepath.Dir(filepath.Dir(file))
	fixture := t.TempDir()
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("source %s SHA256=%x", name, sha256.Sum256(data))
		return data
	}
	write := func(name string, data []byte) {
		t.Helper()
		path := filepath.Join(fixture, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Logf("fixture %s SHA256=%x", name, sha256.Sum256(data))
	}
	webSource := read("web/web.go")
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, "web/web.go", webSource, 0)
	if err != nil {
		t.Fatal(err)
	}
	var start, router *ast.FuncDecl
	for _, declaration := range parsed.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok {
			continue
		}
		switch fn.Name.Name {
		case "Start":
			start = fn
		case "initRouter":
			router = fn
		}
	}
	if start == nil || router == nil {
		t.Fatal("panel startup declarations not found")
	}
	// Stop before assetCacheControl: everything preceding it, including settings,
	// session store creation and middleware order, is copied without rewriting.
	end := -1
	for i, statement := range router.Body.List {
		assignment, ok := statement.(*ast.AssignStmt)
		if !ok || len(assignment.Lhs) != 1 {
			continue
		}
		if name, ok := assignment.Lhs[0].(*ast.Ident); ok && name.Name == "assetCacheControl" && i > 0 {
			end = fset.Position(router.Body.List[i-1].End()).Offset
			break
		}
	}
	if end < 0 {
		t.Fatal("session registration boundary not found")
	}
	var source bytes.Buffer
	source.WriteString(panelSecurityFixture)
	source.Write(webSource[fset.Position(start.Pos()).Offset:fset.Position(start.End()).Offset])
	source.WriteString("\n\n")
	source.Write(webSource[fset.Position(router.Pos()).Offset:end])
	source.WriteString("\n_ = assetsBasePath\nreturn engine, nil\n}\n")
	write("go.mod", read("go.mod"))
	write("go.sum", read("go.sum"))
	write("web/web.go", source.Bytes())
	write("web/session/session.go", read("web/session/session.go"))
	write("web/session/cookie_security_test.go", read("web/session/cookie_security_test.go"))
	for _, name := range []string{"cert_reloader.go", "auto_https_listener.go", "auto_https_conn.go"} {
		write("web/network/"+name, read("web/network/"+name))
	}
	write("config/config.go", []byte("package config\nfunc IsDebug() bool { return false }\n"))
	write("logger/logger.go", []byte("package logger\nfunc Info(...interface{}) {}\nfunc Error(...interface{}) {}\nfunc Warning(...interface{}) {}\n"))
	write("database/db.go", []byte("package database\nimport \"gorm.io/gorm\"\nfunc GetDB() *gorm.DB { return nil }\n"))
	write("database/model/user.go", []byte("package model\ntype User struct { Id int; Enable bool }\n"))
	write("web/service/service.go", []byte("package service\ntype CustomGeoService struct{}\nfunc NewCustomGeoService() *CustomGeoService { return &CustomGeoService{} }\n"))
	write("web/middleware/domain.go", []byte(`package middleware
import "github.com/gin-gonic/gin"
func DomainValidatorMiddleware(string) gin.HandlerFunc { return func(c *gin.Context) {} }
`))
	write("web/panel_security_test.go", []byte(panelSecurityCases))
	args := []string{"test", "-mod=readonly", "-buildvcs=false", "-count=1", "-timeout=45s", "-v", "./web", "./web/session"}
	if filter := os.Getenv("VPNAIO_QA_PANEL_SECURITY_FILTER"); filter != "" {
		args = append(args, "-run", filter)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = fixture
	cmd.Env = append(os.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	t.Logf("fixture command: %s\n%s", strings.Join(cmd.Args, " "), output)
	if err != nil {
		t.Fatalf("panel TLS/session fixture: %v", err)
	}
	if !bytes.Contains(output, []byte("=== RUN   Test")) {
		t.Fatal("panel security filter executed no tests")
	}
}

const panelSecurityFixture = `package web
import (
 "context"
 "crypto/tls"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "strconv"
 "time"
 "github.com/gin-contrib/gzip"
 "github.com/gin-contrib/sessions"
 "github.com/gin-contrib/sessions/cookie"
 "github.com/gin-gonic/gin"
 "github.com/robfig/cron/v3"
 "github.com/mhsanaei/3x-ui/v2/config"
 "github.com/mhsanaei/3x-ui/v2/logger"
 "github.com/mhsanaei/3x-ui/v2/web/middleware"
 "github.com/mhsanaei/3x-ui/v2/web/network"
 "github.com/mhsanaei/3x-ui/v2/web/service"
 "github.com/mhsanaei/3x-ui/v2/web/session"
)
// These imports are used by the corrected source; keep the RED fixture buildable.
var _ = errors.Join
var _ = session.ClearSession
type panelSecuritySettings struct { cert, key, basePath string; port int }
func (*panelSecuritySettings) GetTimeLocation() (*time.Location, error) { return time.UTC, nil }
func (s *panelSecuritySettings) GetCertFile() (string, error) { return s.cert, nil }
func (s *panelSecuritySettings) GetKeyFile() (string, error) { return s.key, nil }
func (*panelSecuritySettings) GetListen() (string, error) { return "127.0.0.1", nil }
func (s *panelSecuritySettings) GetPort() (int, error) { return s.port, nil }
func (s *panelSecuritySettings) GetBasePath() (string, error) { return s.basePath, nil }
func (*panelSecuritySettings) GetWebDomain() (string, error) { return "", nil }
func (*panelSecuritySettings) GetSecret() ([]byte, error) { return []byte("synthetic-panel-cookie-key-32byte"), nil }
func (*panelSecuritySettings) GetSessionMaxAge() (int, error) { return 5, nil }
func (*panelSecuritySettings) GetTgbotEnabled() (bool, error) { return false, nil }
type panelSecurityBot struct{}
func (*panelSecurityBot) NewTgbot() *panelSecurityBot { return &panelSecurityBot{} }
func (*panelSecurityBot) Start(interface{}) {}
type Server struct {
 httpServer *http.Server
 listener net.Listener
 settingService panelSecuritySettings
 cron *cron.Cron
 customGeoService *service.CustomGeoService
 tgbotService panelSecurityBot
 taskCalls, stopCalls int
}
func (s *Server) startTask() { s.taskCalls++ }
func (s *Server) Stop() error {
 s.stopCalls++
 if s.cron != nil { s.cron.Stop() }
 if s.httpServer != nil { _ = s.httpServer.Close() }
 if s.listener != nil { _ = s.listener.Close() }
 return nil
}
var i18nFS interface{}
var _ = context.Background
`

const panelSecurityCases = `package web
import (
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/pem"
 "fmt"
 "io"
 "math/big"
 "net"
 "net/http"
 "net/http/cookiejar"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "testing"
 "time"
 "github.com/gin-contrib/sessions"
 "github.com/gin-gonic/gin"
 "github.com/mhsanaei/3x-ui/v2/database/model"
 "github.com/mhsanaei/3x-ui/v2/web/session"
)

func panelSecurityRouter(t *testing.T) *gin.Engine {
 t.Helper()
 server := &Server{settingService: panelSecuritySettings{basePath: "/panel/"}}
 router, err := server.initRouter()
 if err != nil { t.Fatal(err) }
 router.GET("/panel/set", func(c *gin.Context) {
  session.SetLoginUser(c, &model.User{Id: 42, Enable: true})
  if err := sessions.Default(c).Save(); err != nil { t.Fatal(err) }
  c.Status(http.StatusNoContent)
 })
 router.GET("/panel/read", func(c *gin.Context) { c.JSON(http.StatusOK, sessions.Default(c).Get("LOGIN_USER")) })
 router.GET("/panel/logout", func(c *gin.Context) {
  session.ClearSession(c)
  if err := sessions.Default(c).Save(); err != nil { t.Fatal(err) }
  c.Status(http.StatusNoContent)
 })
 return router
}

func panelSecurityRequest(router *gin.Engine, target string, cookies []*http.Cookie, spoof bool) *httptest.ResponseRecorder {
 request := httptest.NewRequest(http.MethodGet, target, nil)
 for _, cookie := range cookies { request.AddCookie(cookie) }
 if spoof {
  request.Header.Set("X-Forwarded-Proto", "https")
  request.Header.Set("Forwarded", "proto=https;host=panel.example")
 }
 response := httptest.NewRecorder()
 router.ServeHTTP(response, request)
 return response
}

func panelSecurityCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
 t.Helper()
 cookies := response.Result().Cookies()
 if len(cookies) == 0 { t.Fatal("session cookie missing") }
 cookie := cookies[len(cookies)-1]
 if cookie.Name != "vpn-aio" || cookie.Path != "/panel/" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
  t.Fatal("session cookie name/path/HttpOnly/SameSite changed")
 }
 return cookie
}

func TestSessionCookieSecurity(t *testing.T) {
 cases := []struct { name, override, scheme string; spoof, secure bool }{
  {"plain_http", "false", "http", false, false},
  {"direct_tls", "false", "https", false, true},
  {"explicit_proxy_tls", "true", "http", false, true},
  {"spoofed_proxy_headers", "false", "http", true, false},
  {"tls_with_proxy_headers", "false", "https", true, true},
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   t.Setenv("VPNAIO_SESSION_SECURE", tc.override)
   router := panelSecurityRouter(t)
   response := panelSecurityRequest(router, tc.scheme+"://panel.example/panel/set", nil, tc.spoof)
   if response.Code != http.StatusNoContent { t.Fatalf("login status = %d", response.Code) }
   cookie := panelSecurityCookie(t, response)
   if cookie.Secure != tc.secure { t.Errorf("session Secure = %v, want %v", cookie.Secure, tc.secure) }
   if cookie.MaxAge != 300 { t.Errorf("MaxAge = %d, want 300", cookie.MaxAge) }
   logout := panelSecurityRequest(router, tc.scheme+"://panel.example/panel/logout", []*http.Cookie{cookie}, tc.spoof)
   expired := panelSecurityCookie(t, logout)
   if expired.Secure != tc.secure || expired.MaxAge != -1 { t.Errorf("logout Secure = %v, MaxAge = %d; want %v, -1", expired.Secure, expired.MaxAge, tc.secure) }
  })
 }
}

func TestSessionLegacyCookieUpgradedOnTLSRead(t *testing.T) {
 t.Setenv("VPNAIO_SESSION_SECURE", "false")
 router := panelSecurityRouter(t)
 old := panelSecurityCookie(t, panelSecurityRequest(router, "http://panel.example/panel/set", nil, false))
 response := panelSecurityRequest(router, "https://panel.example/panel/read", []*http.Cookie{old}, false)
 if response.Code != http.StatusOK || response.Body.String() != "42" { t.Fatal("existing valid session was lost") }
 upgraded := panelSecurityCookie(t, response)
 if !upgraded.Secure || upgraded.MaxAge != 300 { t.Errorf("old cookie not upgraded: Secure = %v, MaxAge = %d", upgraded.Secure, upgraded.MaxAge) }
 empty := panelSecurityRequest(router, "https://panel.example/panel/read", nil, false)
 if empty.Body.String() != "null" || len(empty.Result().Cookies()) != 0 { t.Fatal("anonymous read created a session") }
}

func TestSessionSecureCookieIsNotSentOverHTTP(t *testing.T) {
 t.Setenv("VPNAIO_SESSION_SECURE", "false")
 router := panelSecurityRouter(t)
 certFile, keyFile, _ := panelSecurityPair(t)
 cert, err := tls.LoadX509KeyPair(certFile, keyFile)
 if err != nil { t.Fatal(err) }
 httpsServer := httptest.NewUnstartedServer(router)
 httpsServer.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
 httpsServer.StartTLS()
 defer httpsServer.Close()
 var observed bool
 httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
  _, err := r.Cookie("vpn-aio")
  observed = err == nil
  w.WriteHeader(http.StatusNoContent)
 }))
 defer httpServer.Close()
 jar, err := cookiejar.New(nil)
 if err != nil { t.Fatal(err) }
 client := httpsServer.Client()
 // Go and browsers treat localhost/loopback as secure even over HTTP. Keep
 // the URL's non-loopback test hostname while dialing only these local servers.
 transport := client.Transport.(*http.Transport).Clone()
 transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
  host, port, err := net.SplitHostPort(address)
  if err != nil || host != "panel-security.test" { return nil, fmt.Errorf("unexpected test destination") }
  return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
 }
 defer transport.CloseIdleConnections()
 client.Transport = transport
 client.Jar = jar
 httpsURL := strings.Replace(httpsServer.URL, "127.0.0.1", "panel-security.test", 1)
 httpURL := strings.Replace(httpServer.URL, "127.0.0.1", "panel-security.test", 1)
 response, err := client.Get(httpsURL+"/panel/set")
 if err != nil { t.Fatal(err) }
 response.Body.Close()
 response, err = client.Get(httpURL+"/panel/read")
 if err != nil { t.Fatal(err) }
 response.Body.Close()
 if observed { t.Fatal("TLS session cookie was transmitted to plaintext HTTP on the same host") }
 response, err = client.Get(httpsURL+"/panel/read")
 if err != nil { t.Fatal(err) }
 body, err := io.ReadAll(response.Body)
 response.Body.Close()
 if err != nil || string(body) != "42" { t.Fatal("secure session was not retained on TLS") }
 response, err = client.Get(httpsURL+"/panel/logout")
 if err != nil { t.Fatal(err) }
 response.Body.Close()
 response, err = client.Get(httpsURL+"/panel/read")
 if err != nil { t.Fatal(err) }
 body, err = io.ReadAll(response.Body)
 response.Body.Close()
 if err != nil || string(body) != "null" { t.Fatal("logout did not remove the secure cookie from the jar") }
}

func TestSessionCookieOptionsAreRequestLocal(t *testing.T) {
 t.Setenv("VPNAIO_SESSION_SECURE", "false")
 router := panelSecurityRouter(t)
 var workers sync.WaitGroup
 results := make(chan error, 32)
 for i := 0; i < 32; i++ {
  workers.Add(1)
  go func(i int) {
   defer workers.Done()
   scheme := "http"
   if i%2 == 0 { scheme = "https" }
   response := panelSecurityRequest(router, scheme+"://panel.example/panel/set", nil, true)
   cookies := response.Result().Cookies()
   if len(cookies) != 1 || cookies[0].Secure != (scheme == "https") { results <- fmt.Errorf("request %d inherited another transport's cookie options", i) }
  }(i)
 }
 workers.Wait()
 close(results)
 for err := range results { t.Error(err) }
}

func TestPanelInvalidSecureOverrideStopsStartup(t *testing.T) {
 for _, value := range []string{"", "tru", "https", "yes"} {
  t.Run("invalid_"+value, func(t *testing.T) {
   t.Setenv("VPNAIO_SESSION_SECURE", value)
   server := panelSecurityServer(t, "", "")
   err := server.Start()
   defer server.Stop()
   if err == nil { t.Fatal("invalid secure-cookie deployment setting was accepted") }
   if !strings.Contains(err.Error(), "VPNAIO_SESSION_SECURE") { t.Error("configuration error did not identify the setting") }
   if server.taskCalls != 0 || server.httpServer != nil { t.Error("invalid deployment setting reached serving/tasks") }
   panelSecurityRebind(t, server.settingService.port)
  })
 }
}

func panelSecurityPair(t *testing.T) (string, string, *x509.CertPool) {
 t.Helper()
 pub, key, err := ed25519.GenerateKey(rand.Reader)
 if err != nil { t.Fatal(err) }
 cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "panel-security-test"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"panel-security.test"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
 der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
 if err != nil { t.Fatal(err) }
 private, err := x509.MarshalPKCS8PrivateKey(key)
 if err != nil { t.Fatal(err) }
 dir := t.TempDir()
 certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
 certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
 if err := os.WriteFile(certPath, certPEM, 0o600); err != nil { t.Fatal(err) }
 if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}), 0o600); err != nil { t.Fatal(err) }
 roots := x509.NewCertPool()
 if !roots.AppendCertsFromPEM(certPEM) { t.Fatal("test root certificate") }
 return certPath, keyPath, roots
}

func panelSecurityServer(t *testing.T, cert, key string) *Server {
 t.Helper()
 listener, err := net.Listen("tcp", "127.0.0.1:0")
 if err != nil { t.Fatal(err) }
 port := listener.Addr().(*net.TCPAddr).Port
 listener.Close()
 return &Server{settingService: panelSecuritySettings{cert: cert, key: key, basePath: "/panel/", port: port}}
}

func panelSecurityRebind(t *testing.T, port int) {
 t.Helper()
 listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", fmt.Sprint(port)))
 if err != nil { t.Fatalf("startup leaked its created listener: %v", err) }
 listener.Close()
}

func TestPanelConfiguredTLSFailsClosed(t *testing.T) {
 t.Setenv("VPNAIO_SESSION_SECURE", "false")
 cert, key, _ := panelSecurityPair(t)
 _, otherKey, _ := panelSecurityPair(t)
 invalid := filepath.Join(t.TempDir(), "invalid.pem")
 if err := os.WriteFile(invalid, []byte("not a certificate or private key"), 0o600); err != nil { t.Fatal(err) }
 missing := filepath.Join(t.TempDir(), "missing.pem")
 cases := []struct { name, cert, key string }{
  {"invalid_certificate", invalid, key},
  {"invalid_key", cert, invalid},
  {"missing_certificate_file", missing, key},
  {"missing_key_file", cert, missing},
  {"certificate_only", cert, ""},
  {"key_only", "", key},
  {"mismatched_pair", cert, otherKey},
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   server := panelSecurityServer(t, tc.cert, tc.key)
   err := server.Start()
   defer server.Stop()
   if err == nil { t.Fatal("configured TLS failure started plaintext HTTP") }
   if server.stopCalls != 1 || server.taskCalls != 0 || server.httpServer != nil { t.Error("TLS failure did not stop before serving/background tasks") }
   panelSecurityRebind(t, server.settingService.port)
   conn, dialErr := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", fmt.Sprint(server.settingService.port)), time.Second)
   if dialErr == nil { conn.Close(); t.Error("TLS failure left a listening plaintext endpoint") }
  })
 }
}

func TestPanelTLSAndPlainHTTPStartup(t *testing.T) {
 t.Setenv("VPNAIO_SESSION_SECURE", "false")
 cert, key, roots := panelSecurityPair(t)
 for _, secure := range []bool{false, true} {
  t.Run(fmt.Sprint("TLS_", secure), func(t *testing.T) {
   certFile, keyFile, scheme := "", "", "http"
   if secure { certFile, keyFile, scheme = cert, key, "https" }
   server := panelSecurityServer(t, certFile, keyFile)
   if err := server.Start(); err != nil { t.Fatal(err) }
   defer server.Stop()
   if server.taskCalls != 1 { t.Fatal("valid startup skipped background task registration") }
   transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, DialContext: (&net.Dialer{Timeout: time.Second}).DialContext}
   defer transport.CloseIdleConnections()
   client := &http.Client{Transport: transport, Timeout: 2*time.Second}
   response, err := client.Get(fmt.Sprintf("%s://127.0.0.1:%d/panel/read", scheme, server.settingService.port))
   if err != nil { t.Fatal(err) }
 response.Body.Close()
 if response.StatusCode != http.StatusNotFound { t.Errorf("router status = %d, want 404", response.StatusCode) }
 if (response.TLS != nil) != secure { t.Error("startup served the wrong transport") }
 if secure {
  redirectClient := &http.Client{Timeout: 2*time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
  plain, err := redirectClient.Get(fmt.Sprintf("http://127.0.0.1:%d/panel/login", server.settingService.port))
  if err != nil { t.Fatal(err) }
  plain.Body.Close()
  if plain.StatusCode != http.StatusTemporaryRedirect || !strings.HasPrefix(plain.Header.Get("Location"), "https://") || len(plain.Cookies()) != 0 { t.Fatal("configured TLS exposed plaintext panel handling") }
 }
 server.Stop()
   panelSecurityRebind(t, server.settingService.port)
  })
 }
}
`
