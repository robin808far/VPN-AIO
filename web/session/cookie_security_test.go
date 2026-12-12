package session

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	gsessions "github.com/gorilla/sessions"
)

func securityCookieOptions() sessions.Options {
	return sessions.Options{Path: "/private/", MaxAge: 180, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func securityCookieStore() cookie.Store {
	store := cookie.NewStore([]byte("synthetic-session-security-authentication-key"))
	store.Options(securityCookieOptions())
	return store
}

func securityRouter(t *testing.T, store sessions.Store) *gin.Engine {
	t.Helper()
	policy, err := CookiePolicy("vpn-aio", securityCookieOptions())
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(sessions.Sessions("vpn-aio", store), policy)
	return router
}

func TestCookieSecurityDefaultAndTransport(t *testing.T) {
	t.Setenv("VPNAIO_SESSION_SECURE", "false")
	if err := os.Unsetenv("VPNAIO_SESSION_SECURE"); err != nil {
		t.Fatal(err)
	}
	router := securityRouter(t, securityCookieStore())
	router.GET("/private/", func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set(loginUserKey, 17)
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		c.Status(http.StatusNoContent)
	})
	for _, secure := range []bool{false, true} {
		t.Run(map[bool]string{false: "spoofed_https_url", true: "actual_tls"}[secure], func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "https://panel.example/private/", nil)
			request.TLS = nil
			if secure {
				request.TLS = &tls.ConnectionState{}
			}
			request.Header.Set("X-Forwarded-Proto", "https")
			request.Header.Set("Forwarded", "proto=https")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			cookies := response.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Secure != secure {
				t.Fatalf("cookie transport policy = %v, expected Secure=%v", len(cookies), secure)
			}
		})
	}
}

func TestCookieSecurityOverrideIsStartupSnapshot(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(map[bool]string{false: "false", true: "true"}[force], func(t *testing.T) {
			t.Setenv("VPNAIO_SESSION_SECURE", map[bool]string{false: "false", true: "true"}[force])
			store := securityCookieStore()
			router := securityRouter(t, store)
			// Request handling must neither reread deployment settings nor change
			// the shared cookie store, even if the environment changes afterwards.
			t.Setenv("VPNAIO_SESSION_SECURE", "invalid-after-startup")
			router.GET("/private/", func(c *gin.Context) {
				s := sessions.Default(c)
				s.Set(loginUserKey, 17)
				if err := s.Save(); err != nil {
					t.Fatal(err)
				}
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://panel.example/private/", nil))
			cookies := response.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Secure != force {
				t.Fatal("request did not use startup cookie policy")
			}
			untouched, err := store.New(httptest.NewRequest(http.MethodGet, "/", nil), "unrelated")
			if err != nil || untouched.Options.Secure {
				t.Fatal("request mutated shared store defaults")
			}
		})
	}
}

type securityFailingStore struct {
	sessions.Store
	fail bool
}

func (s *securityFailingStore) Get(r *http.Request, name string) (*gsessions.Session, error) {
	return gsessions.GetRegistry(r).Get(s, name)
}

func (s *securityFailingStore) Save(r *http.Request, w http.ResponseWriter, value *gsessions.Session) error {
	if s.fail {
		return errors.New("synthetic cookie persistence failure")
	}
	return s.Store.Save(r, w, value)
}

func TestCookieSecurityRenewalFailureStopsHandler(t *testing.T) {
	t.Setenv("VPNAIO_SESSION_SECURE", "false")
	store := &securityFailingStore{Store: securityCookieStore()}
	router := securityRouter(t, store)
	called := 0
	router.GET("/private/seed", func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set(loginUserKey, 17)
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
	})
	router.GET("/private/read", func(c *gin.Context) { called++ })
	seed := httptest.NewRecorder()
	router.ServeHTTP(seed, httptest.NewRequest(http.MethodGet, "http://panel.example/private/seed", nil))
	cookies := seed.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("seed cookie missing")
	}
	store.fail = true
	request := httptest.NewRequest(http.MethodGet, "https://panel.example/private/read", nil)
	request.AddCookie(cookies[0])
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || called != 0 || len(response.Result().Cookies()) != 0 {
		t.Fatal("failed secure renewal continued or issued a cookie")
	}
	if strings.Contains(response.Body.String(), "persistence") {
		t.Fatal("cookie persistence details leaked in response")
	}
}

func TestCookieSecurityUpgradeDoesNotRenewEveryRequest(t *testing.T) {
	t.Setenv("VPNAIO_SESSION_SECURE", "false")
	router := securityRouter(t, securityCookieStore())
	router.GET("/private/seed", func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set(loginUserKey, 17)
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
	})
	router.GET("/private/read", func(c *gin.Context) {
		c.JSON(http.StatusOK, sessions.Default(c).Get(loginUserKey))
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://panel.example/private/seed", nil))
	cookies := response.Result().Cookies()
	for i := 0; i < 2; i++ {
		request := httptest.NewRequest(http.MethodGet, "https://panel.example/private/read", nil)
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		response = httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Body.String() != "17" {
			t.Fatal("secure upgrade changed session identity")
		}
		issued := response.Result().Cookies()
		if i == 0 {
			if len(issued) != 1 || !issued[0].Secure {
				t.Fatal("legacy cookie was not upgraded")
			}
			cookies = issued
		} else if len(issued) != 0 {
			t.Fatal("secure session expiry was extended on a read-only request")
		}
	}
}
