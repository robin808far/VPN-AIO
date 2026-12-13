//go:build linux && cgo

package integration

import (
	"context"
	"crypto/sha256"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/daemon"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestNativeClosedSnapshotRestoreStartsFenced(t *testing.T) {
	// Valid key material and loopback management identity come from the existing
	// private process fixture; this test never executes its placeholder artifact.
	exe := filepath.Join(t.TempDir(), "unused")
	if err := os.WriteFile(exe, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	g := processQAGroupFor(t, exe, strings.Repeat("a", 64), contract.RoleController)
	cfg := g.configs[contract.RoleController]
	s, err := store.OpenRuntime(t.Context(), cfg.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.BindIdentity(t.Context(), cfg.NodeID, cfg.Role); err != nil {
		s.Close()
		t.Fatal(err)
	}
	node := contract.Node{ID: processQAID(t), Role: contract.RoleRelay, Name: "preserved inventory", Endpoint: "https://relay.example", TrustRef: "offline-ca", Revision: 1}
	if err := s.CreateNode(t.Context(), node); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if wal, err := os.Stat(filepath.Join(cfg.StateDir, "smartdns.db-wal")); err == nil && wal.Size() != 0 {
		t.Fatal("closed snapshot still depends on nonempty WAL")
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	database, err := os.ReadFile(filepath.Join(cfg.StateDir, "smartdns.db"))
	if err != nil {
		t.Fatal(err)
	}
	before := sha256.Sum256(database)
	restored := t.TempDir()
	for _, name := range []string{"smartdns.db", "owner.lock"} {
		body, err := os.ReadFile(filepath.Join(cfg.StateDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(restored, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	copyBytes, err := os.ReadFile(filepath.Join(restored, "smartdns.db"))
	if err != nil || sha256.Sum256(copyBytes) != before {
		t.Fatalf("snapshot changed during copy: %v", err)
	}
	s, err = store.OpenRuntime(t.Context(), restored)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetNode(t.Context(), node.ID); err != nil || got != node {
		s.Close()
		t.Fatalf("restored inventory: %+v %v", got, err)
	}
	if err := s.FenceForRecovery(t.Context()); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.StateDir = restored
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := daemon.Run(ctx, cfg, "restore-fixture"); err == nil || !strings.Contains(err.Error(), "recovery_disabled") {
		t.Fatalf("restored daemon admitted management before reconciliation: %v", err)
	}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		t.Fatalf("restored daemon left its listener open: %v", err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = store.OpenRuntime(t.Context(), restored)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if disabled, err := s.RecoveryDisabled(t.Context()); err != nil || !disabled {
		t.Fatalf("restore fence did not persist: disabled=%v %v", disabled, err)
	}
	if got, err := s.GetNode(t.Context(), node.ID); err != nil || got != node {
		t.Fatalf("failed startup damaged restored inventory: %+v %v", got, err)
	}
}
