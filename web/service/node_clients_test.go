package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/xray"
)

const nodeSyncUUID = "3016c48a-5a31-4a26-975a-9c4f606e5f38"
const nodeOtherUUID = "7025459f-0413-4618-afdc-375eb2ec7c98"

func nodeSyncInbound(t *testing.T, port int, settings string) *model.Inbound {
	t.Helper()
	inbound := &model.Inbound{UserId: 1, Protocol: model.VLESS, Port: port,
		Tag: "inbound-" + strconv.Itoa(port), Settings: settings,
		StreamSettings: `{"network":"tcp","security":"none"}`, Sniffing: `{}`}
	if err := database.GetDB().Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	return inbound
}

func nodeSyncEntries(t *testing.T, id int) []map[string]any {
	t.Helper()
	inbound, err := (&InboundService{}).GetInbound(id)
	if err != nil {
		t.Fatal(err)
	}
	entries, ok := parseSettingsClients(inbound.Settings)
	if !ok {
		t.Fatal("invalid stored settings")
	}
	return entries
}

func TestNodeAdoptionKeepsDefinitionsButNotIndependentUsers(t *testing.T) {
	newNodeTestDB(t)
	nodeSyncInbound(t, 49801, `{"clients":[]}`)
	nestedID := 8
	remote := []*model.Inbound{
		{Id: 71, Protocol: model.VLESS, Port: 49801, Tag: "inbound-49801", Settings: `{"decryption":"none","clients":[{"email":"node-only","id":"` + nodeOtherUUID + `"}]}`},
		{Id: 72, Protocol: model.Trojan, Core: "singbox", Port: 49802, Tag: "inbound-49802", Settings: `{"type":"trojan","users":[{"name":"private","password":"independent"}],"tls":{"enabled":true}}`},
		{Id: 73, Protocol: model.VLESS, NodeID: &nestedID, Tag: "nested", Settings: `{"clients":[]}`},
		{Id: 74, Protocol: model.L2TP, Tag: "vpn", Settings: `{"clients":[]}`},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/nodeapi/inbounds/full" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode(remote)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	node := &model.Node{Id: 91, Name: "node", Address: u.Hostname(), Port: port, Token: "test", Enabled: true}
	s := &NodeService{}
	if err := s.adoptRemoteInbounds(node); err != nil {
		t.Fatal(err)
	}
	if err := s.adoptRemoteInbounds(node); err != nil {
		t.Fatal("repeat adoption:", err)
	}
	var mirrors []*model.Inbound
	if err := database.GetDB().Where("node_id = ?", node.Id).Order("remote_id").Find(&mirrors).Error; err != nil {
		t.Fatal(err)
	}
	if len(mirrors) != 2 || mirrors[0].Tag != "node91-inbound-49801" || *mirrors[0].RemoteId != 71 {
		t.Fatalf("wrong adoption/mapping: %+v", mirrors)
	}
	for _, inbound := range mirrors {
		if entries, ok := parseSettingsClients(inbound.Settings); !ok || len(entries) != 0 {
			t.Fatalf("node users imported: %s", inbound.Settings)
		}
	}
	if !strings.Contains(mirrors[0].Settings, `"decryption":"none"`) || !strings.Contains(mirrors[1].Settings, `"enabled":true`) {
		t.Fatal("inbound settings were lost")
	}
	var accounts int64
	database.GetDB().Model(&model.Account{}).Count(&accounts)
	if accounts != 0 {
		t.Fatalf("adoption imported %d accounts", accounts)
	}
}

func TestNodeMirrorWritesOnlyPostedClientAndPreservesNativeShape(t *testing.T) {
	for _, core := range []string{"xray", "singbox"} {
		t.Run(core, func(t *testing.T) {
			newNodeTestDB(t)
			settings := `{"clients":[],"decryption":"none"}`
			if core == "singbox" {
				settings = `{"type":"vless","users":[],"listen":"::"}`
			}
			inbound := nodeSyncInbound(t, 49811, settings)
			nodeID, remoteID := 55, 701
			database.GetDB().Model(inbound).Updates(map[string]any{"node_id": nodeID, "remote_id": remoteID, "core": core})
			payload := &model.Inbound{Id: inbound.Id, Settings: `{"clients":[{"email":"master-user","id":"` + nodeSyncUUID + `","subId":"master-sub","totalGB":1234,"enable":false}]}`}
			s := &InboundService{}
			if err := s.WriteNodeClientMirror(payload, ""); err != nil {
				t.Fatal(err)
			}
			if err := s.WriteNodeClientMirror(payload, nodeSyncUUID); err != nil {
				t.Fatal("repeat mirror write:", err)
			}
			if err := (&AccountService{}).SyncInboundAccounts(database.GetDB(), inbound.Id); err != nil {
				t.Fatal(err)
			}
			entries := nodeSyncEntries(t, inbound.Id)
			if len(entries) != 1 || stringValue(entries[0]["id"]) != nodeSyncUUID {
				t.Fatalf("wrong mirror entries: %v", entries)
			}
			account, err := (&AccountService{}).GetAccountByEmail("master-user")
			if err != nil || account == nil || account.SubID != "master-sub" || account.TotalGB != 1234 {
				t.Fatalf("lost master identity/policy: %+v (%v)", account, err)
			}
			if err := s.DeleteNodeClientMirror(inbound.Id, "master-user"); err != nil {
				t.Fatal(err)
			}
			if len(nodeSyncEntries(t, inbound.Id)) != 0 {
				t.Fatal("client not removed from mirror")
			}
		})
	}
}

func TestNodeClientUpsertPreservesIndependentUserAndIsRepeatable(t *testing.T) {
	newNodeTestDB(t)
	inbound := nodeSyncInbound(t, 49821, `{"decryption":"none","clients":[{"id":"`+nodeOtherUUID+`","email":"node-only","enable":false,"subId":"private-sub","comment":"keep"}]}`)
	before := cloneStringMap(nodeSyncEntries(t, inbound.Id)[0])
	payload := &model.Inbound{Id: inbound.Id, Settings: `{"clients":[{"email":"master-user","id":"` + nodeSyncUUID + `","subId":"master-sub","enable":false,"totalGB":1000}]}`}
	s := &InboundService{}
	for range 2 {
		if _, err := s.UpsertNodeClients(payload); err != nil {
			t.Fatal(err)
		}
	}
	entries := nodeSyncEntries(t, inbound.Id)
	if len(entries) != 2 || !reflect.DeepEqual(before, entries[0]) || stringValue(entries[1]["id"]) != nodeSyncUUID || entries[1]["totalGB"] != float64(1000) {
		t.Fatalf("node clients were replaced/duplicated: %v", entries)
	}
}

func TestNodeClientAttachesExistingEmailToExactInbound(t *testing.T) {
	newNodeTestDB(t)
	other := nodeSyncInbound(t, 49831, `{"clients":[{"id":"`+nodeOtherUUID+`","email":"shared","enable":false,"subId":"node-sub","comment":"keep on other"}]}`)
	target := nodeSyncInbound(t, 49832, `{"clients":[]}`)
	payload := &model.Inbound{Id: target.Id, Settings: `{"clients":[{"id":"` + nodeSyncUUID + `","email":"shared","enable":false,"subId":"master-sub"}]}`}
	if _, err := (&InboundService{}).UpsertNodeClients(payload); err != nil {
		t.Fatal(err)
	}
	if entries := nodeSyncEntries(t, target.Id); len(entries) != 1 || stringValue(entries[0]["id"]) != nodeSyncUUID {
		t.Fatalf("client not attached to exact target: %v", entries)
	}
	if entries := nodeSyncEntries(t, other.Id); len(entries) != 1 || stringValue(entries[0]["comment"]) != "keep on other" {
		t.Fatalf("other inbound was replaced: %v", entries)
	}
}

func TestNodeIdentityMatchesActualRemoteUserAndChangesOnlyIdentity(t *testing.T) {
	newNodeTestDB(t)
	inbound := nodeSyncInbound(t, 49841, `{"clients":[{"id":"`+nodeOtherUUID+`","email":"SHARED","enable":false,"subId":"node-sub","totalGB":12345,"comment":"node-owned"},{"id":"private-id","email":"node-only","enable":false,"subId":"private-sub"}]}`)
	before := nodeSyncEntries(t, inbound.Id)
	if _, err := (&InboundService{}).SyncNodeClientIdentity(" shared ", nodeSyncUUID, "master-sub"); err != nil {
		t.Fatal(err)
	}
	after := nodeSyncEntries(t, inbound.Id)
	if stringValue(after[0]["id"]) != nodeSyncUUID || stringValue(after[0]["subId"]) != "master-sub" || after[0]["totalGB"] != before[0]["totalGB"] || after[0]["comment"] != before[0]["comment"] {
		t.Fatalf("identity/policy mismatch: %v", after)
	}
	if !reflect.DeepEqual(before[1], after[1]) {
		t.Fatal("unmatched user changed")
	}
	if _, err := (&InboundService{}).SyncNodeClientIdentity("absent", nodeSyncUUID, "master-sub"); err != nil {
		t.Fatal(err)
	}
	if got := nodeSyncEntries(t, inbound.Id); !reflect.DeepEqual(after, got) {
		t.Fatal("identity sync created or changed an unmatched user")
	}
}

func TestNodeSingboxUpsertAndIdentityRetainPolicyAndIndependentUsers(t *testing.T) {
	singboxAuditSetup(t)
	s := &InboundService{}
	inbound := singboxAuditInbound(t)
	saved, _, err := s.AddInbound(inbound)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = procMgr.Stop(singboxProcName(saved.Id)) })
	before := nodeSyncEntries(t, saved.Id)
	payload := &model.Inbound{Id: saved.Id, Settings: `{"clients":[{"email":"master-native","id":"` + nodeSyncUUID + `","subId":"master-sub","enable":true,"totalGB":12345,"comment":"master-policy","streamLimit":3}]}`}
	for range 2 {
		if _, err := s.UpsertNodeClients(payload); err != nil {
			t.Fatal(err)
		}
	}
	if entries := nodeSyncEntries(t, saved.Id); len(entries) != 2 || !reflect.DeepEqual(before[0], entries[0]) {
		t.Fatalf("native users replaced or duplicated: %v", entries)
	}
	newUUID := "5498f7ee-d777-474c-bfe6-d4f5626c6cdc"
	if _, err := s.SyncNodeClientIdentity("master-native", newUUID, "changed-sub"); err != nil {
		t.Fatal(err)
	}
	account, err := (&AccountService{}).GetAccountByEmail("master-native")
	if err != nil || account == nil || account.UUID != newUUID || account.SubID != "changed-sub" || account.TotalGB != 12345 || account.Comment != "master-policy" || account.StreamLimit != 3 {
		t.Fatalf("native identity sync lost policy: %+v (%v)", account, err)
	}
	current, _ := s.GetInbound(saved.Id)
	settings, err := NodeClientSettingsForSync(current)
	if err != nil || !strings.Contains(settings, `"subId":"changed-sub"`) || !strings.Contains(settings, `"totalGB":12345`) || strings.Contains(settings, singboxRawUserKey) {
		t.Fatalf("native sync payload lost metadata: %s (%v)", settings, err)
	}
}

func TestNodeInboundEditKeepsIndependentUsersAndFiltersMasterResponse(t *testing.T) {
	for _, core := range []string{"xray", "singbox"} {
		t.Run(core, func(t *testing.T) {
			stored := &model.Inbound{Core: core, Protocol: model.VLESS,
				Settings: `{"decryption":"none","clients":[{"email":"private","id":"node-private"},{"email":"managed","id":"old"}]}`}
			posted := *stored
			posted.Settings = `{"decryption":"none","clients":[{"email":"managed","id":"` + nodeSyncUUID + `"}]}`
			if core == "singbox" {
				stored.Settings = `{"type":"vless","listen":"::","users":[{"name":"private","uuid":"node-private"},{"name":"managed","uuid":"old"}]}`
				posted.Settings = `{"type":"vless","listen":"127.0.0.1","users":[{"name":"managed","uuid":"` + nodeSyncUUID + `"}]}`
			}
			merged, err := MergeNodeInboundUpdate(stored, &posted)
			if err != nil || !strings.Contains(merged, "node-private") || !strings.Contains(merged, nodeSyncUUID) || strings.Contains(merged, `"old"`) {
				t.Fatalf("inbound edit removed independent user or lost update: %s (%v)", merged, err)
			}
			filtered, err := FilterNodeInboundClients(merged, posted.Settings)
			if err != nil || strings.Contains(filtered, "node-private") || !strings.Contains(filtered, nodeSyncUUID) {
				t.Fatalf("node-only user leaked into master response: %s (%v)", filtered, err)
			}
		})
	}
}

func TestNodeClientUpsertPrevalidatesBatchAndRejectsNestedTarget(t *testing.T) {
	newNodeTestDB(t)
	inbound := nodeSyncInbound(t, 49851, `{"clients":[]}`)
	payload := &model.Inbound{Id: inbound.Id, Settings: `{"clients":[{"id":"` + nodeSyncUUID + `","email":"valid","enable":false},{"id":"","email":"bad","enable":false}]}`}
	if _, err := (&InboundService{}).UpsertNodeClients(payload); err == nil {
		t.Fatal("invalid batch was accepted")
	}
	if len(nodeSyncEntries(t, inbound.Id)) != 0 {
		t.Fatal("invalid batch was partially written")
	}
	nodeID := 1
	database.GetDB().Model(inbound).Update("node_id", nodeID)
	if _, err := (&InboundService{}).UpsertNodeClients(&model.Inbound{Id: inbound.Id, Settings: `{"clients":[]}`}); err == nil {
		t.Fatal("nested node target was accepted")
	}
}

func TestNodeMirrorNativeRenameKeepsAccountAndTrafficIdentity(t *testing.T) {
	newNodeTestDB(t)
	inbound := nodeSyncInbound(t, 49861, `{"type":"vless","users":[{"name":"native-old","uuid":"`+nodeSyncUUID+`"}]}`)
	if err := database.GetDB().Model(inbound).Updates(map[string]any{"node_id": 55, "remote_id": 701, "core": "singbox"}).Error; err != nil {
		t.Fatal(err)
	}
	accounts := &AccountService{}
	if err := accounts.SyncInboundAccounts(database.GetDB(), inbound.Id); err != nil {
		t.Fatal(err)
	}
	account, err := accounts.GetAccountByEmail("native-old")
	if err != nil || account == nil {
		t.Fatal("old native account missing")
	}
	accountID := account.Id
	if err := database.GetDB().Model(&xray.ClientTraffic{}).Where("email = ?", "native-old").Updates(map[string]any{"up": 123, "down": 456, "all_time": 789}).Error; err != nil {
		t.Fatal(err)
	}
	payload := &model.Inbound{Id: inbound.Id, Settings: `{"clients":[{"email":"native-new","id":"` + nodeSyncUUID + `","enable":true,"subId":"master-sub","totalGB":12345}]}`}
	if err := (&InboundService{}).WriteNodeClientMirror(payload, nodeSyncUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.RenameAccount("native-old", "native-new"); err != nil {
		t.Fatal(err)
	}
	if err := accounts.SyncInboundAccounts(database.GetDB(), inbound.Id); err != nil {
		t.Fatal(err)
	}
	account, err = accounts.GetAccountByEmail("native-new")
	if err != nil || account == nil || account.Id != accountID || account.SubID != "master-sub" || account.TotalGB != 12345 {
		t.Fatalf("native rename duplicated account/lost policy: %+v (%v)", account, err)
	}
	var traffic xray.ClientTraffic
	if err := database.GetDB().Where("email = ?", "native-new").First(&traffic).Error; err != nil || traffic.Up != 123 || traffic.Down != 456 || traffic.AllTime != 789 {
		t.Fatalf("native rename lost usage: %+v (%v)", traffic, err)
	}
}
