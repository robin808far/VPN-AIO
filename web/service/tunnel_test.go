package service

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v2/database"
)

func initTunnelTestDB(t *testing.T) {
	t.Helper()
	if err := database.InitDB(filepath.Join(t.TempDir(), "tunnel.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })
}

func TestTunnelContractKeepsOnePrimaryAndPromotesFallback(t *testing.T) {
	initTunnelTestDB(t)
	svc := &TunnelService{}

	group, err := svc.CreateGroup(TunnelGroupInput{Name: "abroad-1", Role: TunnelRoleFullPanel, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.CreatePath(TunnelPathInput{
		GroupId: group.Id, Name: "primary", Kind: TunnelKindL3,
		Protocol: "GRE", Direction: TunnelDirectionDirect, Carrier: "IP",
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !first.Primary {
		t.Fatal("the first path must become primary automatically")
	}
	second, err := svc.CreatePath(TunnelPathInput{
		GroupId: group.Id, Name: "standby", Kind: TunnelKindL3,
		Protocol: "GRE", Direction: TunnelDirectionReverse, Carrier: "UDP",
		Enabled: true, Primary: true, BackupOrder: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !second.Primary {
		t.Fatal("the explicitly selected path must become primary")
	}
	loaded, err := svc.GetGroup(group.Id)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Paths[0].Primary == loaded.Paths[1].Primary {
		t.Fatalf("expected exactly one primary path: %+v", loaded.Paths)
	}
	if loaded.Paths[0].Revision != 2 {
		t.Fatalf("demoted path revision = %d, want 2", loaded.Paths[0].Revision)
	}

	if err := svc.DeletePath(second.Id); err != nil {
		t.Fatal(err)
	}
	loaded, err = svc.GetGroup(group.Id)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Paths) != 1 || !loaded.Paths[0].Primary {
		t.Fatalf("deleting primary should leave/promote one primary: %+v", loaded.Paths)
	}
}

func TestTunnelPathUpdateRequiresCurrentRevision(t *testing.T) {
	initTunnelTestDB(t)
	svc := &TunnelService{}
	group, err := svc.CreateGroup(TunnelGroupInput{Name: "revision-group", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	path, err := svc.CreatePath(TunnelPathInput{
		GroupId: group.Id, Name: "primary", Kind: TunnelKindL3,
		Protocol: "GRE", Direction: TunnelDirectionDirect, Carrier: "IP", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	in := TunnelPathInput{
		GroupId: group.Id, Name: "primary", Kind: TunnelKindL3,
		Protocol: "GRE", Direction: TunnelDirectionDirect, Carrier: "IP",
		Revision: path.Revision + 1, Enabled: true, Primary: true,
	}
	if _, err := svc.UpdatePath(path.Id, in); err == nil || !strings.Contains(err.Error(), "stale tunnel path revision") {
		t.Fatalf("stale path update error = %v", err)
	}
	in.Revision = path.Revision
	updated, err := svc.UpdatePath(path.Id, in)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != path.Revision+1 {
		t.Fatalf("updated path revision = %d, want %d", updated.Revision, path.Revision+1)
	}
}

func TestTunnelContractRejectsInvalidMappingAndSeparatesKinds(t *testing.T) {
	initTunnelTestDB(t)
	svc := &TunnelService{}
	group, err := svc.CreateGroup(TunnelGroupInput{Name: "group", Role: TunnelRoleTunnelOnly, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	l3, err := svc.CreatePath(TunnelPathInput{
		GroupId: group.Id, Name: "routed", Kind: TunnelKindL3,
		Protocol: "VXLAN", Direction: TunnelDirectionDirect, Carrier: "UDP", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMapping(TunnelPortMappingInput{PathId: l3.Id, Protocol: TunnelPortTCP, ListenPort: 8080, TargetAddress: "10.0.0.2", TargetPort: 80, Enabled: true}); err == nil || !strings.Contains(err.Error(), "only valid on port-forward") {
		t.Fatalf("mapping on L3 path was accepted: %v", err)
	}
	port, err := svc.CreatePath(TunnelPathInput{
		GroupId: group.Id, Name: "forward", Kind: TunnelKindPortForward,
		Protocol: "TCP/TLS", Direction: TunnelDirectionReverse, Carrier: "TCP", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMapping(TunnelPortMappingInput{PathId: port.Id, Protocol: TunnelPortTCP, ListenPort: 0, TargetAddress: "10.0.0.2", TargetPort: 80, Enabled: true}); err == nil {
		t.Fatal("port zero was accepted")
	}
	if _, err := svc.CreateMapping(TunnelPortMappingInput{PathId: port.Id, Protocol: TunnelPortTCP, ListenPort: 8080, TargetAddress: "10.0.0.2", TargetPort: 80, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMapping(TunnelPortMappingInput{PathId: port.Id, Protocol: TunnelPortTCP, ListenAddress: "127.0.0.1", ListenPort: 8080, TargetAddress: "10.0.0.3", TargetPort: 80, Enabled: true}); err != nil {
		t.Fatalf("same port on a distinct listen address was rejected: %v", err)
	}
	if _, err := svc.CreateMapping(TunnelPortMappingInput{PathId: port.Id, Protocol: TunnelPortTCP, ListenPort: 8080, TargetAddress: "10.0.0.4", TargetPort: 80, Enabled: true}); err == nil {
		t.Fatal("duplicate listen endpoint was accepted")
	}
	if _, err := svc.CreateMapping(TunnelPortMappingInput{PathId: port.Id, Protocol: TunnelPortTCP, ListenPort: 8081, TargetAddress: "http://example.com", TargetPort: 80, Enabled: true}); err == nil {
		t.Fatal("URL was accepted as a target host")
	}
	if _, err := svc.UpdatePath(port.Id, TunnelPathInput{
		GroupId: group.Id, Name: "forward", Kind: TunnelKindL2, Protocol: "TCP/TLS",
		Direction: TunnelDirectionReverse, Carrier: "TCP", Revision: port.Revision,
		Enabled: true, Primary: port.Primary,
	}); err == nil || !strings.Contains(err.Error(), "cannot change kind") {
		t.Fatalf("path with mappings changed kind: %v", err)
	}

	encoded, err := json.Marshal(port)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "engine") || strings.Contains(string(encoded), "repository") {
		t.Fatalf("internal engine identity leaked through public JSON: %s", encoded)
	}
}

func TestTunnelGroupValidatesAndNormalizesPeerEndpoint(t *testing.T) {
	for _, tc := range []struct {
		address string
		valid   bool
	}{
		{"2001:db8::1", true},
		{"[2001:db8::1]", true},
		{"[[2001:db8::1]", false},
		{"peer.example.net", true},
		{"https://peer.example.net:443", false},
		{"peer.example.net:443", false},
		{"bad host", false},
	} {
		got, err := normalizeTunnelGroupInput(TunnelGroupInput{Name: "peer", PeerAddress: tc.address, PeerPort: 443})
		if (err == nil) != tc.valid {
			t.Errorf("normalize peer %q error = %v, valid=%v", tc.address, err, tc.valid)
		}
		if err == nil && strings.Contains(got.PeerAddress, "[") {
			t.Errorf("peer IP was not normalized: %q", got.PeerAddress)
		}
	}
	if _, err := normalizeTunnelGroupInput(TunnelGroupInput{Name: "peer", PeerPort: 65536}); err == nil {
		t.Fatal("out-of-range peer port was accepted")
	}
	mapping, err := normalizeTunnelMappingInput(TunnelPortMappingInput{
		PathId: 1, Protocol: TunnelPortTCP, ListenAddress: "[::1]", ListenPort: 8080,
		TargetAddress: "2001:db8::2", TargetPort: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if mapping.ListenAddress != "::1" || mapping.TargetAddress != "2001:db8::2" {
		t.Fatalf("IP literals were not normalized: %+v", mapping)
	}
}

func TestTunnelGroupDeleteRemovesOnlyContractRows(t *testing.T) {
	initTunnelTestDB(t)
	svc := &TunnelService{}
	group, err := svc.CreateGroup(TunnelGroupInput{Name: "delete-me", Role: TunnelRoleUnspecified, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	path, err := svc.CreatePath(TunnelPathInput{GroupId: group.Id, Name: "forward", Kind: TunnelKindPortForward, Protocol: "TCP", Direction: TunnelDirectionDirect, Carrier: "TCP", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMapping(TunnelPortMappingInput{PathId: path.Id, Protocol: TunnelPortUDP, ListenPort: 5353, TargetAddress: "127.0.0.1", TargetPort: 5353, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteGroup(group.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetGroup(group.Id); err != ErrTunnelGroupNotFound {
		t.Fatalf("deleted group lookup = %v, want ErrTunnelGroupNotFound", err)
	}
}

func TestTunnelMutationsRejectMissingIdsBeforeDatabaseAccess(t *testing.T) {
	svc := &TunnelService{}
	if _, err := svc.UpdateGroup(0, TunnelGroupInput{Name: "group"}); err != ErrTunnelGroupNotFound {
		t.Errorf("zero group update = %v, want ErrTunnelGroupNotFound", err)
	}
	if err := svc.DeleteGroup(0); err != ErrTunnelGroupNotFound {
		t.Errorf("zero group delete = %v, want ErrTunnelGroupNotFound", err)
	}
	if _, err := svc.UpdatePath(0, TunnelPathInput{}); err != ErrTunnelPathNotFound {
		t.Errorf("zero path update = %v, want ErrTunnelPathNotFound", err)
	}
	if err := svc.DeletePath(0); err != ErrTunnelPathNotFound {
		t.Errorf("zero path delete = %v, want ErrTunnelPathNotFound", err)
	}
	if _, err := svc.UpdateMapping(0, TunnelPortMappingInput{}); err != ErrTunnelMappingNotFound {
		t.Errorf("zero mapping update = %v, want ErrTunnelMappingNotFound", err)
	}
	if err := svc.DeleteMapping(0); err != ErrTunnelMappingNotFound {
		t.Errorf("zero mapping delete = %v, want ErrTunnelMappingNotFound", err)
	}
}
