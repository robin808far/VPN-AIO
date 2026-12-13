//go:build linux && cgo

package lifecycle

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

const artifactCrashReady = "ARTIFACT_ACTIVE_BEFORE_FINALIZATION\n"

type artifactCrashOutput struct {
	mu   sync.Mutex
	body bytes.Buffer
}

func (o *artifactCrashOutput) Write(body []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if remaining := (16 << 10) - o.body.Len(); remaining > 0 {
		_, _ = o.body.Write(body[:min(remaining, len(body))])
	}
	return len(body), nil
}

func (o *artifactCrashOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.body.String()
}

// This wrapper retains actual Broker.Run and the real filesystem manager. It
// pauses only after the activation receipt is durable, before Run finalizes.
type artifactCrashManager struct {
	*ArtifactManager
	ready io.Writer
}

func (m *artifactCrashManager) ExecuteRequest(ctx context.Context, target Target, request Request) error {
	if err := m.ArtifactManager.ExecuteRequest(ctx, target, request); err != nil {
		return err
	}
	_, receipt, err := m.ActivatedArtifact(ctx, target)
	if err != nil || request.Artifact == nil || !receipt.Active || receipt.Version != request.Artifact.Version || receipt.SHA256 != request.Artifact.SHA256 {
		return errors.New("crash helper did not activate the exact requested artifact")
	}
	if _, err = io.WriteString(m.ready, artifactCrashReady); err != nil {
		return err
	}
	<-ctx.Done() // bounded by Broker.OperationTimeout; parent kills this helper
	return ctx.Err()
}

func artifactCrashHelper(t *testing.T, input artifactPersistenceInput) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ready := os.NewFile(3, "artifact-owned-ready-pipe")
	if ready == nil {
		t.Fatal("artifact readiness pipe unavailable")
	}
	defer ready.Close()
	m, err := NewArtifactManager(input.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	b, err := Open(ctx, Options{JournalDir: input.JournalDir, Manager: &artifactCrashManager{ArtifactManager: m, ready: ready}, Targets: []Target{input.Target}, OperationTimeout: 12 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown(context.Background())
	op, err := b.Run(ctx, artifactPersistenceKey, artifactPersistenceActor, artifactLinuxRequest(input.Options, input.Target, Install, "v1"))
	t.Fatalf("crash helper returned before the retained owner was killed: state=%s err=%v", op.State, err)
}

func TestArtifactOwnerCrashFencesWithoutReplay(t *testing.T) {
	if inputPath := os.Getenv("SMARTDNS_ARTIFACT_CRASH_INPUT"); inputPath != "" {
		artifactCrashHelper(t, artifactPersistenceReadInput(t, inputPath))
		return
	}
	o, target := artifactLinuxOptions(t)
	input := artifactPersistenceInput{Options: o, Target: target, JournalDir: filepath.Join(t.TempDir(), "journal")}
	inputPath := artifactPersistenceWriteInput(t, input)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	readyR, readyW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer readyR.Close()
	defer readyW.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, executable, "-test.run=^TestArtifactOwnerCrashFencesWithoutReplay$", "-test.timeout=18s")
	child.Dir = o.ScopeRoot
	child.Env = []string{"LANG=C", "SMARTDNS_ARTIFACT_CRASH_INPUT=" + inputPath}
	child.ExtraFiles = []*os.File{readyW}
	child.WaitDelay = time.Second
	var output artifactCrashOutput
	child.Stdout, child.Stderr = &output, &output
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	_ = readyW.Close()
	done := make(chan struct{})
	var waitErr error // accessed only after done closes; Wait is called once
	go func() { waitErr = child.Wait(); close(done) }()
	t.Cleanup(func() {
		select {
		case <-done:
			return
		default:
		}
		_ = child.Process.Kill() // retained helper handle, never name/PID discovery
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("artifact helper did not complete Wait after kill")
		}
	})
	type readiness struct {
		line string
		err  error
	}
	ready := make(chan readiness, 1)
	go func() {
		line, err := bufio.NewReader(io.LimitReader(readyR, 4096)).ReadString('\n')
		ready <- readiness{line: line, err: err}
	}()
	select {
	case result := <-ready:
		if result.err != nil || result.line != artifactCrashReady {
			t.Fatalf("artifact helper readiness: %q %v\n%s", result.line, result.err, output.String())
		}
	case <-done:
		t.Fatalf("artifact helper exited before activation: %v\n%s", waitErr, output.String())
	case <-time.After(5 * time.Second):
		t.Fatal("artifact helper activation readiness timed out")
	}
	db := artifactPersistenceDB(t, ctx, input.JournalDir)
	original := artifactPersistenceOperation(t, ctx, db)
	if original.State != "running" || original.TargetID != target.ID || original.Action != string(Install) {
		t.Fatalf("helper had no durable running install intent: %+v", original)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(o.ScopeRoot, artifactDirectory, target.ID, "v1-"+o.Pins["v1"].SHA256+".artifact")
	receiptPath := filepath.Join(o.ScopeRoot, artifactDirectory, target.ID, "receipt.json")
	before := artifactPersistenceSnapshot(t, path, receiptPath)
	if duplicate, err := NewArtifactManager(o); err == nil {
		duplicate.Shutdown(context.Background())
		t.Fatal("live helper did not retain artifact/runtime ownership")
	}
	if journal, err := store.OpenJournal(ctx, input.JournalDir); !errors.Is(err, store.ErrOwned) {
		if journal != nil {
			journal.Close()
		}
		t.Fatalf("live helper did not retain journal ownership: %v", err)
	}
	if err = child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
		var exit *exec.ExitError
		if !errors.As(waitErr, &exit) {
			t.Fatalf("helper did not die by SIGKILL: %v", waitErr)
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
			t.Fatalf("helper exit was not the injected owner crash: %v", waitErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("artifact helper was not reaped after SIGKILL")
	}
	db = artifactPersistenceDB(t, ctx, input.JournalDir)
	if persisted := artifactPersistenceOperation(t, ctx, db); persisted.State != "running" || persisted.ID != original.ID {
		t.Fatalf("crash fixture finalized without its owner: %+v", persisted)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	activated, receipt, err := m.ActivatedArtifact(ctx, target)
	if err != nil || activated != path || !receipt.Active || receipt.SHA256 != o.Pins["v1"].SHA256 {
		t.Fatalf("crash lost the actual pinned activation: %+v %v", receipt, err)
	}
	b, err := Open(ctx, Options{JournalDir: input.JournalDir, Manager: m, Targets: []Target{target}, OperationTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown(context.Background())
	artifactPersistenceAssertFenced(t, ctx, b, o, target, original, before, input.JournalDir)
}
