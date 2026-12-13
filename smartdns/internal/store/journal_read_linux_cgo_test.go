//go:build linux && cgo

package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestJournalReadbackDoesNotRecoverOrCreateState(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dir := filepath.Join(root, "journal")
	j, err := OpenJournal(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	op := contract.Operation{ID: "a8229940-1234-4234-9234-123456789abc", TargetID: "b8229940-1234-4234-9234-123456789abc", Actor: "local:operator", Action: "stop", BodyDigest: fmt.Sprintf("%x", sha256.Sum256([]byte("stop"))), State: "queued", CreatedAt: now, UpdatedAt: now}
	if _, _, err := j.AcceptOperation(ctx, "journal-readback-original", op); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournalOperation(ctx, dir, op.ID); !errors.Is(err, ErrOwned) {
		t.Fatalf("readback shared a live journal: %v", err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	before := map[string][sha256.Size]byte{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		body, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		before[entry.Name()] = sha256.Sum256(body)
	}
	read, err := ReadJournalOperation(ctx, dir, op.ID)
	if err != nil || read.State != "queued" || read.ID != op.ID {
		t.Fatalf("readback recovered or lost pending operation: %+v %v", read, err)
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(before) {
		t.Fatal("readback created SQLite sidecar state")
	}
	for _, entry := range entries {
		body, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil || before[entry.Name()] != sha256.Sum256(body) {
			t.Fatalf("readback mutated %s: %v", entry.Name(), err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "smartdns.db-wal"), []byte("uncheckpointed fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournalOperation(ctx, dir, op.ID); err == nil {
		t.Fatal("readback ignored uncheckpointed WAL")
	}
	if err := os.Remove(filepath.Join(dir, "smartdns.db-wal")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside-wal")
	if err := os.WriteFile(outside, nil, 0600); err != nil {
		t.Fatal(err)
	}
	wal := filepath.Join(dir, "smartdns.db-wal")
	// A read-only WAL connection may have left an empty sidecar. Preserve it
	// while testing a hostile link; all handles on this fixture are closed.
	walBody, walErr := os.ReadFile(wal)
	if walErr == nil {
		if len(walBody) != 0 {
			t.Fatal("unexpected nonempty closed fixture WAL")
		}
		if err := os.Rename(wal, wal+".preserved"); err != nil {
			t.Fatal(err)
		}
	} else if !os.IsNotExist(walErr) {
		t.Fatal(walErr)
	}
	if err := os.Symlink(outside, wal); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournalOperation(ctx, dir, op.ID); err == nil {
		t.Fatal("readback followed an unowned WAL symlink")
	}
	// Remove only the exact synthetic symlink created by this test.
	if err := os.Remove(wal); err != nil {
		t.Fatal(err)
	}
	if walErr == nil {
		if err := os.Rename(wal+".preserved", wal); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ReadJournalOperation(ctx, filepath.Join(root, "absent"), op.ID); err == nil {
		t.Fatal("absent journal accepted")
	}
	if _, err := os.Lstat(filepath.Join(root, "absent")); !os.IsNotExist(err) {
		t.Fatalf("absent journal created: %v", err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournalOperation(ctx, link, op.ID); err == nil {
		t.Fatal("symlink journal accepted")
	}
	if _, err := ReadJournalOperation(ctx, dir, "invalid"); err == nil {
		t.Fatal("invalid operation ID accepted")
	}
	runtimeDir := filepath.Join(root, "runtime")
	runtimeState, err := OpenRuntime(ctx, runtimeDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtimeState.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournalOperation(ctx, runtimeDir, op.ID); err == nil {
		t.Fatal("runtime state repurposed as journal")
	}
	j, err = OpenJournal(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	recovered, err := j.GetOperation(ctx, op.ID)
	if err != nil || recovered.State != "unknown" {
		t.Fatalf("explicit recovery no longer fences the original pending operation: %+v %v", recovered, err)
	}
}
