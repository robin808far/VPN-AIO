//go:build linux && cgo

package store

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestJournalReadbackRejectsSpecialFilesWithoutBlocking(t *testing.T) {
	if name := os.Getenv("SMARTDNS_JOURNAL_FIFO"); name != "" {
		dir := t.TempDir()
		if name != "owner.lock" {
			if err := os.WriteFile(filepath.Join(dir, "owner.lock"), []byte("journal-v1\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if name != "owner.lock" && name != "smartdns.db" {
			if err := os.WriteFile(filepath.Join(dir, "smartdns.db"), []byte("invalid db"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := syscall.Mkfifo(filepath.Join(dir, name), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadJournalOperation(t.Context(), dir, "a8229940-1234-4234-9234-123456789abc"); err == nil {
			t.Fatal("special journal file accepted")
		}
		return
	}
	for _, name := range []string{"owner.lock", "smartdns.db", "smartdns.db-wal", "smartdns.db-shm"} {
		t.Run(name, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestJournalReadbackRejectsSpecialFilesWithoutBlocking$", "-test.timeout=10s")
			cmd.Env = append(os.Environ(), "SMARTDNS_JOURNAL_FIFO="+name)
			output, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatal("journal readback blocked opening a FIFO")
			}
			if err != nil {
				t.Fatalf("FIFO %s: %v %s", name, err, output)
			}
		})
	}
}

func TestJournalReadbackBoundsCorruptMetadataBeforeScan(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	j, err := OpenJournal(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	id := "a8229940-1234-4234-9234-123456789abc"
	op := contract.Operation{ID: id, TargetID: "b8229940-1234-4234-9234-123456789abc", Actor: "operator", Action: "stop", BodyDigest: strings.Repeat("a", 64), State: "queued", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if _, _, err := j.AcceptOperation(ctx, "oversize-corrupt-metadata", op); err != nil {
		t.Fatal(err)
	}
	if _, err := j.store.db.ExecContext(ctx, "UPDATE operations SET actor=zeroblob(?) WHERE id=?", 32<<20, id); err != nil {
		t.Fatal(err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := ReadJournalOperation(ctx, dir, id); err == nil {
		t.Fatal("oversized corrupt metadata accepted")
	}
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 8<<20 {
		t.Fatal(fmt.Sprintf("readback allocated %d bytes for an oversized database column", allocated))
	}
}
