package controller

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/logger"
	"github.com/mhsanaei/3x-ui/v2/web/locale"
	"github.com/mhsanaei/3x-ui/v2/web/session"
	"github.com/op/go-logging"
)

// Invalid, non-network inputs make even the vulnerable baseline safe to test.
var realityAdmissionURLs = []string{
	"/panel/api/server/scanRealityTarget?target=",
	"/panel/api/server/findRealityTargets?query=0.0.0.0%2F0",
}

func realityAdmissionRequest(user *model.User, path string, headers http.Header) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(withUser(user), (&APIController{}).checkAPIAuth)
	(&ServerController{}).initRouter(router.Group("/panel/api/server"))
	request := httptest.NewRequest(http.MethodGet, "https://panel.example"+path, nil)
	request.Header = headers.Clone()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestRealityScannerAuthorization(t *testing.T) {
	t.Setenv("VPNAIO_LOG_FOLDER", t.TempDir())
	logger.InitLogger(logging.CRITICAL)
	cases := []struct {
		name string
		user *model.User
		want string
		code int
	}{
		{"anonymous", nil, "", http.StatusNotFound},
		{"disabled", &model.User{Enable: false, Permissions: model.PermEditInbound}, "forbidden", http.StatusOK},
		{"read only", &model.User{Enable: true, Permissions: model.PermAccessInbounds}, "forbidden", http.StatusOK},
		{"client editor", &model.User{Enable: true, Permissions: model.PermCreateClient | model.PermEditClient}, "forbidden", http.StatusOK},
		{"unrelated admin", &model.User{Enable: true, Permissions: model.PermXraySettings | model.PermPanelSettings}, "forbidden", http.StatusOK},
		{"reseller tampered mask", &model.User{Enable: true, IsReseller: true, Permissions: model.PermCreateInbound | model.PermEditInbound}, "forbidden", http.StatusOK},
		{"creator", &model.User{Enable: true, Permissions: model.PermCreateInbound}, "", http.StatusOK},
		{"editor", &model.User{Enable: true, Permissions: model.PermEditInbound}, "", http.StatusOK},
		{"super admin", &model.User{Enable: true, IsSuperAdmin: true}, "", http.StatusOK},
	}
	for _, path := range realityAdmissionURLs {
		for _, tc := range cases {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				response := realityAdmissionRequest(tc.user, path, http.Header{"X-Requested-With": {"XMLHttpRequest"}})
				if response.Code != tc.code {
					t.Fatalf("HTTP %d, want %d: %s", response.Code, tc.code, response.Body.String())
				}
				body := response.Body.String()
				if tc.want != "" && !strings.Contains(body, tc.want) {
					t.Fatalf("missing permission denial %q: %s", tc.want, body)
				}
				if tc.user != nil && tc.want == "" && strings.Contains(body, "forbidden") {
					t.Fatalf("existing inbound permission refused: %s", body)
				}
			})
		}
	}
}

func TestRealityScannerCSRFAdmission(t *testing.T) {
	t.Setenv("VPNAIO_LOG_FOLDER", t.TempDir())
	logger.InitLogger(logging.CRITICAL)
	user := &model.User{Enable: true, IsSuperAdmin: true}
	cases := []struct {
		name    string
		headers http.Header
		denied  bool
	}{
		{"navigation", http.Header{}, true},
		{"wrong ajax value", http.Header{"X-Requested-With": {"fetch"}}, true},
		{"repeated ajax", http.Header{"X-Requested-With": {"XMLHttpRequest", "XMLHttpRequest"}}, true},
		{"cross site", http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Sec-Fetch-Site": {"cross-site"}}, true},
		{"sibling site", http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Sec-Fetch-Site": {"same-site"}}, true},
		{"foreign origin", http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Origin": {"https://evil.example"}}, true},
		{"null origin", http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Origin": {"null"}}, true},
		{"repeated origin", http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Origin": {"https://panel.example", "https://evil.example"}}, true},
		{"malformed origin", http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Origin": {"https://panel.example/path"}}, true},
		{"legacy ajax", http.Header{"X-Requested-With": {"XMLHttpRequest"}}, false},
		{"same origin", http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Origin": {"https://panel.example"}, "Sec-Fetch-Site": {"same-origin"}}, false},
	}
	for _, path := range realityAdmissionURLs {
		for _, tc := range cases {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				response := realityAdmissionRequest(user, path, tc.headers)
				if tc.denied {
					if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), `"success":false`) {
						t.Fatalf("CSRF request reached scanner: HTTP %d %s", response.Code, response.Body.String())
					}
				} else if response.Code != http.StatusOK {
					t.Fatalf("panel Ajax request refused: HTTP %d %s", response.Code, response.Body.String())
				}
			})
		}
	}
}

func TestRealityScannerCurrentSessionPermissions(t *testing.T) {
	t.Setenv("VPNAIO_LOG_FOLDER", t.TempDir())
	logger.InitLogger(logging.CRITICAL)
	if err := database.InitDB(filepath.Join(t.TempDir(), "scanner.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	user := &model.User{Username: "scanner-session", Password: "test", Enable: true, Permissions: model.PermEditInbound}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(sessions.Sessions("scanner-test", cookie.NewStore([]byte("scanner-test-signing-key-32-bytes!"))))
	router.Use(func(c *gin.Context) {
		c.Set("base_path", "/")
		c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
		c.Next()
	})
	router.GET("/test-login", func(c *gin.Context) {
		session.SetLoginUser(c, user)
		if err := sessions.Default(c).Save(); err != nil {
			t.Error(err)
		}
		c.Status(http.StatusOK)
	})
	group := router.Group("/panel/api/server", (&APIController{}).checkAPIAuth)
	(&ServerController{realityScanner: &realityScannerRecorder{}}).initRouter(group)
	login := httptest.NewRecorder()
	router.ServeHTTP(login, httptest.NewRequest(http.MethodGet, "/test-login", nil))
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("login cookie count = %d", len(cookies))
	}
	call := func(path string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.AddCookie(cookies[0])
		request.Header.Set("X-Requested-With", "XMLHttpRequest")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		return recorder
	}
	for _, path := range realityAdmissionURLs {
		response := call(path)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"success":true`) {
			t.Fatalf("authorized session failed: HTTP %d %s", response.Code, response.Body.String())
		}
	}
	if err := db.Model(user).Update("permissions", model.PermAccessInbounds).Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range realityAdmissionURLs {
		if response := call(path); !strings.Contains(response.Body.String(), "forbidden") {
			t.Fatalf("stale session retained scan permission: %s", response.Body.String())
		}
	}
	if err := db.Model(user).Update("enable", false).Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range realityAdmissionURLs {
		if response := call(path); response.Code != http.StatusNotFound {
			t.Fatalf("disabled session HTTP %d, want 404", response.Code)
		}
	}
	if err := db.Delete(user).Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range realityAdmissionURLs {
		if response := call(path); response.Code != http.StatusNotFound {
			t.Fatalf("deleted session HTTP %d, want 404", response.Code)
		}
	}
}
