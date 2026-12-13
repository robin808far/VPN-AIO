package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestBootstrapSchemaAndRoleValidation(t *testing.T) {
	base := Bootstrap{SchemaVersion: 1, NodeID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleController, StateDir: t.TempDir(), Listen: "127.0.0.1:9443", CertFile: filepath.Join(t.TempDir(), "node.crt"), KeyFile: filepath.Join(t.TempDir(), "node.key"), CAFile: filepath.Join(t.TempDir(), "ca.crt"), AllowedPeers: []string{"b8229940-1234-4234-9234-123456789abc"}}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mut := range []func(*Bootstrap){func(b *Bootstrap) { b.SchemaVersion = 2 }, func(b *Bootstrap) { b.Role = "vpn" }, func(b *Bootstrap) { b.Listen = "0.0.0.0:53" }, func(b *Bootstrap) { b.StateDir = "../state" }, func(b *Bootstrap) { b.AllowedPeers = nil }, func(b *Bootstrap) { b.NodeID = "unknown" }} {
		b := base
		mut(&b)
		if b.Validate() == nil {
			t.Fatalf("invalid bootstrap admitted: %+v", b)
		}
	}
}

func TestLoadRejectsUnknownAndDuplicateJSON(t *testing.T) {
	for _, raw := range []string{`{"schemaVersion":1,"secret":"bad"}`, `{"schemaVersion":1,"schemaVersion":2}`} {
		if _, err := Decode(strings.NewReader(raw)); err == nil {
			t.Fatal("invalid config admitted")
		}
	}
}
