//go:build linux && cgo

package lifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func hostUnitFile(t *testing.T) (string, ProcessOptions, Target) {
	t.Helper()
	o, target, _ := processQAUnitOptions(t)
	// Unix socket paths are bounded by sockaddr_un. Keep the private fixture
	// beneath the runner temp root without Go's long test-name path component.
	root, err := os.MkdirTemp(os.TempDir(), "h-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	old := o.ScopeRoot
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
		mode := os.FileMode(0600)
		if entry.Name() == "smartdnsd" {
			mode = 0700
		}
		if err := os.WriteFile(dest, body, mode); err != nil {
			t.Fatal(err)
		}
	}
	o.ScopeRoot = root
	o.Executable = filepath.Join(root, "smartdnsd")
	o.HealthCredentials = ProcessCredentials{CertFile: filepath.Join(root, "client.pem"), KeyFile: filepath.Join(root, "client.key"), CAFile: filepath.Join(root, "ca.pem")}
	o.Targets[target.ID] = ProcessTarget{Target: target, BootstrapFile: filepath.Join(root, "bootstrap.json")}
	i := HostInventory{Format: 1, ScopeRoot: o.ScopeRoot, JournalDir: filepath.Join(o.ScopeRoot, "journal"),
		Executable: o.Executable, ExecutableSHA256: o.ExecutableSHA256,
		Credentials: HostCredentials(o.HealthCredentials),
		Targets:     []HostTarget{{ID: target.ID, Role: target.Role, BootstrapFile: o.Targets[target.ID].BootstrapFile}}}
	body, _ := json.Marshal(i)
	file := filepath.Join(o.ScopeRoot, "host.json")
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	return file, o, target
}

func TestHostObservationWithoutOwnerNeverBootstraps(t *testing.T) {
	file, o, target := hostUnitFile(t)
	for _, action := range []string{"status", "health", "stop"} {
		if _, err := CallHost(context.Background(), file, action, target.ID, ""); err == nil {
			t.Fatal("absent host owner succeeded")
		}
	}
	for _, path := range []string{"journal", ".smartdns-process.lock", ".smartdns-host.sock"} {
		if _, err := os.Lstat(filepath.Join(o.ScopeRoot, path)); !os.IsNotExist(err) {
			t.Fatalf("observation created %s: %v", path, err)
		}
	}
}

func TestHostOwnerExclusionAndStaleSocket(t *testing.T) {
	file, o, target := hostUnitFile(t)
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- ServeHost(ctx, file, func() { close(ready) }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("owner did not exit")
		}
	})
	select {
	case <-ready:
	case err := <-done:
		done <- err
		t.Fatalf("owner startup: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("owner readiness timeout")
	}
	if err := ServeHost(context.Background(), file, nil); err == nil {
		t.Fatal("duplicate owner admitted")
	}
	r, err := CallHost(context.Background(), file, "status", target.ID, "")
	if err != nil || r.Runtime != "stopped" || r.Health.Control != "stopped" {
		t.Fatalf("stopped observation: %+v %v", r, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Replace the consumed completion for cleanup, without a second shutdown.
	done <- nil
	path := filepath.Join(o.ScopeRoot, ".smartdns-host.sock")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	if err := ServeHost(ctx2, file, cancel2); err != nil {
		t.Fatalf("stale socket not reclaimed under ownership: %v", err)
	}
}

func TestHostRejectsForeignSocketAndSpecialInventory(t *testing.T) {
	file, o, _ := hostUnitFile(t)
	path := filepath.Join(o.ScopeRoot, ".smartdns-host.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := ServeHost(context.Background(), file, nil); err == nil {
		t.Fatal("live foreign socket replaced")
	}
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("foreign socket modified")
	}
	link := filepath.Join(o.ScopeRoot, "linked-host.json")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if _, err := CallHost(context.Background(), link, "status", "", ""); err == nil {
		t.Fatal("inventory symlink accepted")
	}
}

func TestHostSpecialInputsNeverBlockOrCreateOwners(t *testing.T) {
	for _, which := range []string{"inventory", "bootstrap"} {
		t.Run(which, func(t *testing.T) {
			file, o, _ := hostUnitFile(t)
			path := file
			if which == "bootstrap" {
				path = o.Targets[processQAUnitID].BootstrapFile
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := syscall.Mkfifo(path, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- ServeHost(ctx, file, nil) }()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("FIFO accepted")
				}
			case <-time.After(time.Second):
				t.Fatal("special input blocked owner bootstrap")
			}
			if _, err := os.Stat(filepath.Join(o.ScopeRoot, "journal")); !os.IsNotExist(err) {
				t.Fatal("special input created journal")
			}
		})
	}
}

func TestHostIPCRejectsInvalidRequestsBeforeEffects(t *testing.T) {
	i := hostInventoryFixture(t)
	h := &hostHandler{inventory: i}
	for name, body := range map[string]string{
		"oversize":  strings.Repeat("x", 4097),
		"pid":       `{"format":1,"pid":123}`,
		"foreign":   `{"format":1,"inventorySHA256":"wrong","action":"stop","targetId":"a8229940-1234-4234-9234-123456789abc","requestId":"b8229940-1234-4234-9234-123456789abc"}`,
		"duplicate": `{"format":1,"format":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://smartdns-host/host/v1/call", strings.NewReader(body))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 400 {
				t.Fatalf("invalid IPC admitted: %d", w.Code)
			}
		})
	}
}
