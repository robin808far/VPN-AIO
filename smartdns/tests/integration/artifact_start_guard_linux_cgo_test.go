//go:build linux && cgo

package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
)

// Reflection keeps this regression executable against the prior API, so RED
// demonstrates the missing receipt boundary rather than a compiler failure.
func artifactGuardOptions(t *testing.T, receipt lifecycle.ArtifactReceipt, options *lifecycle.ProcessOptions) bool {
	t.Helper()
	field := reflect.ValueOf(options).Elem().FieldByName("Artifact")
	if !field.IsValid() {
		return false
	}
	value := reflect.ValueOf(&receipt)
	if field.Type() != value.Type() || !field.CanSet() {
		t.Fatal("unexpected artifact receipt option")
	}
	field.Set(value)
	return true
}

func TestNativeArtifactStartGuards(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "smartdnsd")
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin/go"), "build", "-mod=readonly", "-buildvcs=false", "-o", exe, "./cmd/smartdnsd")
	build.Dir, build.Env = moduleRoot, append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=1")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build real daemon: %v %s", err, output)
	}
	body, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	for _, mutation := range []string{"healthy control", "inactive receipt", "changed receipt", "missing receipt", "runtime version", "missing binding"} {
		t.Run(mutation, func(t *testing.T) {
			g := processQAGroupFor(t, exe, digest, contract.RoleController)
			cfg, target := g.configs[contract.RoleController], g.target(contract.RoleController)
			version := "0.0.0-p0a"
			if mutation == "runtime version" {
				version = "wrong-version"
			}
			source := filepath.Join(g.options.ScopeRoot, "source")
			if err := os.WriteFile(source, body, 0600); err != nil {
				t.Fatal(err)
			}
			o := lifecycle.ArtifactOptions{ScopeRoot: g.options.ScopeRoot, Pins: map[string]lifecycle.ArtifactPin{version: {SourceFile: source, Version: version, SHA256: digest, APIMajor: 1, SchemaVersion: 1}}, Targets: map[string]lifecycle.ArtifactTarget{target.ID: {Target: target, StateDir: cfg.StateDir}}}
			a, err := lifecycle.NewArtifactManager(o)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Shutdown(context.Background())
			request := lifecycle.Request{TargetID: target.ID, Action: lifecycle.Install, Artifact: &lifecycle.ArtifactRequest{Version: version, SHA256: digest}}
			if err := a.ExecuteRequest(t.Context(), target, request); err != nil {
				t.Fatal(err)
			}
			path, receipt, err := a.ActivatedArtifact(t.Context(), target)
			if err != nil {
				t.Fatal(err)
			}
			if mutation == "inactive receipt" {
				request.Action = lifecycle.Uninstall
				if err := a.ExecuteRequest(t.Context(), target, request); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.Shutdown(t.Context()); err != nil {
				t.Fatal(err)
			}
			g.options.Executable, g.options.ExecutableSHA256 = path, digest
			g.options.StartTimeout = 5 * time.Second
			if mutation != "missing binding" {
				_ = artifactGuardOptions(t, receipt, &g.options)
			}
			m, constructionErr := lifecycle.NewProcessManager(g.options)
			if constructionErr != nil {
				if mutation != "inactive receipt" && mutation != "missing binding" {
					t.Fatalf("valid initial receipt rejected: %v", constructionErr)
				}
				return
			}
			defer m.Shutdown(context.Background())
			receiptPath := filepath.Join(g.options.ScopeRoot, ".smartdns-artifacts", target.ID, "receipt.json")
			switch mutation {
			case "changed receipt":
				changed := receipt
				changed.Active = false
				data, err := json.Marshal(changed)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(receiptPath, data, 0600); err != nil {
					t.Fatal(err)
				}
			case "missing receipt":
				if err := os.Remove(receiptPath); err != nil {
					t.Fatal(err)
				}
			}
			startErr := m.Execute(t.Context(), target, lifecycle.Start)
			if mutation == "healthy control" && startErr != nil {
				t.Fatalf("healthy control must start before negative evidence is accepted: %v", startErr)
			}
			if mutation != "healthy control" && startErr == nil {
				t.Error("started a retained artifact without a matching active receipt and actual version")
			}
			if err := m.Execute(t.Context(), target, lifecycle.Stop); err != nil {
				t.Fatal(err)
			}
			l, err := net.Listen("tcp", cfg.Listen)
			if err != nil {
				t.Fatalf("failed start leaked listener: %v", err)
			}
			l.Close()
		})
	}
}
