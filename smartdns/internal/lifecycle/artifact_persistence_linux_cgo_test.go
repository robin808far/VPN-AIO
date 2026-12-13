//go:build linux && cgo

package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

const artifactPersistenceActor = "fixture:artifact-admin"
const artifactPersistenceKey = "artifact-durable-key-1234"

type artifactPersistenceInput struct {
	Options    ArtifactOptions
	Target     Target
	JournalDir string
}

func artifactPersistenceReadInput(t *testing.T, path string) artifactPersistenceInput {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	if err = errors.Join(readErr, f.Close()); err != nil || len(body) > 64<<10 {
		t.Fatal("invalid bounded artifact helper input")
	}
	var input artifactPersistenceInput
	if err = contract.DecodeJSON(bytes.NewReader(body), &input); err != nil {
		t.Fatal("invalid artifact helper inventory")
	}
	return input
}

func artifactPersistenceWriteInput(t *testing.T, input artifactPersistenceInput) string {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(input.Options.ScopeRoot, "artifact-qa-input.json")
	if err = os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func artifactPersistenceDB(t *testing.T, ctx context.Context, dir string) *sql.DB {
	t.Helper()
	path := filepath.Join(dir, "smartdns.db")
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		t.Fatal("synthetic broker DB must already exist")
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	u.RawQuery = "mode=rw&_busy_timeout=1000"
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if err = db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	return db
}

func artifactPersistenceOperation(t *testing.T, ctx context.Context, db *sql.DB) contract.Operation {
	t.Helper()
	var id, state string
	var body []byte
	if err := db.QueryRowContext(ctx, "SELECT id,state,document FROM operations WHERE actor=? AND idempotency_key=?", artifactPersistenceActor, artifactPersistenceKey).Scan(&id, &state, &body); err != nil {
		t.Fatal(err)
	}
	var op contract.Operation
	if err := json.Unmarshal(body, &op); err != nil || op.ID != id || op.State != state {
		t.Fatalf("journal row and operation document disagree: %+v %v", op, err)
	}
	return op
}

type artifactPersistenceFile struct {
	info   os.FileInfo
	digest [sha256.Size]byte
}

func artifactPersistenceSnapshot(t *testing.T, paths ...string) map[string]artifactPersistenceFile {
	t.Helper()
	result := make(map[string]artifactPersistenceFile, len(paths))
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("artifact fixture file unavailable: %v", err)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		result[path] = artifactPersistenceFile{info: info, digest: sha256.Sum256(body)}
	}
	return result
}

func artifactPersistenceUnchanged(t *testing.T, before map[string]artifactPersistenceFile) {
	t.Helper()
	for path, previous := range before {
		current := artifactPersistenceSnapshot(t, path)[path]
		if current.digest != previous.digest || !os.SameFile(current.info, previous.info) || current.info.Mode() != previous.info.Mode() || !current.info.ModTime().Equal(previous.info.ModTime()) {
			t.Fatalf("recovery/retry changed a retained artifact fixture file: %q", filepath.Base(path))
		}
	}
}

func artifactPersistenceAssertFenced(t *testing.T, ctx context.Context, b *Broker, o ArtifactOptions, target Target, original contract.Operation, before map[string]artifactPersistenceFile, journalDir string) {
	t.Helper()
	got, err := b.GetOperation(ctx, original.ID)
	if err != nil || got.ID != original.ID || got.State != "unknown" || got.BodyDigest != original.BodyDigest {
		t.Fatalf("durable pending operation not recovered as unknown: %+v %v", got, err)
	}
	same, err := b.Run(ctx, artifactPersistenceKey, artifactPersistenceActor, artifactLinuxRequest(o, target, Install, "v1"))
	if err != nil || same.ID != original.ID || same.State != "unknown" {
		t.Fatalf("same key did not retain the unknown operation: %+v %v", same, err)
	}
	if _, err = b.Run(ctx, "artifact-new-key-123456", artifactPersistenceActor, artifactLinuxRequest(o, target, Update, "v2")); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("unknown target admitted a fresh update: %v", err)
	}
	artifactPersistenceUnchanged(t, before)
	v2 := filepath.Join(o.ScopeRoot, artifactDirectory, target.ID, "v2-"+o.Pins["v2"].SHA256+".artifact")
	if _, err = os.Lstat(v2); !os.IsNotExist(err) {
		t.Fatalf("fresh-key retry staged an update: %v", err)
	}
	db := artifactPersistenceDB(t, ctx, journalDir)
	var count int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM operations").Scan(&count); err != nil || count != 1 {
		t.Fatalf("recovery/retry created another operation: count=%d err=%v", count, err)
	}
	if durable := artifactPersistenceOperation(t, ctx, db); durable.State != "unknown" || durable.ID != original.ID {
		t.Fatalf("unknown fence was not durable: %+v", durable)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestArtifactDurablePersistenceFailures(t *testing.T) {
	if inputPath := os.Getenv("SMARTDNS_ARTIFACT_FSIZE_INPUT"); inputPath != "" {
		artifactPersistenceReceiptLimit(t, artifactPersistenceReadInput(t, inputPath))
		return
	}
	t.Run("terminal journal write", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		o, target := artifactLinuxOptions(t)
		m, err := NewArtifactManager(o)
		if err != nil {
			t.Fatal(err)
		}
		defer m.Shutdown(context.Background())
		dir := filepath.Join(t.TempDir(), "journal")
		options := Options{JournalDir: dir, Manager: m, Targets: []Target{target}, OperationTimeout: 3 * time.Second}
		b, err := Open(ctx, options)
		if err != nil {
			t.Fatal(err)
		}
		defer b.Shutdown(context.Background())
		db := artifactPersistenceDB(t, ctx, dir)
		// A real SQLite write failure, after the queued->running intent commits.
		// The trigger exists only in this synthetic DB and is not a migration.
		_, err = db.ExecContext(ctx, `CREATE TRIGGER artifact_deny_terminal BEFORE UPDATE OF state ON operations
WHEN OLD.state='running' AND NEW.state IN ('succeeded','unknown','failed')
BEGIN SELECT RAISE(ABORT,'artifact fixture terminal write failure'); END`)
		if err != nil {
			t.Fatal(err)
		}
		op, err := b.Run(ctx, artifactPersistenceKey, artifactPersistenceActor, artifactLinuxRequest(o, target, Install, "v1"))
		if err == nil || !strings.Contains(err.Error(), "artifact fixture terminal write failure") || op.State != "unknown" {
			t.Fatalf("terminal SQL failure reported success or another failure: %+v %v", op, err)
		}
		path, receipt, err := m.ActivatedArtifact(ctx, target)
		if err != nil || !receipt.Active || receipt.Version != "v1" || receipt.SHA256 != o.Pins["v1"].SHA256 {
			t.Fatalf("expected real activation before journal failure: %+v %v", receipt, err)
		}
		before := artifactPersistenceSnapshot(t, path, filepath.Join(o.ScopeRoot, artifactDirectory, target.ID, "receipt.json"))
		persisted := artifactPersistenceOperation(t, ctx, db)
		if persisted.ID != op.ID || persisted.State != "running" || persisted.BodyDigest != op.BodyDigest {
			t.Fatalf("failed terminal write did not retain durable running intent: %+v", persisted)
		}
		if _, err = b.Run(ctx, "artifact-poison-key-1234", artifactPersistenceActor, artifactLinuxRequest(o, target, Update, "v2")); err == nil {
			t.Fatal("poisoned broker admitted another effect")
		}
		artifactPersistenceUnchanged(t, before)
		if err = b.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		if err = m.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, "DROP TRIGGER artifact_deny_terminal"); err != nil {
			t.Fatal(err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
		reopenedManager, err := NewArtifactManager(o)
		if err != nil {
			t.Fatal(err)
		}
		defer reopenedManager.Shutdown(context.Background())
		options.Manager = reopenedManager
		reopened, err := Open(ctx, options)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Shutdown(context.Background())
		artifactPersistenceAssertFenced(t, ctx, reopened, o, target, persisted, before, dir)
	})
	t.Run("receipt file size limit", func(t *testing.T) {
		o, target := artifactLinuxOptions(t)
		inputPath := artifactPersistenceWriteInput(t, artifactPersistenceInput{Options: o, Target: target})
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		child := exec.CommandContext(ctx, executable, "-test.run=^TestArtifactDurablePersistenceFailures$", "-test.timeout=15s", "-test.v")
		child.Dir = o.ScopeRoot
		child.Env = []string{"LANG=C", "SMARTDNS_ARTIFACT_FSIZE_INPUT=" + inputPath}
		child.WaitDelay = time.Second
		var output artifactCrashOutput
		child.Stdout, child.Stderr = &output, &output
		if err = child.Run(); err != nil {
			t.Fatalf("bounded receipt-write helper failed: %v\n%s", err, output.String())
		}
		if !strings.Contains(output.String(), "ARTIFACT_RECEIPT_EFBIG_CONFIRMED") {
			t.Fatal("receipt helper did not confirm the actual filesystem write failure")
		}
		m, err := NewArtifactManager(o)
		if err != nil {
			t.Fatal(err)
		}
		defer m.Shutdown(context.Background())
		if state, err := m.Observe(ctx, target); err != nil || state != "not_installed" {
			t.Fatalf("failed receipt activation survived as success: %s %v", state, err)
		}
	})
}

func artifactPersistenceReceiptLimit(t *testing.T, input artifactPersistenceInput) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	m, err := NewArtifactManager(input.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	r := artifactLinuxRequest(input.Options, input.Target, Install, "v1")
	if err = m.ExecuteRequest(ctx, input.Target, r); err != nil {
		t.Fatal(err)
	}
	path, receipt, err := m.ActivatedArtifact(ctx, input.Target)
	if err != nil || !receipt.Active {
		t.Fatalf("receipt helper initial real activation: %+v %v", receipt, err)
	}
	if err = m.ExecuteRequest(ctx, input.Target, artifactLinuxRequest(input.Options, input.Target, Uninstall, "v1")); err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(input.Options.ScopeRoot, artifactDirectory, input.Target.ID, "receipt.json")
	before := artifactPersistenceSnapshot(t, path, receiptPath)
	var original syscall.Rlimit
	if err = syscall.Getrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
		t.Fatal(err)
	}
	limited := original
	limited.Cur = 0
	// Only this subprocess changes its limit. The staged file already exists,
	// so Install reaches the actual receipt Write rather than a stage write.
	signal.Ignore(syscall.SIGXFSZ)
	if err = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limited); err != nil {
		t.Fatal(err)
	}
	defer syscall.Setrlimit(syscall.RLIMIT_FSIZE, &original)
	executeErr := m.ExecuteRequest(ctx, input.Target, r)
	if err = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(executeErr, syscall.EFBIG) {
		t.Fatalf("receipt persistence did not return the real EFBIG write failure: %v", executeErr)
	}
	if state, err := m.Observe(ctx, input.Target); err == nil || state != "unknown" {
		t.Fatalf("uncertain receipt write observed success: %s %v", state, err)
	}
	if path, _, err := m.ActivatedArtifact(ctx, input.Target); err == nil || path != "" {
		t.Fatalf("uncertain receipt write advertised activation: %q %v", path, err)
	}
	artifactPersistenceUnchanged(t, before)
	body, err := os.ReadFile(receiptPath)
	if err != nil || contract.DecodeJSON(bytes.NewReader(body), &receipt) != nil || receipt.Active {
		t.Fatalf("failed write changed retained inactive receipt: %v", err)
	}
	t.Log("ARTIFACT_RECEIPT_EFBIG_CONFIRMED")
}
