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

// The full service package requires Linux. This fixture runs the unchanged login
// handler, logger, session writer and Telegram message builder with real Gin and
// cookie sessions on either platform. Only authentication results, translation,
// log-folder configuration and the final Telegram send are controlled seams.
func TestLoginAudit(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate login audit test")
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
	// Copy declarations by AST offsets, preserving their actual source bytes.
	decls := func(name string, names ...string) []byte {
		t.Helper()
		data := read(name)
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, name, data, 0)
		if err != nil {
			t.Fatal(err)
		}
		var result bytes.Buffer
		for _, wanted := range names {
			var found ast.Decl
			for _, declaration := range parsed.Decls {
				switch d := declaration.(type) {
				case *ast.FuncDecl:
					if d.Name.Name == wanted {
						found = d
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						if named, ok := spec.(*ast.TypeSpec); ok && named.Name.Name == wanted {
							found = d
						}
					}
				}
			}
			if found == nil {
				t.Fatalf("missing declaration %s in %s", wanted, name)
			}
			result.Write(data[fset.Position(found.Pos()).Offset:fset.Position(found.End()).Offset])
			result.WriteString("\n\n")
		}
		return result.Bytes()
	}
	write("go.mod", read("go.mod"))
	write("go.sum", read("go.sum"))
	write("logger/logger.go", read("logger/logger.go"))
	write("config/config.go", []byte(`package config
import "os"
func GetLogFolder() string { return os.Getenv("VPNAIO_LOG_FOLDER") }
`))
	write("database/model/user.go", []byte(`package model
type User struct { Id int; Username string }
`))
	write("web/entity/msg.go", append([]byte("package entity\n\n"), decls("web/entity/entity.go", "Msg")...))
	write("web/session/session.go", append([]byte(`package session
import (
 "github.com/gin-contrib/sessions"
 "github.com/gin-gonic/gin"
 "github.com/mhsanaei/3x-ui/v2/database/model"
)
const loginUserKey = "LOGIN_USER"
const loginUserCtxKey = "LOGIN_USER_ROW"
`), decls("web/session/session.go", "SetLoginUser")...))
	write("web/service/login.go", append([]byte(loginAuditService), decls("web/service/tgbot.go", "UserLoginNotify")...))
	write("web/controller/index.go", append([]byte(`package controller
import (
 "errors"
 "fmt"
 "net/http"
 "text/template"
 "time"
 "github.com/gin-contrib/sessions"
 "github.com/gin-gonic/gin"
 "github.com/mhsanaei/3x-ui/v2/logger"
 "github.com/mhsanaei/3x-ui/v2/web/entity"
 "github.com/mhsanaei/3x-ui/v2/web/service"
 "github.com/mhsanaei/3x-ui/v2/web/session"
)
`), decls("web/controller/index.go", "LoginForm", "IndexController", "login")...))
	write("web/controller/util.go", append([]byte(`package controller
import (
 "net"
 "net/http"
 "strings"
 "github.com/gin-gonic/gin"
 "github.com/mhsanaei/3x-ui/v2/logger"
 "github.com/mhsanaei/3x-ui/v2/web/entity"
)
type BaseController struct{}
func I18nWeb(_ *gin.Context, name string, _ ...string) string { return name }
`), decls("web/controller/util.go", "getRemoteIp", "jsonMsg", "jsonMsgObj", "pureJsonMsg")...))
	write("web/controller/login_audit_test.go", []byte(loginAuditCases))
	cmd := exec.Command("go", "test", "-mod=readonly", "-buildvcs=false", "-count=1", "-timeout=30s", "-v", "./web/controller")
	cmd.Dir = fixture
	cmd.Env = append(os.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	t.Logf("fixture command: %s\n%s", strings.Join(cmd.Args, " "), output)
	if err != nil {
		t.Fatalf("login audit fixture: %v", err)
	}
}

const loginAuditService = `package service
import (
 "errors"
 "strings"
 "github.com/mhsanaei/3x-ui/v2/database/model"
 "github.com/mhsanaei/3x-ui/v2/logger"
)
type SettingService struct{}
type UserService struct{}
var ErrInvalidTwoFactorCode = errors.New("invalid 2fa code")
var Authenticate func(string, string, string) (*model.User, error)
func (*UserService) CheckUser(u, p, code string) (*model.User, error) {
 return Authenticate(u, p, code)
}
type LoginStatus byte
const LoginSuccess LoginStatus = 1
const LoginFail LoginStatus = 0
type Tgbot struct { settingService SettingService }
var TelegramMessages []string
var hostname = "synthetic-test-host"
func (*Tgbot) IsRunning() bool { return true }
func (*SettingService) GetTgBotLoginNotify() (bool, error) { return true, nil }
func (*Tgbot) I18nBot(key string, params ...string) string {
 if key == "tgbot.messages.2faFailed" { return "Translated 2FA Failed" }
 return key + "[" + strings.Join(params, ",") + "]\n"
}
func (*Tgbot) SendMsgToTgbotAdmins(msg string) { TelegramMessages = append(TelegramMessages, msg) }
`

const loginAuditCases = `package controller
import (
 "encoding/json"
 "errors"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "text/template"
 "time"
 "github.com/gin-contrib/sessions"
 "github.com/gin-contrib/sessions/cookie"
 "github.com/gin-gonic/gin"
 "github.com/mhsanaei/3x-ui/v2/database/model"
 "github.com/mhsanaei/3x-ui/v2/logger"
 "github.com/mhsanaei/3x-ui/v2/web/service"
 "github.com/op/go-logging"
)

func TestLoginAuditBehavior(t *testing.T) {
 gin.SetMode(gin.TestMode)
 const username = "synthetic<audit>&admin"
 const correctPassword = "SYNTHETIC-CORRECT-SECRET<&>\"'"
 const wrongPassword = "SYNTHETIC-WRONG-SECRET<&>\"'"
 const totp = "734981"
 cases := []struct {
  name, password, code string
  authErr error
  success, prompt bool
  notifyPassword string
 }{
  {name: "wrong_password", password: wrongPassword, code: totp, authErr: errors.New("invalid credentials"), notifyPassword: "***"},
  {name: "wrong_2fa", password: correctPassword, code: totp, authErr: service.ErrInvalidTwoFactorCode, notifyPassword: "*** (Translated 2FA Failed)"},
  {name: "wrapped_2fa_error", password: correctPassword, code: totp, authErr: errors.Join(errors.New("factor check"), service.ErrInvalidTwoFactorCode), notifyPassword: "*** (Translated 2FA Failed)"},
  {name: "missing_2fa", password: correctPassword, authErr: service.ErrInvalidTwoFactorCode, prompt: true},
  {name: "success_without_2fa", password: correctPassword, success: true},
  {name: "success_with_2fa", password: correctPassword, code: totp, success: true},
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   logDir := t.TempDir()
   t.Setenv("VPNAIO_LOG_FOLDER", logDir)
   logger.InitLogger(logging.CRITICAL)
   defer logger.CloseLogger()
   beforeLogs := len(logger.GetLogs(10240, "DEBUG"))
   service.TelegramMessages = nil
   authCalls := 0
   service.Authenticate = func(u, p, code string) (*model.User, error) {
    authCalls++
    if u != username || p != tc.password || code != tc.code { t.Error("submitted authentication fields changed") }
    if tc.success { return &model.User{Id: 42, Username: username}, nil }
    return nil, tc.authErr
   }
   router := gin.New()
   router.Use(sessions.Sessions("login-audit-test", cookie.NewStore([]byte("synthetic-cookie-authentication-key"))))
   router.POST("/login", (&IndexController{}).login)
   router.GET("/session", func(c *gin.Context) { c.JSON(http.StatusOK, sessions.Default(c).Get("LOGIN_USER")) })
   form := url.Values{"username": {username}, "password": {tc.password}, "twoFactorCode": {tc.code}}
   request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
   request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
   request.RemoteAddr = "192.0.2.45:32100"
   response := httptest.NewRecorder()
   router.ServeHTTP(response, request)
   if authCalls != 1 { t.Fatalf("authentication calls = %d, want 1", authCalls) }
   if response.Code != http.StatusOK { t.Fatalf("HTTP status = %d", response.Code) }
   var body struct { Success bool; Msg string; Obj map[string]bool }
   if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil { t.Fatal(err) }
   wantMsg := "pages.login.toasts.wrongUsernameOrPassword"
   if tc.success { wantMsg = "pages.login.toasts.successLogin" }
   if tc.prompt { wantMsg = "pages.login.toasts.twoFactorRequired" }
   if body.Success != tc.success || body.Msg != wantMsg || body.Obj["twoFactorRequired"] != tc.prompt {
    t.Errorf("login response changed: %s", response.Body.String())
   }
   if !tc.prompt && body.Obj != nil { t.Error("unexpected response object") }
   cookies := response.Result().Cookies()
   if (len(cookies) != 0) != tc.success { t.Errorf("session cookie count = %d, success=%v", len(cookies), tc.success) }
   followup := httptest.NewRequest(http.MethodGet, "/session", nil)
   for _, cookie := range cookies { followup.AddCookie(cookie) }
   sessionResponse := httptest.NewRecorder()
   router.ServeHTTP(sessionResponse, followup)
   wantSession := "null"
   if tc.success { wantSession = "42" }
   if sessionResponse.Body.String() != wantSession { t.Errorf("persisted session = %s", sessionResponse.Body.String()) }
   logData, err := os.ReadFile(filepath.Join(logDir, "vpn-aio.log"))
   if err != nil { t.Fatal(err) }
   logEntries := logger.GetLogs(10240, "DEBUG")
   newLogs := logEntries[:len(logEntries)-beforeLogs]
   telegram := strings.Join(service.TelegramMessages, "\n")
   for sink, output := range map[string]string{"file_log": string(logData), "buffer_log": strings.Join(newLogs, "\n"), "telegram": telegram, "response": response.Body.String()} {
    for _, secret := range []string{correctPassword, wrongPassword, template.HTMLEscapeString(correctPassword), template.HTMLEscapeString(wrongPassword), totp} {
     if strings.Contains(output, secret) { t.Errorf("%s contains submitted credential material", sink) }
    }
   }
   if tc.prompt {
    if len(logData) != 0 || len(newLogs) != 0 || len(service.TelegramMessages) != 0 { t.Error("missing second factor was audited as a failed login") }
    return
   }
   if len(service.TelegramMessages) != 1 { t.Fatalf("Telegram message count = %d", len(service.TelegramMessages)) }
   for _, metadata := range []string{template.HTMLEscapeString(username), "192.0.2.45"} {
    if !strings.Contains(string(logData), metadata) || !strings.Contains(telegram, metadata) { t.Error("username or IP missing from audit") }
   }
   if !strings.Contains(telegram, time.Now().Format("2006-01-02")) { t.Error("audit time missing") }
   if tc.success {
    if !strings.Contains(telegram, "tgbot.messages.loginSuccess") || strings.Contains(telegram, "Password==") { t.Error("successful login audit changed") }
   } else {
    if !strings.Contains(telegram, "tgbot.messages.loginFailed") || !strings.Contains(telegram, "Password=="+tc.notifyPassword+"]") { t.Error("failed login notification did not use expected redaction/translated marker") }
    if !strings.Contains(string(logData), "WARNING") { t.Error("failed login warning missing") }
   }
  })
 }
}
`
