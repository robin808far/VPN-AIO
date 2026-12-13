//go:build linux && cgo

package store

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func queuedOperation(n int) contract.Operation {
	now := time.Now().UTC()
	return contract.Operation{ID: fmt.Sprintf("a8229940-1234-4234-9234-%012d", n), TargetID: "b8229940-1234-4234-9234-123456789abc", Actor: "local:admin", Action: "start", BodyDigest: fmt.Sprintf("%064d", n), State: "queued", CreatedAt: now, UpdatedAt: now}
}

func TestBootstrapFencesQueuedAndRunningWithoutReplay(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprintf("running_%v", running), func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			s, err := Open(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			op := queuedOperation(1)
			if _, _, err = s.AcceptOperation(ctx, "1234567890123456", op); err != nil {
				t.Fatal(err)
			}
			if running {
				if err = s.AdvanceOperation(ctx, op.ID, "queued", "running"); err != nil {
					t.Fatal(err)
				}
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			// Recovery occurs before a restarted executor becomes available.
			j, err := openAcceptanceJournal(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			defer j.Close()
			got, err := j.GetOperation(ctx, op.ID)
			if err != nil || got.State != "unknown" {
				t.Fatalf("pending operation not fenced: %+v %v", got, err)
			}
			if same, existing, err := j.AcceptOperation(ctx, "1234567890123456", op); err != nil || !existing || same.ID != op.ID || same.State != "unknown" {
				t.Fatalf("idempotency lost: %+v %v %v", same, existing, err)
			}
			if _, _, err := j.AcceptOperation(ctx, "new-key-1234567890", queuedOperation(2)); err == nil {
				t.Fatal("unknown target admitted a new key")
			}
		})
	}
}

func openAcceptanceJournal(ctx context.Context, dir string) (*Journal, error) {
	return OpenJournal(ctx, dir)
}

func TestJournalExclusiveAcrossProcesses(t *testing.T) {
	if os.Getenv("SMARTDNS_JOURNAL_CHILD") == "1" {
		j, err := openAcceptanceJournal(context.Background(), os.Getenv("SMARTDNS_JOURNAL_DIR"))
		if err == nil {
			j.Close()
			os.Exit(20)
		}
		os.Exit(0)
	}
	dir := t.TempDir()
	j, err := openAcceptanceJournal(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	child := exec.Command(os.Args[0], "-test.run=^TestJournalExclusiveAcrossProcesses$")
	child.Env = append(os.Environ(), "SMARTDNS_JOURNAL_CHILD=1", "SMARTDNS_JOURNAL_DIR="+dir)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("second process acquired journal: %v %s", err, output)
	}
}

func TestJournalRecoveryFailureDoesNotBecomeReady(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	op := queuedOperation(1)
	if _, _, err = s.AcceptOperation(ctx, "1234567890123456", op); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE operations SET document='corrupt'"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	j, err := openAcceptanceJournal(ctx, dir)
	if err == nil {
		j.Close()
		t.Fatal("corrupt pending journal became ready")
	}
}

func TestJournalRecoveryDisabledDoesNotBecomeReady(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.FenceForRecovery(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.Close()
	j, err := openAcceptanceJournal(context.Background(), dir)
	if err == nil {
		j.Close()
		t.Fatal("restored journal became ready")
	}
}

func TestJournalPathDoesNotFollowSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "unrelated")
	if err := os.WriteFile(outside, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "owner.lock")); err != nil {
		t.Fatal(err)
	}
	j, err := openAcceptanceJournal(context.Background(), dir)
	if err == nil {
		j.Close()
		t.Error("symlink lock accepted")
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "unchanged" {
		t.Fatal("outside file changed")
	}
}

func TestJournalLockReleasedAfterOwnerDeath(t *testing.T) {
	if os.Getenv("SMARTDNS_CRASH_CHILD") == "1" {
		j, err := OpenJournal(context.Background(), os.Getenv("SMARTDNS_JOURNAL_DIR"))
		if err != nil {
			os.Exit(30)
		}
		op := queuedOperation(1)
		if _, _, err = j.AcceptOperation(context.Background(), "1234567890123456", op); err != nil {
			os.Exit(31)
		}
		if err = j.AdvanceOperation(context.Background(), op.ID, "queued", "running"); err != nil {
			os.Exit(32)
		}
		fmt.Println("PERSISTED_RUNNING")
		select {}
	}
	dir := t.TempDir()
	child := exec.Command(os.Args[0], "-test.run=^TestJournalLockReleasedAfterOwnerDeath$")
	child.Env = append(os.Environ(), "SMARTDNS_CRASH_CHILD=1", "SMARTDNS_JOURNAL_DIR="+dir)
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			ready <- scanner.Text()
		} else {
			ready <- ""
		}
	}()
	select {
	case marker := <-ready:
		if marker != "PERSISTED_RUNNING" {
			t.Fatalf("child not ready: %q", marker)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("child readiness timed out")
	}
	if j, err := OpenJournal(context.Background(), dir); !errors.Is(err, ErrOwned) {
		if j != nil {
			j.Close()
		}
		t.Fatalf("live owner bypassed: %v", err)
	}
	if err = child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err = child.Wait(); err == nil {
		t.Fatal("SIGKILL did not terminate child")
	}
	j, err := OpenJournal(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	op, err := j.GetOperation(context.Background(), queuedOperation(1).ID)
	if err != nil || op.State != "unknown" {
		t.Fatalf("crash recovery failed: %+v %v", op, err)
	}
}

func TestRecoveryWriteFailureRollsBackAndReleasesOwner(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	op := queuedOperation(1)
	if _, _, err = s.AcceptOperation(ctx, "1234567890123456", op); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "CREATE TRIGGER deny_recovery BEFORE UPDATE ON operations BEGIN SELECT RAISE(ABORT,'fixture persistence failure'); END;"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if j, err := OpenJournal(ctx, dir); err == nil {
		j.Close()
		t.Fatal("write-failed recovery became ready")
	}
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetOperation(ctx, op.ID)
	if err != nil || got.State != "queued" {
		t.Fatalf("partial recovery published: %+v %v", got, err)
	}
	if _, err = s.db.ExecContext(ctx, "DROP TRIGGER deny_recovery"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	j, err := OpenJournal(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	got, err = j.GetOperation(ctx, op.ID)
	if err != nil || got.State != "unknown" {
		t.Fatalf("ownership leaked after failure: %+v %v", got, err)
	}
}
