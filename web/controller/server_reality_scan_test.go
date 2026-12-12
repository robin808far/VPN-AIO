package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
)

type realityScannerRecorder struct {
	ctx    context.Context
	target string
	sni    string
	query  string
}

func (s *realityScannerRecorder) ScanRealityTargetContext(ctx context.Context, target string, names ...string) (*service.RealityScanResult, error) {
	s.ctx, s.target = ctx, target
	if len(names) > 0 {
		s.sni = names[0]
	}
	return &service.RealityScanResult{Target: target, SNI: s.sni, Feasible: true}, nil
}

func (s *realityScannerRecorder) FindRealityTargetsContext(ctx context.Context, query string) ([]*service.RealityScanResult, error) {
	s.ctx, s.query = ctx, query
	return []*service.RealityScanResult{}, nil
}

// Controller forwarding is isolated from DNS/network policy. Service tests prove
// the corresponding SNI on the wire using the real TLS ClientHello.
func TestScanRealityTargetPassesRequestedSNI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(withUser(&model.User{Enable: true, Permissions: model.PermEditInbound}), (&APIController{}).checkAPIAuth)
	scanner := &realityScannerRecorder{}
	(&ServerController{realityScanner: scanner}).initRouter(router.Group("/panel/api/server"))
	query := url.Values{
		"target": {"target.example:443"},
		"sni":    {"selected.local"},
	}
	request := httptest.NewRequest(http.MethodGet, "/panel/api/server/scanRealityTarget?"+query.Encode(), nil)
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()
	request = request.WithContext(ctx)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("scan returned HTTP %d: %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Success bool                      `json:"success"`
		Obj     service.RealityScanResult `json:"obj"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode scan response: %v", err)
	}
	if !response.Success {
		t.Fatalf("scan failed: %s", recorder.Body.String())
	}
	if response.Obj.SNI != "selected.local" {
		t.Errorf("response SNI = %q, want selected.local", response.Obj.SNI)
	}
	if scanner.ctx != ctx || scanner.target != "target.example:443" || scanner.sni != "selected.local" {
		t.Fatalf("request context/target/SNI not forwarded: %+v", scanner)
	}
	cancel()
	if scanner.ctx.Err() != context.Canceled {
		t.Fatal("scanner request context did not cancel")
	}
}

func TestRealityFinderPassesRequestContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(withUser(&model.User{Enable: true, Permissions: model.PermCreateInbound}), (&APIController{}).checkAPIAuth)
	scanner := &realityScannerRecorder{}
	(&ServerController{realityScanner: scanner}).initRouter(router.Group("/panel/api/server"))
	request := httptest.NewRequest(http.MethodGet, "/panel/api/server/findRealityTargets?query=example.com", nil)
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()
	request = request.WithContext(ctx)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || scanner.ctx != ctx || scanner.query != "example.com" {
		t.Fatalf("finder request not forwarded: HTTP %d %+v", recorder.Code, scanner)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("probe response can be cached")
	}
}
