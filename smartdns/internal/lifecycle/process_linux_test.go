//go:build linux

package lifecycle

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

const processQAUnitID = "a8229940-1234-4234-9234-123456789abc"
const processQAUnitPeer = "b8229940-1234-4234-9234-123456789abc"

// This fixture is never executed. Native acceptance builds the real smartdnsd.
func processQAUnitOptions(t *testing.T) (ProcessOptions, Target, config.Bootstrap) {
	t.Helper()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte, mode os.FileMode) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, data, mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	executable := []byte("validation fixture; never execute")
	exe := write("smartdnsd", executable, 0700)
	digest := sha256.Sum256(executable)
	now := time.Now().Add(-time.Minute)
	ca, caKey, err := identity.NewCA(now)
	if err != nil {
		t.Fatal(err)
	}
	caFile := write("ca.pem", ca, 0600)
	issue := func(id string, role contract.Role, prefix string) (string, string) {
		t.Helper()
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := identity.Issue(ca, caKey, identity.Identity{NodeID: id, Role: role}, pub, now, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return write(prefix+".pem", cert, 0600), write(prefix+".key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600)
	}
	certFile, keyFile := issue(processQAUnitID, contract.RoleRelay, "server")
	clientCert, clientKey := issue(processQAUnitPeer, contract.RoleController, "client")
	stateDir := filepath.Join(root, "state")
	if err := os.Mkdir(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := config.Bootstrap{SchemaVersion: 1, NodeID: processQAUnitID, Role: contract.RoleRelay, StateDir: stateDir, Listen: "127.0.0.1:19443", CertFile: certFile, KeyFile: keyFile, CAFile: caFile, AllowedPeers: []string{processQAUnitPeer}}
	body, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap := write("bootstrap.json", body, 0600)
	target := Target{ID: cfg.NodeID, Role: cfg.Role, Owned: true, Local: true}
	return ProcessOptions{ScopeRoot: root, Executable: exe, ExecutableSHA256: hex.EncodeToString(digest[:]), Targets: map[string]ProcessTarget{target.ID: {Target: target, BootstrapFile: bootstrap}}, HealthCredentials: ProcessCredentials{CertFile: clientCert, KeyFile: clientKey, CAFile: caFile}}, target, cfg
}

func processQAUnitRewrite(t *testing.T, options ProcessOptions, cfg config.Bootstrap) {
	t.Helper()
	body, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(options.Targets[processQAUnitID].BootstrapFile, body, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestProcessManagerValidatesOwnedTargetsBeforeEffects(t *testing.T) {
	options, target, cfg := processQAUnitOptions(t)
	m, err := NewProcessManager(options)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	var _ Manager = m
	for _, action := range []Action{Install, Update, Uninstall, Action("--help"), Action("start;touch forbidden")} {
		if m.Validate(target, action) == nil || m.Execute(context.Background(), target, action) == nil {
			t.Errorf("unsupported action accepted: %q", action)
		}
	}
	for _, bad := range []Target{
		{ID: target.ID, Role: target.Role, Owned: false, Local: true},
		{ID: target.ID, Role: target.Role, Owned: true, Local: false},
		{ID: target.ID, Role: contract.RoleExit, Owned: true, Local: true},
		{ID: processQAUnitPeer, Role: target.Role, Owned: true, Local: true},
	} {
		if m.Validate(bad, Start) == nil || m.Execute(context.Background(), bad, Start) == nil {
			t.Errorf("foreign target accepted: %+v", bad)
		}
	}
	delete(options.Targets, target.ID)
	if err := m.Validate(target, Start); err != nil {
		t.Fatalf("caller mutated manager inventory: %v", err)
	}
	entries, err := os.ReadDir(cfg.StateDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("validation/unsupported actions produced effects: %v %v", entries, err)
	}
	if state, err := m.Observe(context.Background(), target); err != nil || state != "stopped" {
		t.Fatalf("unstarted target: %s %v", state, err)
	}
	if err := m.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.Validate(target, Start) == nil || m.Validate(target, Restart) == nil {
		t.Fatal("shutdown accepted a new start")
	}
	if err := m.Execute(context.Background(), target, Stop); err != nil {
		t.Fatalf("idempotent stop after shutdown: %v", err)
	}
}

func TestProcessManagerRejectsUnsafeConstruction(t *testing.T) {
	cases := map[string]func(*testing.T, *ProcessOptions, *config.Bootstrap){
		"relative scope": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { o.ScopeRoot = "." },
		"public scope": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) {
			if err := os.Chmod(o.ScopeRoot, 0755); err != nil {
				t.Fatal(err)
			}
		},
		"relative executable": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { o.Executable = "smartdnsd" },
		"wrong pin": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) {
			o.ExecutableSHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
		},
		"missing pin":       func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { o.ExecutableSHA256 = "" },
		"no targets":        func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { o.Targets = nil },
		"identity mismatch": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { b.NodeID = processQAUnitPeer },
		"role mismatch":     func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { b.Role = contract.RoleExit },
		"public listener":   func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { b.Listen = "0.0.0.0:19443" },
		"state escape":      func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { b.StateDir = filepath.Dir(o.ScopeRoot) },
		"trust escape": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) {
			b.CAFile = filepath.Join(filepath.Dir(o.ScopeRoot), "outside.pem")
		},
		"public key": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) {
			if err := os.Chmod(b.KeyFile, 0644); err != nil {
				t.Fatal(err)
			}
		},
		"symlink state": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) {
			link := filepath.Join(o.ScopeRoot, "linked-state")
			if err := os.Symlink(b.StateDir, link); err != nil {
				t.Fatal(err)
			}
			b.StateDir = link
		},
		"symlink executable": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) {
			link := filepath.Join(o.ScopeRoot, "linked-executable")
			if err := os.Symlink(o.Executable, link); err != nil {
				t.Fatal(err)
			}
			o.Executable = link
		},
		"symlink bootstrap": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) {
			pt := o.Targets[processQAUnitID]
			link := filepath.Join(o.ScopeRoot, "linked-bootstrap")
			if err := os.Symlink(pt.BootstrapFile, link); err != nil {
				t.Fatal(err)
			}
			pt.BootstrapFile = link
			o.Targets[processQAUnitID] = pt
		},
		"missing health identity": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { o.HealthCredentials = ProcessCredentials{} },
		"health peer not allowed": func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { b.AllowedPeers = []string{processQAUnitID} },
		"unbounded timeout":       func(t *testing.T, o *ProcessOptions, b *config.Bootstrap) { o.StopTimeout = time.Hour },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			o, _, cfg := processQAUnitOptions(t)
			mutate(t, &o, &cfg)
			if pt, ok := o.Targets[processQAUnitID]; ok && name != "symlink bootstrap" {
				body, err := json.Marshal(cfg)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(pt.BootstrapFile, body, 0600); err != nil {
					t.Fatal(err)
				}
			}
			m, err := NewProcessManager(o)
			if err == nil {
				m.Shutdown(context.Background())
				t.Fatal("unsafe construction accepted")
			}
		})
	}
}

func TestProcessManagerScopeHasOneOwnerUntilShutdown(t *testing.T) {
	o, target, _ := processQAUnitOptions(t)
	first, err := NewProcessManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Shutdown(context.Background())
	if second, err := NewProcessManager(o); err == nil {
		second.Shutdown(context.Background())
		t.Fatal("two managers acquired the same process scope")
	}
	if err := first.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	second, err := NewProcessManager(o)
	if err != nil {
		t.Fatalf("scope not released after Wait/drain: %v", err)
	}
	defer second.Shutdown(context.Background())
	if err := second.Validate(target, Start); err != nil {
		t.Fatal(err)
	}
}

func TestProcessManagerRevalidatesBeforeEveryStart(t *testing.T) {
	cases := map[string]func(*testing.T, ProcessOptions, config.Bootstrap){
		"changed executable": func(t *testing.T, o ProcessOptions, b config.Bootstrap) {
			if err := os.WriteFile(o.Executable, []byte("replaced executable"), 0700); err != nil {
				t.Fatal(err)
			}
		},
		"changed bootstrap": func(t *testing.T, o ProcessOptions, b config.Bootstrap) {
			b.Listen = "127.0.0.1:19444"
			processQAUnitRewrite(t, o, b)
		},
		"removed health key": func(t *testing.T, o ProcessOptions, b config.Bootstrap) {
			if err := os.Remove(o.HealthCredentials.KeyFile); err != nil {
				t.Fatal(err)
			}
		},
		"symlink database": func(t *testing.T, o ProcessOptions, b config.Bootstrap) {
			if err := os.Symlink(b.CertFile, filepath.Join(b.StateDir, "smartdns.db")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			o, target, cfg := processQAUnitOptions(t)
			m, err := NewProcessManager(o)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Shutdown(context.Background())
			mutate(t, o, cfg)
			if m.Validate(target, Start) == nil || m.Execute(context.Background(), target, Start) == nil {
				t.Fatal("changed launch inputs accepted")
			}
			if state, err := m.Observe(context.Background(), target); err != nil || state != "stopped" {
				t.Fatalf("invalid launch produced a child: %s %v", state, err)
			}
			if err := m.Execute(context.Background(), target, Stop); err != nil {
				t.Fatalf("tampered launch input prevented cleanup: %v", err)
			}
		})
	}
}
