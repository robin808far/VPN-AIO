package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
	"github.com/mhsanaei/3x-ui/v2/xray"
)

const masterNodeClientUUID = "1e33cb76-064c-4080-a819-d90b8998583c"

type nodeClientPeer struct {
	clientPosts []map[string]any
	clientEdits []map[string]any
	identities  []map[string]string
	failSync    bool
}

func newNodeClientPeer(t *testing.T) (*nodeClientPeer, *model.Node) {
	t.Helper()
	peer := &nodeClientPeer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer test-node-secret" {
			t.Error("node request was not authenticated")
		}
		switch {
		case r.URL.Path == "/nodeapi/clients/identity":
			var identity map[string]string
			if err := json.NewDecoder(r.Body).Decode(&identity); err != nil {
				t.Error(err)
			}
			peer.identities = append(peer.identities, identity)
			json.NewEncoder(w).Encode(map[string]any{"success": true})
		case r.URL.Path == "/nodeapi/inbounds/701/clients":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			peer.clientPosts = append(peer.clientPosts, payload)
			if peer.failSync && len(peer.clientPosts) > 1 {
				json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "test sync refused"})
				return
			}
			// Deliberately return independent node users: these must never be
			// copied into master settings, accounts, or subscriptions.
			json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": model.Inbound{
				Id: 701, Settings: `{"clients":[{"email":"node-only","id":"private-node-uuid","subId":"private-node-sub"}]}`,
			}})
		case strings.HasPrefix(r.URL.Path, "/nodeapi/inbounds/701/clients/") && strings.HasSuffix(r.URL.Path, "/del"):
			json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": model.Inbound{
				Id: 701, Settings: `{"clients":[{"email":"node-only","id":"private-node-uuid"}]}`,
			}})
		case strings.HasPrefix(r.URL.Path, "/nodeapi/inbounds/701/clients/"):
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			peer.clientEdits = append(peer.clientEdits, payload)
			json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": model.Inbound{
				Id: 701, Settings: `{"clients":[{"email":"node-only","id":"private-node-uuid"}]}`,
			}})
		default:
			t.Errorf("wrong node target: %s %s", r.Method, r.URL.Path)
			http.Error(w, "wrong node target", http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	node := &model.Node{Name: "remote", Scheme: "http", Address: u.Hostname(), Port: port, BasePath: "/", Token: "test-node-secret", Enabled: true}
	if err := database.GetDB().Create(node).Error; err != nil {
		t.Fatal(err)
	}
	return peer, node
}

func seedNodeClientMirror(t *testing.T, owner int, node *model.Node, client string) *model.Inbound {
	t.Helper()
	inbound := seedMembershipInbound(t, owner, model.VLESS, 49701, client)
	remoteID := 701
	if err := database.GetDB().Model(inbound).Updates(map[string]any{"node_id": node.Id, "remote_id": remoteID}).Error; err != nil {
		t.Fatal(err)
	}
	inbound.NodeID, inbound.RemoteId = &node.Id, &remoteID
	return inbound
}

func assertNodeOnlyClientNotImported(t *testing.T, mirrorID int) {
	t.Helper()
	if inboundHolds(t, mirrorID, "node-only") {
		t.Fatal("independent node client was imported into mirror settings")
	}
	account, err := accountService.GetAccountByEmail("node-only")
	if err != nil || account != nil {
		t.Fatalf("independent node client was imported into accounts: %+v (%v)", account, err)
	}
}

func TestNodeMasterAddUsesRemoteInboundIDAndNeverImportsRemoteUsers(t *testing.T) {
	env := newBulkMembershipEnv(t)
	peer, node := newNodeClientPeer(t)
	mirror := seedNodeClientMirror(t, env.admin.Id, node, "")
	msg := bulkMembershipPost(t, env.admin, "/panel/api/inbounds/addClient", clientBody(t, mirror.Id, map[string]any{
		"id": masterNodeClientUUID, "email": "master-user", "subId": "master-sub", "enable": false,
		"totalGB": float64(123456), "comment": "master settings",
	}, []int{mirror.Id}, false))
	if success, _ := msg["success"].(bool); !success {
		t.Fatalf("add failed: %v", msg)
	}
	if !inboundHolds(t, mirror.Id, "master-user") || len(peer.clientPosts) != 2 {
		t.Fatalf("client did not reach mirror and remote reconcile: posts=%d", len(peer.clientPosts))
	}
	for _, payload := range peer.clientPosts {
		if payload["id"] != float64(701) || payload["nodeId"] != nil || payload["remoteId"] != nil {
			t.Fatalf("leaked master identity or wrong target: %v", payload)
		}
		if !strings.Contains(payload["settings"].(string), masterNodeClientUUID) || strings.Contains(payload["settings"].(string), "node-only") {
			t.Fatal("incorrect client payload")
		}
	}
	if len(peer.identities) != 1 || peer.identities[0]["uuid"] != masterNodeClientUUID || peer.identities[0]["subId"] != "master-sub" {
		t.Fatalf("master identity was not sent: %v", peer.identities)
	}
	assertNodeOnlyClientNotImported(t, mirror.Id)
}

func TestNodeMasterSecondaryMembershipIsSentToExactRemoteInbound(t *testing.T) {
	env := newBulkMembershipEnv(t)
	peer, node := newNodeClientPeer(t)
	local := seedMembershipInbound(t, env.admin.Id, model.VLESS, 49702, "")
	mirror := seedNodeClientMirror(t, env.admin.Id, node, "")
	msg := bulkMembershipPost(t, env.admin, "/panel/api/inbounds/addClient", clientBody(t, local.Id, map[string]any{
		"id": masterNodeClientUUID, "email": "master-user", "subId": "master-sub", "enable": false,
	}, []int{local.Id, mirror.Id}, false))
	if success, _ := msg["success"].(bool); !success {
		t.Fatalf("secondary membership failed: %v", msg)
	}
	if len(peer.clientPosts) != 1 || peer.clientPosts[0]["id"] != float64(701) || !inboundHolds(t, mirror.Id, "master-user") {
		t.Fatalf("secondary membership was not provisioned: %v", peer.clientPosts)
	}
	assertNodeOnlyClientNotImported(t, mirror.Id)
}

func TestNodeMasterReportsRemoteReconcileFailure(t *testing.T) {
	env := newBulkMembershipEnv(t)
	peer, node := newNodeClientPeer(t)
	peer.failSync = true
	mirror := seedNodeClientMirror(t, env.admin.Id, node, "")
	msg := bulkMembershipPost(t, env.admin, "/panel/api/inbounds/addClient", clientBody(t, mirror.Id, map[string]any{
		"id": masterNodeClientUUID, "email": "master-user", "subId": "master-sub", "enable": false,
	}, []int{mirror.Id}, false))
	if success, _ := msg["success"].(bool); success || !strings.Contains(msg["msg"].(string), "node synchronization failed") {
		t.Fatalf("remote sync failure reported as success: %v", msg)
	}
	assertNodeOnlyClientNotImported(t, mirror.Id)
}

func TestNodeMasterDeleteDoesNotImportFullRemoteResponse(t *testing.T) {
	env := newBulkMembershipEnv(t)
	_, node := newNodeClientPeer(t)
	mirror := seedNodeClientMirror(t, env.admin.Id, node, `{"id":"`+masterNodeClientUUID+`","email":"master-user","enable":false}`)
	syncMembershipAccounts(t)
	msg := bulkMembershipPost(t, env.admin, "/panel/api/inbounds/"+strconv.Itoa(mirror.Id)+"/delClient/"+masterNodeClientUUID, "")
	if success, _ := msg["success"].(bool); !success {
		t.Fatalf("delete failed: %v", msg)
	}
	if inboundHolds(t, mirror.Id, "master-user") {
		t.Fatal("deleted client survived in mirror")
	}
	assertNodeOnlyClientNotImported(t, mirror.Id)
}

func TestNodeMasterIdentitySyncDoesNotRequireMirroredUser(t *testing.T) {
	env := newBulkMembershipEnv(t)
	peer, _ := newNodeClientPeer(t)
	local := seedMembershipInbound(t, env.admin.Id, model.VLESS, 49703, "")
	msg := bulkMembershipPost(t, env.admin, "/panel/api/inbounds/addClient", clientBody(t, local.Id, map[string]any{
		"id": masterNodeClientUUID, "email": "shared", "subId": "master-sub", "enable": false,
	}, []int{local.Id}, false))
	if success, _ := msg["success"].(bool); !success || len(peer.identities) != 1 || len(peer.clientPosts) != 0 {
		t.Fatalf("identity sync depended on an imported mirror client: %v; calls=%v", msg, peer.identities)
	}
	if peer.identities[0]["email"] != "shared" || peer.identities[0]["uuid"] != masterNodeClientUUID {
		t.Fatalf("wrong master identity: %v", peer.identities)
	}
}

func TestNodeMasterRejectsMissingRemoteMappingWithoutLocalFallback(t *testing.T) {
	env := newBulkMembershipEnv(t)
	peer, node := newNodeClientPeer(t)
	mirror := seedNodeClientMirror(t, env.admin.Id, node, "")
	if err := database.GetDB().Model(mirror).Update("remote_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	msg := bulkMembershipPost(t, env.admin, "/panel/api/inbounds/addClient", clientBody(t, mirror.Id, map[string]any{
		"id": masterNodeClientUUID, "email": "master-user", "enable": false,
	}, []int{mirror.Id}, false))
	if success, _ := msg["success"].(bool); success || len(peer.clientPosts) != 0 || inboundHolds(t, mirror.Id, "master-user") {
		t.Fatalf("missing mapping fell back to local/wrong target: %v", msg)
	}
}

func TestNodeIdentityEndpointRequiresWriteScope(t *testing.T) {
	newBulkMembershipEnv(t)
	svc := &service.ApiTokenService{}
	readOnly, _, err := svc.Create("read-only", service.ScopeNodeSync)
	if err != nil {
		t.Fatal(err)
	}
	writer, _, err := svc.Create("writer", service.ScopeNodeSync+","+service.ScopeNodeAdmin)
	if err != nil {
		t.Fatal(err)
	}
	controller := &NodeController{}
	router := gin.New()
	router.POST("/nodeapi/clients/identity", controller.requireScope(service.ScopeNodeAdmin), controller.nodeSyncClientIdentity)
	for _, tc := range []struct {
		token string
		code  int
	}{{"", http.StatusUnauthorized}, {readOnly, http.StatusForbidden}, {writer, http.StatusOK}} {
		req := httptest.NewRequest(http.MethodPost, "/nodeapi/clients/identity", strings.NewReader(`{"email":"absent","uuid":"`+masterNodeClientUUID+`","subId":"master-sub"}`))
		req.Header.Set("Content-Type", "application/json")
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("scope check returned %d, want %d: %s", w.Code, tc.code, w.Body.String())
		}
	}
}

func TestNodeMasterRenameKeepsUsageAndDoesNotImportRemoteUsers(t *testing.T) {
	env := newBulkMembershipEnv(t)
	peer, node := newNodeClientPeer(t)
	mirror := seedNodeClientMirror(t, env.admin.Id, node, `{"id":"`+masterNodeClientUUID+`","email":"master-old","subId":"master-sub","enable":false,"totalGB":123456}`)
	syncMembershipAccounts(t)
	traffic := &xray.ClientTraffic{Email: "master-old", InboundId: mirror.Id, Up: 123, Down: 456, AllTime: 789}
	if err := database.GetDB().Create(traffic).Error; err != nil {
		t.Fatal(err)
	}
	msg := bulkMembershipPost(t, env.admin, "/panel/api/inbounds/updateClient/"+masterNodeClientUUID, clientBody(t, mirror.Id, map[string]any{
		"id": masterNodeClientUUID, "email": "master-renamed", "subId": "master-sub", "enable": false, "totalGB": float64(123456),
	}, []int{mirror.Id}, false))
	if success, _ := msg["success"].(bool); !success {
		t.Fatalf("node-hosted rename failed: %v", msg)
	}
	if len(peer.clientEdits) != 1 || peer.clientEdits[0]["id"] != float64(701) || inboundHolds(t, mirror.Id, "master-old") || !inboundHolds(t, mirror.Id, "master-renamed") {
		t.Fatalf("rename did not reach correct remote inbound/mirror: edits=%v", peer.clientEdits)
	}
	var saved xray.ClientTraffic
	if err := database.GetDB().First(&saved, traffic.Id).Error; err != nil || saved.Email != "master-renamed" || saved.Up != 123 || saved.Down != 456 || saved.AllTime != 789 {
		t.Fatalf("rename lost usage: %+v (%v)", saved, err)
	}
	assertNodeOnlyClientNotImported(t, mirror.Id)
}

func TestNodeMasterRegistrationSeparatesUsersAndAlignsExistingIdentity(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(strconv.FormatBool(enabled), func(t *testing.T) {
			env := newBulkMembershipEnv(t)
			seedMembershipInbound(t, env.admin.Id, model.VLESS, 49711, `{"id":"`+masterNodeClientUUID+`","email":"shared","subId":"master-sub","enable":false}`)
			syncMembershipAccounts(t)
			identities := []map[string]string{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/nodeapi/status":
					json.NewEncoder(w).Encode(service.NodeStatus{Version: "test-version", Inbounds: 1})
				case "/nodeapi/inbounds/full":
					json.NewEncoder(w).Encode([]model.Inbound{{Id: 701, UserId: env.admin.Id, Protocol: model.VLESS, Port: 49712, Tag: "registered-node-inbound",
						Settings: `{"clients":[{"email":"shared","id":"different-node-uuid"},{"email":"node-only","id":"private"}]}`}})
				case "/nodeapi/clients/identity":
					var identity map[string]string
					if err := json.NewDecoder(r.Body).Decode(&identity); err != nil {
						t.Error(err)
					}
					identities = append(identities, identity)
					json.NewEncoder(w).Encode(map[string]any{"success": true})
				default:
					t.Errorf("unexpected registration request: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			u, _ := url.Parse(server.URL)
			port, _ := strconv.Atoi(u.Port())
			body, _ := json.Marshal(map[string]any{"name": "registered", "scheme": "http", "address": u.Hostname(), "port": port,
				"token": "test-node-secret", "basePath": "/", "enabled": enabled})
			router := gin.New()
			router.POST("/add", (&NodeController{}).add)
			req := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			var response struct {
				Success bool `json:"success"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || !response.Success {
				t.Fatalf("registration failed (enabled=%v): %v", enabled, err)
			}
			var mirror model.Inbound
			if err := database.GetDB().Where("remote_id = ?", 701).First(&mirror).Error; err != nil {
				t.Fatal(err)
			}
			assertNodeOnlyClientNotImported(t, mirror.Id)
			if inboundHolds(t, mirror.Id, "shared") {
				t.Fatal("identity-only match was attached/imported into master mirror")
			}
			if enabled {
				if len(identities) != 1 || identities[0]["uuid"] != masterNodeClientUUID || identities[0]["subId"] != "master-sub" {
					t.Fatalf("registration did not align master identity: %v", identities)
				}
			} else if len(identities) != 0 {
				t.Fatal("disabled node received identity writes")
			}
		})
	}
}
