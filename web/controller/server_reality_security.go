package controller

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
	"github.com/mhsanaei/3x-ui/v2/web/session"
)

type realityScannerService interface {
	ScanRealityTargetContext(context.Context, string, ...string) (*service.RealityScanResult, error)
	FindRealityTargetsContext(context.Context, string) ([]*service.RealityScanResult, error)
}

func (a *ServerController) realityScannerService() realityScannerService {
	if a.realityScanner != nil {
		return a.realityScanner
	}
	return &a.serverService
}

// The scanner configures REALITY inbounds, including ones not yet saved. It
// follows the existing create/edit action grants, not the page's read-only bit
// or a reseller's stored mask. Current session permissions are loaded per request.
func requireRealityScannerAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := session.GetLoginUser(c)
		if user == nil {
			deny(c, http.StatusUnauthorized, "pages.login.loginAgain", c.GetString("base_path"))
			return
		}
		if !user.Can(model.PermCreateInbound) && !user.Can(model.PermEditInbound) {
			landing := ""
			if wantsHTML(c) {
				landing = landingPath(c)
			}
			deny(c, http.StatusForbidden, "pages.admins.forbidden", landing)
			return
		}
		c.Next()
	}
}

// These legacy GETs initiate network I/O, so SameSite=Lax alone cannot protect
// them from cross-site navigations. Require the panel's existing Ajax header on
// EVERY request. A foreign page cannot set it without a CORS preflight; the panel
// provides no CORS grant. Origin/Fetch Metadata also reject sibling origins.
// No forwarded Host is trusted: reverse proxies must preserve the public Host.
func requireRealityScannerRequest() gin.HandlerFunc {
	return func(c *gin.Context) {
		headers := c.Request.Header
		allowed := len(headers.Values("X-Requested-With")) == 1 && isAjax(c)
		if sites := headers.Values("Sec-Fetch-Site"); len(sites) > 0 {
			allowed = allowed && len(sites) == 1 && sites[0] == "same-origin"
		}
		if origins := headers.Values("Origin"); len(origins) > 0 {
			origin, err := url.Parse(origins[0])
			allowed = allowed && len(origins) == 1 && err == nil &&
				(origin.Scheme == "http" || origin.Scheme == "https") &&
				strings.EqualFold(origin.Host, c.Request.Host) && origin.User == nil &&
				origin.Path == "" && origin.RawQuery == "" && !origin.ForceQuery &&
				origin.Fragment == "" && origin.Opaque == ""
			if err == nil && c.Request.TLS != nil {
				allowed = allowed && origin.Scheme == "https"
			}
		}
		if !allowed {
			pureJsonMsg(c, http.StatusForbidden, false, I18nWeb(c, "fail"))
			c.Abort()
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
