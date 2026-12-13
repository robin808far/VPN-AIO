//go:build linux && cgo

package lifecycle

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

const artifactInterruptionReady = "ARTIFACT_STAGED_BEFORE_RECEIPT_COMMIT\n"

// Only the context passed into the real executor is wrapped. In writeReceipt,
// Err is checked after writing/fsyncing/closing the candidate receipt and before
// its rename. Requiring that candidate and the published artifact avoids a
// timing-dependent kill during copy. This tests process death, not power loss.
type artifactInterruptionContext struct {
	context.Context
	artifact, receipt string
	previous, next    []byte
	ready             io.Writer
	once              sync.Once
	signalErr         error
}

func (c *artifactInterruptionContext) Err() error {
	if err := c.Context.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(c.artifact); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	candidates, err := filepath.Glob(filepath.Join(filepath.Dir(c.receipt), ".receipt-*"))
	if err != nil || len(candidates) == 0 {
		return err
	}
	if len(candidates) != 1 {
		return errors.New("interruption fixture requires one pending receipt")
	}
	body, err := os.ReadFile(candidates[0])
	if err != nil || !bytes.Equal(body, c.next) {
		return errors.New("interruption fixture did not reach the exact candidate receipt")
	}
	body, err = os.ReadFile(c.receipt)
	if c.previous == nil {
		if !os.IsNotExist(err) {
			return errors.New("install receipt appeared before the interruption boundary")
		}
	} else if err != nil || !bytes.Equal(body, c.previous) {
		return errors.New("update changed the active receipt before the interruption boundary")
	}
	c.once.Do(func() { _, c.signalErr = io.WriteString(c.ready, artifactInterruptionReady) })
	if c.signalErr != nil {
		return c.signalErr
	}
	<-c.Context.Done() // bounded by the actual Broker timeout; parent kills first
	return c.Context.Err()
}

type artifactInterruptionManager struct {
	*ArtifactManager
	options ArtifactOptions
	ready   io.Writer
}

func (m *artifactInterruptionManager) ExecuteRequest(ctx context.Context, target Target, request Request) error {
	pin := m.options.Pins[request.Artifact.Version]
	dir := filepath.Join(m.options.ScopeRoot, artifactDirectory, target.ID)
	path := filepath.Join(dir, pin.Version+"-"+pin.SHA256+".artifact")
	source, err := os.ReadFile(pin.SourceFile)
	if err != nil {
		return err
	}
	receipt := ArtifactReceipt{Format: 1, TargetID: target.ID, Role: target.Role,
		ScopeRoot: m.options.ScopeRoot, StateDir: m.options.Targets[target.ID].StateDir,
		UID: uint32(os.Geteuid()), Version: pin.Version, SHA256: pin.SHA256,
		APIMajor: pin.APIMajor, SchemaVersion: pin.SchemaVersion, Path: path,
		Bytes: int64(len(source)), Active: true}
	next, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	receiptPath := filepath.Join(dir, "receipt.json")
	previous, err := os.ReadFile(receiptPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	paused := &artifactInterruptionContext{Context: ctx, artifact: path, receipt: receiptPath,
		previous: previous, next: next, ready: m.ready}
	return m.ArtifactManager.ExecuteRequest(paused, target, request)
}

func artifactInterruptionSeedState(t *testing.T, ctx context.Context, o ArtifactOptions, target Target) {
	t.Helper()
	state := o.Targets[target.ID].StateDir
	s, err := store.OpenRuntime(ctx, state)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.BindIdentity(ctx, target.ID, target.Role); err != nil {
		t.Fatal(err)
	}
	node := contract.Node{ID: target.ID, Role: target.Role, Name: "retained fixture inventory",
		Endpoint: "https://127.0.0.1:19443", TrustRef: "retained-fixture-trust", Revision: 1}
	if err = s.CreateNode(ctx, node); err != nil {
		t.Fatal(err)
	}
	if err = s.SetConfig(ctx, store.ConfigRevision{SchemaVersion: 1, Revision: 2, Maintenance: true}, 1); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"retained.key":   "synthetic fixture key; never used as a credential",
		"bootstrap.json": `{"fixture":"retained configuration"}`,
	} {
		if err = os.WriteFile(filepath.Join(state, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// Include filenames as well as inode/mode/mtime/digest: reopen may neither
// silently remove residue nor add runtime files. SQLite was cleanly closed.
func artifactInterruptionSnapshot(t *testing.T, dirs ...string) map[string]artifactPersistenceFile {
	t.Helper()
	var paths []string
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !entry.IsDir() {
				paths = append(paths, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return artifactPersistenceSnapshot(t, paths...)
}

func artifactInterruptionUnchanged(t *testing.T, before map[string]artifactPersistenceFile, dirs ...string) {
	t.Helper()
	after := artifactInterruptionSnapshot(t, dirs...)
	if len(after) != len(before) {
		t.Fatalf("artifact/runtime file set changed: before=%d after=%d", len(before), len(after))
	}
	for path := range after {
		if _, exists := before[path]; !exists {
			t.Fatalf("unexpected artifact/runtime file appeared: %q", filepath.Base(path))
		}
	}
	artifactPersistenceUnchanged(t, before)
}

func artifactInterruptionAssertActivation(t *testing.T, ctx context.Context, m *ArtifactManager, o ArtifactOptions, target Target, version string) {
	t.Helper()
	wantState := "installed"
	if version == "" {
		wantState = "not_installed"
	}
	if state, err := m.Observe(ctx, target); err != nil || state != wantState {
		t.Fatalf("activation state: want=%s got=%s err=%v", wantState, state, err)
	}
	path, receipt, err := m.ActivatedArtifact(ctx, target)
	if version == "" {
		if err == nil || path != "" || receipt.Active {
			t.Fatalf("uncommitted/inactive artifact advertised: %q %+v %v", path, receipt, err)
		}
		return
	}
	pin := o.Pins[version]
	wantPath := filepath.Join(o.ScopeRoot, artifactDirectory, target.ID, version+"-"+pin.SHA256+".artifact")
	if err != nil || path != wantPath || !receipt.Active || receipt.TargetID != target.ID || receipt.Version != version || receipt.SHA256 != pin.SHA256 || artifactLinuxPin(t, path) != pin.SHA256 {
		t.Fatalf("wrong pinned activation: %q %+v %v", path, receipt, err)
	}
}

func artifactInterruptionHelper(t *testing.T, input artifactPersistenceInput, action Action) {
	t.Helper()
	if action != Install && action != Update {
		t.Fatal("invalid interruption helper action")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ready := os.NewFile(3, "artifact-interruption-ready")
	if ready == nil {
		t.Fatal("interruption readiness pipe unavailable")
	}
	defer ready.Close()
	m, err := NewArtifactManager(input.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	b, err := Open(ctx, Options{JournalDir: input.JournalDir,
		Manager: &artifactInterruptionManager{ArtifactManager: m, options: input.Options, ready: ready},
		Targets: []Target{input.Target}, OperationTimeout: 12 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown(context.Background())
	op, err := b.Run(ctx, artifactPersistenceKey, artifactPersistenceActor, artifactLinuxRequest(input.Options, input.Target, action, "v2"))
	t.Fatalf("interruption helper returned before its owner was killed: state=%s err=%v", op.State, err)
}

func TestArtifactInterruptedBeforeReceiptCommit(t *testing.T) {
	if inputPath := os.Getenv("SMARTDNS_ARTIFACT_INTERRUPTION_INPUT"); inputPath != "" {
		artifactInterruptionHelper(t, artifactPersistenceReadInput(t, inputPath), Action(os.Getenv("SMARTDNS_ARTIFACT_INTERRUPTION_ACTION")))
		return
	}
	for _, action := range []Action{Install, Update} {
		t.Run(string(action), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			o, target := artifactLinuxOptions(t)
			artifactInterruptionSeedState(t, ctx, o, target)
			stateDir := o.Targets[target.ID].StateDir
			m, err := NewArtifactManager(o)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
			oldVersion := ""
			if action == Update {
				oldVersion = "v1"
				if err = m.ExecuteRequest(ctx, target, artifactLinuxRequest(o, target, Install, oldVersion)); err != nil {
					t.Fatal(err)
				}
			}
			if err = m.Shutdown(ctx); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(o.ScopeRoot, artifactDirectory, target.ID)
			receiptPath := filepath.Join(dir, "receipt.json")
			// This explicit partial residue is not a claim to have killed mid-copy.
			// Its private .stage-* filename must never cause promotion or cleanup.
			partial := filepath.Join(dir, ".stage-"+target.ID)
			source, err := os.ReadFile(o.Pins["v2"].SourceFile)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(partial, source[:len(source)/2], 0700); err != nil {
				t.Fatal(err)
			}
			retained := artifactInterruptionSnapshot(t, dir, stateDir)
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
			child := exec.CommandContext(ctx, executable, "-test.run=^TestArtifactInterruptedBeforeReceiptCommit$", "-test.timeout=18s")
			child.Dir = o.ScopeRoot
			child.Env = []string{"LANG=C", "SMARTDNS_ARTIFACT_INTERRUPTION_INPUT=" + inputPath, "SMARTDNS_ARTIFACT_INTERRUPTION_ACTION=" + string(action)}
			child.ExtraFiles = []*os.File{readyW}
			child.WaitDelay = time.Second
			var output artifactCrashOutput
			child.Stdout, child.Stderr = &output, &output
			if err = child.Start(); err != nil {
				t.Fatal(err)
			}
			_ = readyW.Close()
			done := make(chan struct{})
			var waitErr error // read only after done; exactly one Wait owns reaping
			go func() { waitErr = child.Wait(); close(done) }()
			t.Cleanup(func() {
				select {
				case <-done:
					return
				default:
				}
				_ = child.Process.Kill() // exact retained handle, no process discovery
				select {
				case <-done:
				case <-time.After(3 * time.Second):
					t.Error("interrupted helper did not finish Wait after kill")
				}
			})
			ready := make(chan string, 1)
			go func() {
				line, _ := bufio.NewReader(io.LimitReader(readyR, 4096)).ReadString('\n')
				ready <- line
			}()
			select {
			case line := <-ready:
				if line != artifactInterruptionReady {
					t.Fatalf("pre-commit readiness: %q\n%s", line, output.String())
				}
			case <-done:
				t.Fatalf("helper exited before receipt boundary: %v\n%s", waitErr, output.String())
			case <-time.After(5 * time.Second):
				t.Fatalf("pre-commit readiness timed out\n%s", output.String())
			}
			artifactPersistenceUnchanged(t, retained)
			if action == Install {
				if _, err = os.Lstat(receiptPath); !os.IsNotExist(err) {
					t.Fatalf("interrupted install already committed a receipt: %v", err)
				}
			}
			staged := filepath.Join(dir, "v2-"+o.Pins["v2"].SHA256+".artifact")
			if artifactLinuxPin(t, staged) != o.Pins["v2"].SHA256 {
				t.Fatal("readiness did not follow a real pinned artifact stage")
			}
			if info, err := os.Lstat(staged); err != nil || info.Mode().Perm() != 0500 || info.Size() != int64(len(source)) {
				t.Fatalf("published stage has incorrect size/permissions: %v %v", info, err)
			}
			pending, err := filepath.Glob(filepath.Join(dir, ".receipt-*"))
			if err != nil || len(pending) != 1 {
				t.Fatalf("pre-commit candidate receipt missing: %v %v", pending, err)
			}
			before := artifactInterruptionSnapshot(t, dir, stateDir)
			db := artifactPersistenceDB(t, ctx, input.JournalDir)
			original := artifactPersistenceOperation(t, ctx, db)
			if original.State != "running" || original.TargetID != target.ID || original.Action != string(action) {
				t.Fatalf("crash had no durable running intent: %+v", original)
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}
			if err = child.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
				var exit *exec.ExitError
				if !errors.As(waitErr, &exit) {
					t.Fatalf("helper did not die by injected SIGKILL: %v", waitErr)
				}
				status, ok := exit.Sys().(syscall.WaitStatus)
				if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
					t.Fatalf("helper exit was not SIGKILL: %v", waitErr)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("interrupted helper was not reaped")
			}
			db = artifactPersistenceDB(t, ctx, input.JournalDir)
			if persisted := artifactPersistenceOperation(t, ctx, db); persisted.ID != original.ID || persisted.State != "running" || persisted.BodyDigest != original.BodyDigest {
				t.Fatalf("intent finalized before exclusive reopen: %+v", persisted)
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}
			m, err = NewArtifactManager(o)
			if err != nil {
				t.Fatal(err)
			}
			artifactInterruptionAssertActivation(t, ctx, m, o, target, oldVersion)
			artifactInterruptionUnchanged(t, before, dir, stateDir)
			b, err := Open(ctx, Options{JournalDir: input.JournalDir, Manager: m, Targets: []Target{target}, OperationTimeout: 3 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			defer b.Shutdown(context.Background())
			got, err := b.GetOperation(ctx, original.ID)
			if err != nil || got.State != "unknown" || got.ID != original.ID || got.BodyDigest != original.BodyDigest {
				t.Fatalf("interrupted intent was not fenced: %+v %v", got, err)
			}
			request := artifactLinuxRequest(o, target, action, "v2")
			same, err := b.Run(ctx, artifactPersistenceKey, artifactPersistenceActor, request)
			if err != nil || same.ID != original.ID || same.State != "unknown" {
				t.Fatalf("same key replayed or lost interrupted intent: %+v %v", same, err)
			}
			if _, err = b.Run(ctx, "artifact-interruption-fresh-key", artifactPersistenceActor, request); !errors.Is(err, store.ErrConflict) {
				t.Fatalf("unknown target accepted a fresh effect: %v", err)
			}
			artifactInterruptionAssertActivation(t, ctx, m, o, target, oldVersion)
			artifactInterruptionUnchanged(t, before, dir, stateDir)
			db = artifactPersistenceDB(t, ctx, input.JournalDir)
			var count int
			if err = db.QueryRowContext(ctx, "SELECT count(*) FROM operations").Scan(&count); err != nil || count != 1 {
				t.Fatalf("reopen/retry created another operation: count=%d err=%v", count, err)
			}
			if durable := artifactPersistenceOperation(t, ctx, db); durable.ID != original.ID || durable.State != "unknown" {
				t.Fatalf("unknown fence was not durable: %+v", durable)
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func artifactInterruptionUpdateLimit(t *testing.T, input artifactPersistenceInput) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	o, target := input.Options, input.Target
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	// Publish both versions through real operations, then explicitly select v1.
	// With v2 already staged, RLIMIT_FSIZE hits the receipt Write, not the copy.
	for _, step := range []struct {
		action  Action
		version string
	}{{Install, "v1"}, {Update, "v2"}, {Update, "v1"}} {
		if err = m.ExecuteRequest(ctx, target, artifactLinuxRequest(o, target, step.action, step.version)); err != nil {
			t.Fatal(err)
		}
	}
	path, originalReceipt, err := m.ActivatedArtifact(ctx, target)
	if err != nil || originalReceipt.Version != "v1" {
		t.Fatalf("update-limit fixture did not activate v1: %+v %v", originalReceipt, err)
	}
	dir, stateDir := filepath.Dir(path), o.Targets[target.ID].StateDir
	receiptPath := filepath.Join(dir, "receipt.json")
	before := artifactInterruptionSnapshot(t, dir, stateDir)
	var original syscall.Rlimit
	if err = syscall.Getrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
		t.Fatal(err)
	}
	limited := original
	limited.Cur = 0
	signal.Ignore(syscall.SIGXFSZ) // only this retained subprocess changes limits
	if err = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limited); err != nil {
		t.Fatal(err)
	}
	defer syscall.Setrlimit(syscall.RLIMIT_FSIZE, &original)
	executeErr := m.ExecuteRequest(ctx, target, artifactLinuxRequest(o, target, Update, "v2"))
	if err = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(executeErr, syscall.EFBIG) {
		t.Fatalf("update did not reach an actual EFBIG receipt write: %v", executeErr)
	}
	if state, err := m.Observe(ctx, target); err == nil || state != "unknown" {
		t.Fatalf("failed update reported a certain state: %s %v", state, err)
	}
	if path, _, err := m.ActivatedArtifact(ctx, target); err == nil || path != "" {
		t.Fatalf("uncertain manager advertised activation: %q %v", path, err)
	}
	artifactInterruptionUnchanged(t, before, dir, stateDir)
	if err = m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	m, err = NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	artifactInterruptionAssertActivation(t, ctx, m, o, target, "v1")
	artifactInterruptionUnchanged(t, before, dir, stateDir)
	// This is an explicit manager operation after reopen. It does not clear or
	// bypass an unknown Broker journal: this file-failure fixture has no journal.
	if err = m.ExecuteRequest(ctx, target, artifactLinuxRequest(o, target, Update, "v1")); err != nil {
		t.Fatalf("explicit rollback Update(v1) failed: %v", err)
	}
	_, rolledBack, err := m.ActivatedArtifact(ctx, target)
	if err != nil || rolledBack != originalReceipt {
		t.Fatalf("explicit rollback changed the pinned v1 receipt: %+v %v", rolledBack, err)
	}
	delete(before, receiptPath) // explicit rollback may replace only its receipt
	artifactPersistenceUnchanged(t, before)
	if after := artifactInterruptionSnapshot(t, dir, stateDir); len(after) != len(before)+1 {
		t.Fatal("explicit rollback changed the retained artifact/runtime file set")
	}
	t.Log("ARTIFACT_UPDATE_RECEIPT_EFBIG_AND_EXPLICIT_ROLLBACK_CONFIRMED")
}

func TestArtifactUpdateReceiptFailureRetainsPreviousAndAllowsExplicitRollback(t *testing.T) {
	if inputPath := os.Getenv("SMARTDNS_ARTIFACT_INTERRUPTION_FSIZE_INPUT"); inputPath != "" {
		artifactInterruptionUpdateLimit(t, artifactPersistenceReadInput(t, inputPath))
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	o, target := artifactLinuxOptions(t)
	artifactInterruptionSeedState(t, ctx, o, target)
	stateDir := o.Targets[target.ID].StateDir
	before := artifactInterruptionSnapshot(t, stateDir)
	inputPath := artifactPersistenceWriteInput(t, artifactPersistenceInput{Options: o, Target: target})
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(ctx, executable, "-test.run=^TestArtifactUpdateReceiptFailureRetainsPreviousAndAllowsExplicitRollback$", "-test.timeout=16s", "-test.v")
	child.Dir = o.ScopeRoot
	child.Env = []string{"LANG=C", "SMARTDNS_ARTIFACT_INTERRUPTION_FSIZE_INPUT=" + inputPath}
	child.WaitDelay = time.Second
	var output artifactCrashOutput
	child.Stdout, child.Stderr = &output, &output
	if err = child.Run(); err != nil {
		t.Fatalf("bounded real update-failure helper failed: %v\n%s", err, output.String())
	}
	if !strings.Contains(output.String(), "ARTIFACT_UPDATE_RECEIPT_EFBIG_AND_EXPLICIT_ROLLBACK_CONFIRMED") {
		t.Fatalf("helper did not confirm real update failure and rollback\n%s", output.String())
	}
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	artifactInterruptionAssertActivation(t, ctx, m, o, target, "v1")
	artifactInterruptionUnchanged(t, before, stateDir)
}

func TestArtifactUninstallRetainsActiveAndInactiveFiles(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	o, target := artifactLinuxOptions(t)
	artifactInterruptionSeedState(t, ctx, o, target)
	stateDir := o.Targets[target.ID].StateDir
	stateBefore := artifactInterruptionSnapshot(t, stateDir)
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	for _, step := range []struct {
		action  Action
		version string
	}{{Install, "v1"}, {Update, "v2"}} {
		if err = m.ExecuteRequest(ctx, target, artifactLinuxRequest(o, target, step.action, step.version)); err != nil {
			t.Fatal(err)
		}
	}
	path, active, err := m.ActivatedArtifact(ctx, target)
	if err != nil || !active.Active || active.Version != "v2" {
		t.Fatalf("uninstall fixture did not activate v2: %+v %v", active, err)
	}
	dir := filepath.Dir(path)
	receiptPath := filepath.Join(dir, "receipt.json")
	retained := artifactInterruptionSnapshot(t, dir, stateDir)
	delete(retained, receiptPath)
	request := artifactLinuxRequest(o, target, Uninstall, "v2")
	if err = m.ExecuteRequest(ctx, target, request); err != nil {
		t.Fatal(err)
	}
	inactive := active
	inactive.Active = false
	want, err := json.Marshal(inactive)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(receiptPath)
	if err != nil || !bytes.Equal(body, want) {
		t.Fatalf("uninstall changed fields other than activation: %v", err)
	}
	artifactInterruptionAssertActivation(t, ctx, m, o, target, "")
	artifactPersistenceUnchanged(t, retained)
	artifactInterruptionUnchanged(t, stateBefore, stateDir)
	before := artifactInterruptionSnapshot(t, dir, stateDir)
	if err = m.ExecuteRequest(ctx, target, request); err != nil {
		t.Fatalf("inactive uninstall failed: %v", err)
	}
	artifactInterruptionUnchanged(t, before, dir, stateDir)
	if err = m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	m, err = NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	artifactInterruptionAssertActivation(t, ctx, m, o, target, "")
	if err = m.ExecuteRequest(ctx, target, request); err != nil {
		t.Fatalf("reopened inactive uninstall failed: %v", err)
	}
	artifactInterruptionUnchanged(t, before, dir, stateDir)
	if err = m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	// An implicit daemon would retain this runtime ownership. Read the real
	// retained inventory/config after uninstall; no runtime start was requested.
	s, err := store.OpenRuntime(ctx, stateDir)
	if err != nil {
		t.Fatalf("uninstall/reopen left an unexpected runtime owner: %v", err)
	}
	defer s.Close()
	if node, err := s.GetNode(ctx, target.ID); err != nil || node.Name != "retained fixture inventory" || node.Revision != 1 {
		t.Fatalf("uninstall lost durable inventory: %+v %v", node, err)
	}
	if cfg, err := s.GetConfig(ctx); err != nil || cfg.Revision != 2 || !cfg.Maintenance {
		t.Fatalf("uninstall lost durable runtime configuration: %+v %v", cfg, err)
	}
}
