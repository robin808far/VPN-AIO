//go:build linux && cgo

package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestHostStatusCannotRecoverPendingJournal(t *testing.T) {
	file, o, target := hostUnitFile(t)
	dir := filepath.Join(o.ScopeRoot, "journal")
	j, err := store.OpenJournal(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	op := contract.Operation{ID: processQAUnitPeer, TargetID: target.ID, Actor: "host-qa", Action: "start", BodyDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", State: "queued", CreatedAt: now, UpdatedAt: now}
	if _, _, err := j.AcceptOperation(context.Background(), "host-pending-no-recovery", op); err != nil {
		t.Fatal(err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	snapshot := func() map[string][32]byte {
		result := map[string][32]byte{}
		err := filepath.WalkDir(o.ScopeRoot, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			result[path] = sha256.Sum256(body)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := snapshot()
	for _, action := range []string{"status", "health"} {
		if _, err := CallHost(context.Background(), file, action, target.ID, ""); err == nil {
			t.Fatal("missing owner observation succeeded")
		}
	}
	after := snapshot()
	if len(before) != len(after) {
		t.Fatal("status created ownership/state files")
	}
	for path, digest := range before {
		if after[path] != digest {
			t.Fatalf("status changed %s", filepath.Base(path))
		}
	}
	stored, err := store.ReadJournalOperation(context.Background(), dir, op.ID)
	if err != nil || stored.State != "queued" {
		t.Fatalf("status recovered pending operation: %+v %v", stored, err)
	}
}

func TestHostRejectsChangedInventoryAndForeignTarget(t *testing.T) {
	file, o, target := hostUnitFile(t)
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() { done <- ServeHost(ctx, file, func() { close(ready) }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("owner cleanup")
		}
	})
	select {
	case <-ready:
	case err := <-done:
		done <- err
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("startup timeout")
	}
	if _, err := CallHost(context.Background(), file, "stop", processQAUnitPeer, processQAUnitPeer); err == nil {
		t.Fatal("foreign target admitted")
	}
	var i HostInventory
	if json.Unmarshal(body, &i) != nil {
		t.Fatal("inventory fixture")
	}
	i.StopTimeoutMS = 123
	changed, _ := json.Marshal(i)
	if err := os.WriteFile(file, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CallHost(context.Background(), file, "restart", target.ID, processQAUnitPeer); err == nil {
		t.Fatal("new inventory controlled old owner")
	}
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	// Removing credentials/executable after construction must not prevent stop
	// of an owned child; an unstarted target needs no readiness inputs to stop.
	for _, path := range []string{o.HealthCredentials.KeyFile, o.Executable} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	r, err := CallHost(context.Background(), file, "stop", target.ID, processQAUnitPeer)
	if err != nil || r.State != "succeeded" || r.Runtime != "stopped" {
		t.Fatalf("stop depended on mutable launch inputs: %+v %v", r, err)
	}
}

func TestHostSameUIDAndSocketSubstitutionBoundary(t *testing.T) {
	file, o, _ := hostUnitFile(t)
	path := filepath.Join(o.ScopeRoot, hostSocketName)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	client, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if !hostSameUID(client) || !hostSameUID(server) {
		t.Fatal("same UID peer credentials not authenticated")
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	if _, err := CallHost(context.Background(), file, "status", processQAUnitID, ""); err == nil {
		t.Fatal("public socket accepted")
	}
}

func TestHostConflictingRequestIDCannotReportAnotherSuccess(t *testing.T) {
	file, _, target := hostUnitFile(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() { done <- ServeHost(ctx, file, func() { close(ready) }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("owner cleanup")
		}
	})
	select {
	case <-ready:
	case err := <-done:
		done <- err
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("startup timeout")
	}
	first, err := CallHost(context.Background(), file, "stop", target.ID, processQAUnitPeer)
	if err != nil || first.State != "succeeded" {
		t.Fatalf("control stop: %+v %v", first, err)
	}
	conflict, err := CallHost(context.Background(), file, "restart", target.ID, processQAUnitPeer)
	if err != nil || conflict.State != "rejected" || conflict.OperationID != "" || conflict.Error != "operation_unconfirmed" || conflict.Runtime != "stopped" {
		t.Fatalf("conflicting request reused earlier success: %+v %v", conflict, err)
	}
}
