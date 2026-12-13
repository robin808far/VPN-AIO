package lifecycle

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func hostInventoryFixture(t *testing.T) HostInventory {
	t.Helper()
	root := t.TempDir()
	return HostInventory{Format: 1, ScopeRoot: root, JournalDir: filepath.Join(root, "journal"),
		Executable: filepath.Join(root, "smartdnsd"), ExecutableSHA256: strings.Repeat("a", 64),
		Credentials: HostCredentials{CertFile: filepath.Join(root, "client.pem"), KeyFile: filepath.Join(root, "client.key"), CAFile: filepath.Join(root, "ca.pem")},
		Targets:     []HostTarget{{ID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleRelay, BootstrapFile: filepath.Join(root, "relay.json")}}}
}

func TestHostInventoryStrictBoundedContract(t *testing.T) {
	good := hostInventoryFixture(t)
	body, _ := json.Marshal(good)
	if _, err := DecodeHostInventory(bytes.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*HostInventory){
		"version":         func(i *HostInventory) { i.Format = 2 },
		"pin":             func(i *HostInventory) { i.ExecutableSHA256 = "missing" },
		"relative":        func(i *HostInventory) { i.ScopeRoot = "." },
		"journal outside": func(i *HostInventory) { i.JournalDir = filepath.Dir(i.ScopeRoot) },
		"bootstrap outside": func(i *HostInventory) {
			i.Targets[0].BootstrapFile = filepath.Join(filepath.Dir(i.ScopeRoot), "foreign.json")
		},
		"invalid identity": func(i *HostInventory) { i.Targets[0].ID = "123" },
		"invalid role":     func(i *HostInventory) { i.Targets[0].Role = "vpn" },
		"duplicate":        func(i *HostInventory) { i.Targets = append(i.Targets, i.Targets[0]) },
		"no targets":       func(i *HostInventory) { i.Targets = nil },
		"timeout":          func(i *HostInventory) { i.StopTimeoutMS = 11000 },
		"negative timeout": func(i *HostInventory) { i.StartTimeoutMS = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			i := hostInventoryFixture(t)
			mutate(&i)
			b, _ := json.Marshal(i)
			if _, err := DecodeHostInventory(bytes.NewReader(b)); err == nil {
				t.Fatal("unsafe host inventory accepted")
			}
		})
	}
	for _, b := range [][]byte{
		[]byte(`{"format":1,"format":1}`),
		bytes.Replace(body, []byte(`"format"`), []byte(`"Format"`), 1),
		bytes.Replace(body, []byte(`"format":1`), []byte(`"format":1,"pid":123`), 1),
		append(body, []byte(`{}`)...), []byte(strings.Repeat(" ", 65537)),
	} {
		if _, err := DecodeHostInventory(bytes.NewReader(b)); err == nil {
			t.Fatal("noncanonical or oversized host inventory accepted")
		}
	}
}
