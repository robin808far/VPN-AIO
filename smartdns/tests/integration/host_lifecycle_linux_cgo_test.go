//go:build linux && cgo

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/cli"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestHostCLINativeLifecycle(t *testing.T) {
	module, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	goTool := filepath.Join(runtime.GOROOT(), "bin", "go")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, goTool, "build", "-mod=readonly", "-buildvcs=false", "-o", bin+"/", "./cmd/smartdnsd", "./cmd/smartdnsctl")
	build.Dir = module
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build actual CLIs: %v %s", err, out)
	}
	exe := filepath.Join(bin, "smartdnsd")
	ctl := filepath.Join(bin, "smartdnsctl")
	body, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(body)
	pin := hex.EncodeToString(digest[:])

	// A genuine unrelated Core remains live throughout every mutation/cleanup.
	witness := processQAGroupFor(t, exe, pin, contract.RoleController)
	wm := witness.manager(t)
	if err := wm.Execute(context.Background(), witness.target(contract.RoleController), lifecycle.Start); err != nil {
		t.Fatal(err)
	}
	assertWitness := func() {
		t.Helper()
		if _, err := witness.status(context.Background(), witness.configs[contract.RoleController]); err != nil {
			t.Fatalf("unrelated Core affected: %v", err)
		}
	}
	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		t.Run(string(role), func(t *testing.T) {
			g := processQAGroupFor(t, exe, pin, role)
			hostShortGroup(t, g, role)
			target, cfg := g.target(role), g.configs[role]
			i := lifecycle.HostInventory{Format: 1, ScopeRoot: g.options.ScopeRoot, JournalDir: filepath.Join(g.options.ScopeRoot, "journal"), Executable: exe, ExecutableSHA256: pin,
				Credentials: lifecycle.HostCredentials(g.options.HealthCredentials), Targets: []lifecycle.HostTarget{{ID: target.ID, Role: role, BootstrapFile: g.files[role]}}, StopTimeoutMS: 100}
			file := filepath.Join(g.options.ScopeRoot, "host.json")
			body, _ := json.Marshal(i)
			if err := os.WriteFile(file, body, 0600); err != nil {
				t.Fatal(err)
			}
			ownerCtx, ownerCancel := context.WithCancel(context.Background())
			ready, done := make(chan struct{}), make(chan error, 1)
			go func() { done <- lifecycle.ServeHost(ownerCtx, file, func() { close(ready) }) }()
			closed := false
			t.Cleanup(func() {
				if !closed {
					ownerCancel()
					select {
					case <-done:
					case <-time.After(10 * time.Second):
						t.Error("host cleanup deadline")
					}
				}
			})
			select {
			case <-ready:
			case err := <-done:
				closed = true
				t.Fatalf("host startup: %v", err)
			case <-time.After(5 * time.Second):
				t.Fatal("host readiness timeout")
			}
			run := func(action, request string) (lifecycle.HostResult, int) {
				t.Helper()
				args := []string{"host", action, "--file", file, "--target", target.ID}
				if request != "" {
					args = append(args, "--request-id", request)
				}
				cmd := exec.Command(ctl, args...)
				var out, errs bytes.Buffer
				cmd.Stdout, cmd.Stderr = &out, &errs
				err := cmd.Run()
				code := 0
				if err != nil {
					if exit, ok := err.(*exec.ExitError); ok {
						code = exit.ExitCode()
					} else {
						t.Fatal(err)
					}
				}
				var result lifecycle.HostResult
				if out.Len() != 0 && json.Unmarshal(out.Bytes(), &result) != nil {
					t.Fatalf("invalid CLI JSON: %s %s", &out, &errs)
				}
				return result, code
			}
			if r, code := run("status", ""); code != 0 || r.Runtime != "stopped" {
				t.Fatalf("initial status %+v %d", r, code)
			}
			if _, code := run("health", ""); code != 1 {
				t.Fatal("stopped health succeeded")
			}
			firstKey := processQAID(t)
			if r, code := run("start", firstKey); code != 0 || r.State != "succeeded" {
				t.Fatalf("start %+v %d", r, code)
			}
			first := processQAChild(t, g.files[role], exe)
			if _, code := run("health", ""); code != 0 {
				t.Fatal("running health failed")
			}
			// Reusing the operation ID and concurrent explicit starts keep one child.
			if _, code := run("start", firstKey); code != 0 {
				t.Fatal("duplicate start failed")
			}
			var workers sync.WaitGroup
			for range 3 {
				workers.Go(func() {
					var out, errs bytes.Buffer
					if code := cli.Run(context.Background(), []string{"host", "start", "--file", file, "--target", target.ID, "--request-id", processQAID(t)}, &out, &errs); code != 0 {
						t.Errorf("concurrent CLI: %d %s", code, &errs)
					}
				})
			}
			workers.Wait()
			if processQAChild(t, g.files[role], exe).Pid != first.Pid {
				t.Fatal("duplicate start replaced child")
			}
			restartKey := processQAID(t)
			if _, code := run("restart", restartKey); code != 0 {
				t.Fatal("restart failed")
			}
			second := processQAChild(t, g.files[role], exe)
			if _, err := os.Stat(filepath.Join("/proc", strconv.Itoa(first.Pid))); !os.IsNotExist(err) {
				t.Fatal("restart did not reap prior child")
			}
			if _, code := run("restart", restartKey); code != 0 || processQAChild(t, g.files[role], exe).Pid != second.Pid {
				t.Fatal("duplicate restart replayed")
			}
			if _, code := run("stop", processQAID(t)); code != 0 {
				t.Fatal("stop failed")
			}
			processQAReleased(t, second.Pid, cfg.Listen)
			if _, code := run("start", processQAID(t)); code != 0 {
				t.Fatal("second start failed")
			}
			third := processQAChild(t, g.files[role], exe)
			if err := third.Signal(syscall.SIGSTOP); err != nil {
				t.Fatal(err)
			}
			failed, code := run("stop", processQAID(t))
			if code != 1 || failed.State != "unknown" || failed.OperationID == "" {
				t.Fatalf("timeout became success: %+v %d", failed, code)
			}
			processQAReleased(t, third.Pid, cfg.Listen)
			if r, code := run("status", ""); code != 0 || r.Runtime != "stopped" {
				t.Fatalf("posttimeout observation: %+v %d", r, code)
			}
			ownerCancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			closed = true
			// Persistent journal retains the timeout/fence; status cannot reopen it.
			stored, err := store.ReadJournalOperation(context.Background(), i.JournalDir, failed.OperationID)
			if err != nil || stored.State != "unknown" {
				t.Fatalf("timeout not durable: %+v %v", stored, err)
			}
			if _, code := run("status", ""); code == 0 {
				t.Fatal("status guessed stopped without owner")
			}
			assertWitness()
		})
	}
}

func hostShortGroup(t *testing.T, g *processQAGroup, role contract.Role) {
	t.Helper()
	root, err := os.MkdirTemp(os.TempDir(), "h-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	old := g.options.ScopeRoot
	entries, err := os.ReadDir(old)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		dest := filepath.Join(root, entry.Name())
		if entry.IsDir() {
			if err := os.Mkdir(dest, 0700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		body, err := os.ReadFile(filepath.Join(old, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(entry.Name(), ".json") {
			body = bytes.ReplaceAll(body, []byte(old), []byte(root))
		}
		if err := os.WriteFile(dest, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	remap := func(path string) string { return strings.Replace(path, old, root, 1) }
	cfg := g.configs[role]
	cfg.StateDir, cfg.CertFile, cfg.KeyFile, cfg.CAFile = remap(cfg.StateDir), remap(cfg.CertFile), remap(cfg.KeyFile), remap(cfg.CAFile)
	g.configs[role], g.files[role] = cfg, remap(g.files[role])
	g.options.ScopeRoot = root
	c := g.options.HealthCredentials
	g.options.HealthCredentials = lifecycle.ProcessCredentials{CertFile: remap(c.CertFile), KeyFile: remap(c.KeyFile), CAFile: remap(c.CAFile)}
	g.options.Targets[cfg.NodeID] = lifecycle.ProcessTarget{Target: g.target(role), BootstrapFile: g.files[role]}
}

func TestHostCLIClientCancellationDuringStop(t *testing.T) {
	exe, _, pin := hostSignalBuild(t)
	g := processQAGroupFor(t, exe, pin, contract.RoleRelay)
	hostShortGroup(t, g, contract.RoleRelay)
	f := hostSignalInventory(t, g, contract.RoleRelay)
	target := g.target(contract.RoleRelay)
	ownerCtx, ownerCancel := context.WithCancel(context.Background())
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() { done <- lifecycle.ServeHost(ownerCtx, f.file, func() { close(ready) }) }()
	t.Cleanup(func() {
		ownerCancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("owner cleanup deadline")
		}
	})
	select {
	case <-ready:
	case err := <-done:
		done <- err
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("owner readiness timeout")
	}
	if r, err := lifecycle.CallHost(context.Background(), f.file, "start", target.ID, processQAID(t)); err != nil || r.State != "succeeded" {
		t.Fatalf("start: %+v %v", r, err)
	}
	child := processQAChild(t, g.files[contract.RoleRelay], exe)
	if err := child.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clientDone := make(chan error, 1)
	go func() {
		_, err := lifecycle.CallHost(ctx, f.file, "stop", target.ID, processQAID(t))
		clientDone <- err
	}()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	operationID := ""
	for operationID == "" {
		for _, row := range hostSignalJournalRows(t, f.inventory.JournalDir) {
			if row[4] == "running" {
				operationID = row[0]
			}
		}
		if operationID != "" {
			break
		}
		select {
		case <-deadline.C:
			t.Fatal("stop was not admitted before cancellation")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-clientDone:
		if err == nil {
			t.Fatal("cancelled client reported success")
		}
	case <-time.After(time.Second):
		t.Fatal("client cancellation blocked")
	}
	for {
		unknown := false
		for _, row := range hostSignalJournalRows(t, f.inventory.JournalDir) {
			if row[0] == operationID && row[4] == "unknown" {
				unknown = true
			}
		}
		if unknown {
			break
		}
		select {
		case <-deadline.C:
			t.Fatal("cancelled stop was not durably unknown")
		case <-time.After(10 * time.Millisecond):
		}
	}
	processQAReleased(t, child.Pid, g.configs[contract.RoleRelay].Listen)
	r, err := lifecycle.CallHost(context.Background(), f.file, "status", target.ID, "")
	if err != nil || r.Runtime != "stopped" {
		t.Fatalf("cancelled stop left executing child: %+v %v", r, err)
	}
}
