package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"

	"github.com/gin-gonic/gin"
)

func TestTunnelGroupFormCarriesPeerPort(t *testing.T) {
	input := (tunnelGroupForm{
		Name: "abroad", Role: service.TunnelRoleFullPanel,
		PeerName: "peer", PeerAddress: "2001:db8::1", PeerPort: 2443,
		Enabled: true,
	}).input()
	if input.PeerPort != 2443 || input.PeerAddress != "2001:db8::1" {
		t.Fatalf("peer endpoint was not carried into the service input: %+v", input)
	}
}

func TestTunnelAPIRequiresDedicatedPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(withUser(&model.User{Id: 2, Enable: true, Permissions: model.PermAccessInbounds}))
	NewTunnelController(r.Group("/panel/api/tunnels"))

	req := httptest.NewRequest(http.MethodGet, "/panel/api/tunnels/list", nil)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"success":false`) || !strings.Contains(w.Body.String(), "forbidden") {
		t.Fatalf("a caller without PermTunnel reached the endpoint: status=%d body=%s", w.Code, w.Body.String())
	}
}
