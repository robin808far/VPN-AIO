//go:build linux && cgo

package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestNativeArtifactProcessRoundTrip(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	goTool := filepath.Join(runtime.GOROOT(), "bin", "go")
	buildDir := t.TempDir()
	binaries, digests := map[string]string{}, map[string]string{}
	for _, version := range []string{"fixture-v1", "fixture-v2"} {
		path := filepath.Join(buildDir, version)
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		cmd := exec.CommandContext(ctx, goTool, "build", "-mod=readonly", "-buildvcs=false", "-ldflags=-X=github.com/robin808far/VPN-AIO/smartdns/internal/cli.Version="+version, "-o", path, "./cmd/smartdnsd")
		cmd.Dir, cmd.Env = moduleRoot, append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=1")
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("build exact artifact %s: %v %s", version, err, output)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(body)
		binaries[version], digests[version] = path, hex.EncodeToString(digest[:])
		t.Logf("built real Core version=%s sha256=%s bytes=%d", version, digests[version], len(body))
	}
	if digests["fixture-v1"] == digests["fixture-v2"] {
		t.Fatal("version fixtures must have distinct pinned executable bytes")
	}
	g := processQAGroupFor(t, binaries["fixture-v1"], digests["fixture-v1"], contract.RoleController)
	cfg, target := g.configs[contract.RoleController], g.target(contract.RoleController)
	pins := map[string]lifecycle.ArtifactPin{}
	for version, path := range binaries {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(g.options.ScopeRoot, version+".source")
		if err := os.WriteFile(source, body, 0600); err != nil {
			t.Fatal(err)
		}
		pins[version] = lifecycle.ArtifactPin{SourceFile: source, Version: version, SHA256: digests[version], APIMajor: 1, SchemaVersion: 1}
	}
	options := lifecycle.ArtifactOptions{ScopeRoot: g.options.ScopeRoot, Pins: pins, Targets: map[string]lifecycle.ArtifactTarget{target.ID: {Target: target, StateDir: cfg.StateDir}}}
	journalDir := filepath.Join(g.options.ScopeRoot, "artifact-journal")
	activate := func(action lifecycle.Action, version, key string) (string, lifecycle.ArtifactReceipt, contract.Operation) {
		t.Helper()
		manager, err := lifecycle.NewArtifactManager(options)
		if err != nil {
			t.Fatal(err)
		}
		defer manager.Shutdown(context.Background())
		broker, err := lifecycle.Open(t.Context(), lifecycle.Options{JournalDir: journalDir, Targets: []lifecycle.Target{target}, Manager: manager, OperationTimeout: 30 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		request := lifecycle.Request{TargetID: target.ID, Action: action, Artifact: &lifecycle.ArtifactRequest{Version: version, SHA256: digests[version]}}
		op, err := broker.Run(t.Context(), key, "fixture:operator", request)
		if err != nil || op.State != "succeeded" {
			broker.Shutdown(context.Background())
			t.Fatalf("artifact %s: %+v %v", action, op, err)
		}
		t.Logf("artifact action=%s version=%s operation=%s state=%s", action, version, op.ID, op.State)
		if action != lifecycle.Uninstall {
			replayed, err := broker.Run(t.Context(), key, "fixture:operator", request)
			if err != nil || replayed.ID != op.ID || replayed.State != "succeeded" {
				broker.Shutdown(context.Background())
				t.Fatalf("artifact retry replayed effect: %+v %v", replayed, err)
			}
		}
		path, receipt, readErr := manager.ActivatedArtifact(t.Context(), target)
		if action != lifecycle.Uninstall && (readErr != nil || receipt.Version != version || receipt.SHA256 != digests[version] || !receipt.Active) {
			broker.Shutdown(context.Background())
			t.Fatalf("wrong active artifact: %+v %v", receipt, readErr)
		}
		if action == lifecycle.Uninstall && readErr == nil {
			broker.Shutdown(context.Background())
			t.Fatal("uninstall retained an active receipt")
		}
		if err := broker.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
		got, err := store.ReadJournalOperation(t.Context(), journalDir, op.ID)
		if err != nil || got.ID != op.ID || got.State != "succeeded" {
			t.Fatalf("broker receipt readback: %+v %v", got, err)
		}
		return path, receipt, op
	}
	first, firstReceipt, _ := activate(lifecycle.Install, "fixture-v1", "artifact-install-fixture-v1")
	runActive := func(path, version, generation string, receipt lifecycle.ArtifactReceipt) {
		t.Helper()
		g.options.Executable, g.options.ExecutableSHA256 = path, digests[version]
		g.options.Artifact = &receipt
		m := g.manager(t)
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		// A stopped process generation still owns its immutable launch inventory.
		if invalid, err := lifecycle.NewArtifactManager(options); err == nil {
			invalid.Shutdown(context.Background())
			t.Fatal("artifact mutation acquired a stopped process generation")
		}
		broker, err := lifecycle.Open(ctx, lifecycle.Options{JournalDir: journalDir, Targets: []lifecycle.Target{target}, Manager: m, OperationTimeout: 10 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		defer broker.Shutdown(context.Background())
		start, err := broker.Run(ctx, "artifact-start-"+generation, "fixture:operator", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Start})
		if err != nil || start.State != "succeeded" {
			t.Fatalf("broker artifact start: %+v %v", start, err)
		}
		if state, err := m.Observe(ctx, target); err != nil || state != "running" {
			t.Fatalf("artifact process observation: %s %v", state, err)
		}
		child := processQAChild(t, g.files[cfg.Role], path)
		status, err := g.status(ctx, cfg)
		if err != nil || status.Version != version || status.Capabilities.Forwarding || status.Health.Data != "not_available" {
			t.Fatalf("actual Core version/management health mismatch: %+v %v", status, err)
		}
		t.Logf("running activated Core version=%s pin=%s pid=%d operation=%s control=%s data=%s", status.Version, digests[version], child.Pid, start.ID, status.Health.Control, status.Health.Data)
		if invalid, err := lifecycle.NewArtifactManager(options); err == nil {
			invalid.Shutdown(context.Background())
			t.Fatal("artifact manager acquired a running target's state")
		}
		stop, err := broker.Run(ctx, "artifact-stop-"+generation, "fixture:operator", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Stop})
		if err != nil || stop.State != "succeeded" {
			t.Fatalf("broker artifact stop: %+v %v", stop, err)
		}
		processQAReleased(t, child.Pid, cfg.Listen)
		if err := broker.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		if err := m.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		stored, err := store.ReadJournalOperation(ctx, journalDir, start.ID)
		if err != nil || stored.State != "succeeded" {
			t.Fatalf("process start was not in the canonical artifact journal: %+v %v", stored, err)
		}
	}
	runActive(first, "fixture-v1", "first-generation", firstReceipt)
	second, secondReceipt, _ := activate(lifecycle.Update, "fixture-v2", "artifact-update-fixture-v2")
	if second == first {
		t.Fatal("update did not switch the activated artifact")
	}
	runActive(second, "fixture-v2", "second-generation", secondReceipt)
	// A failed preflight never replaces the active v2 receipt or creates intent.
	manager, err := lifecycle.NewArtifactManager(options)
	if err != nil {
		t.Fatal(err)
	}
	beforeReceipt, err := os.ReadFile(filepath.Join(g.options.ScopeRoot, ".smartdns-artifacts", target.ID, "receipt.json"))
	if err != nil {
		t.Fatal(err)
	}
	sourceV1, err := os.ReadFile(pins["fixture-v1"].SourceFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pins["fixture-v1"].SourceFile, []byte("incomplete invalid update"), 0600); err != nil {
		t.Fatal(err)
	}
	broker, err := lifecycle.Open(t.Context(), lifecycle.Options{JournalDir: journalDir, Targets: []lifecycle.Target{target}, Manager: manager, OperationTimeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	bad, badErr := broker.Run(t.Context(), "artifact-update-invalid-fixture", "fixture:operator", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Update, Artifact: &lifecycle.ArtifactRequest{Version: "fixture-v1", SHA256: digests["fixture-v1"]}})
	if badErr == nil || bad.ID != "" {
		t.Fatalf("invalid update admitted/journaled: %+v %v", bad, badErr)
	}
	if err := os.WriteFile(pins["fixture-v1"].SourceFile, sourceV1, 0600); err != nil {
		t.Fatal(err)
	}
	active, receipt, err := manager.ActivatedArtifact(t.Context(), target)
	afterReceipt, readErr := os.ReadFile(filepath.Join(g.options.ScopeRoot, ".smartdns-artifacts", target.ID, "receipt.json"))
	if err != nil || readErr != nil || active != second || receipt != secondReceipt || string(beforeReceipt) != string(afterReceipt) {
		t.Fatal("failed update changed previous activation")
	}
	if err := broker.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := manager.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Rollback is an explicit same-schema Update to the prior trusted pin.
	rolledBack, rollbackReceipt, _ := activate(lifecycle.Update, "fixture-v1", "artifact-rollback-fixture-v1")
	if rolledBack != first || rollbackReceipt != firstReceipt {
		t.Fatal("explicit rollback did not restore the prior pinned activation")
	}
	runActive(rolledBack, "fixture-v1", "rollback-generation", rollbackReceipt)
	retained := []string{filepath.Join(cfg.StateDir, "smartdns.db"), cfg.KeyFile, cfg.CertFile, first, second}
	before := map[string][sha256.Size]byte{}
	for _, path := range retained {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = sha256.Sum256(body)
	}
	activate(lifecycle.Uninstall, "fixture-v1", "artifact-uninstall-fixture-v1")
	activate(lifecycle.Uninstall, "fixture-v1", "artifact-uninstall-inactive-v1")
	g.options.Executable, g.options.ExecutableSHA256, g.options.Artifact = first, digests["fixture-v1"], &firstReceipt
	if invalid, err := lifecycle.NewProcessManager(g.options); err == nil {
		invalid.Shutdown(context.Background())
		t.Fatal("uninstalled retained artifact was startable")
	}
	for _, path := range retained {
		body, err := os.ReadFile(path)
		if err != nil || before[path] != sha256.Sum256(body) {
			t.Fatalf("uninstall damaged retained %s: %v", filepath.Base(path), err)
		}
	}
	processQASQLIdentity(t, cfg)
}
