//go:build linux

package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func artifactLinuxOptions(t *testing.T) (ArtifactOptions, Target) {
	t.Helper()
	o := artifactPortableOptions(t)
	if err := os.Chmod(o.ScopeRoot, 0700); err != nil {
		t.Fatal(err)
	}
	for _, a := range o.Targets {
		if err := os.Mkdir(a.StateDir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, version := range []string{"v1", "v2"} {
		data := []byte("actual private fixture bytes for " + version)
		sum := sha256.Sum256(data)
		source := filepath.Join(o.ScopeRoot, "source-"+version)
		if err := os.WriteFile(source, data, 0600); err != nil {
			t.Fatal(err)
		}
		o.Pins[version] = ArtifactPin{SourceFile: source, Version: version, SHA256: hex.EncodeToString(sum[:]), APIMajor: 1, SchemaVersion: 1}
	}
	return o, artifactRequestTarget()
}

func artifactLinuxRequest(o ArtifactOptions, target Target, action Action, version string) Request {
	p := o.Pins[version]
	return Request{TargetID: target.ID, Action: action, Artifact: &ArtifactRequest{Version: version, SHA256: p.SHA256}}
}

func TestArtifactFixtureStagesUpdatesAndRetainsData(t *testing.T) {
	o, target := artifactLinuxOptions(t)
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	var _ RequestManager = m
	j := &memoryJournal{}
	b := fixtureBroker(j, m, map[string]Target{target.ID: target})
	r := artifactLinuxRequest(o, target, Install, "v1")
	op, err := b.Run(t.Context(), "artifact-install-1234", "operator", r)
	if err != nil || op.State != "succeeded" {
		t.Fatalf("install: %+v %v", op, err)
	}
	path, receipt, err := m.ActivatedArtifact(t.Context(), target)
	if err != nil || receipt.Version != "v1" || receipt.SHA256 != o.Pins["v1"].SHA256 || receipt.TargetID != target.ID || !receipt.Active {
		t.Fatalf("activation readback: %q %+v %v", path, receipt, err)
	}
	got, err := os.ReadFile(path)
	want, sourceErr := os.ReadFile(o.Pins["v1"].SourceFile)
	if err != nil || sourceErr != nil || !bytes.Equal(got, want) || receipt.Bytes != int64(len(want)) {
		t.Fatalf("staged bytes differ: %v %v", err, sourceErr)
	}
	before, _ := os.Stat(path)
	duplicate, err := b.Run(t.Context(), "artifact-install-1234", "operator", r)
	after, _ := os.Stat(path)
	if err != nil || duplicate.ID != op.ID || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("duplicate changed artifact: %+v %v", duplicate, err)
	}
	// Direct manager calls below exercise file effects. Production actions use
	// one canonical durable Broker journal for every manager generation.
	keyFile := filepath.Join(o.Targets[target.ID].StateDir, "retained.key")
	if err := os.WriteFile(keyFile, []byte("retained fixture data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, Update, "v2")); err != nil {
		t.Fatal(err)
	}
	newPath, updated, err := m.ActivatedArtifact(t.Context(), target)
	if err != nil || updated.Version != "v2" || newPath == path {
		t.Fatalf("update: %q %+v %v", newPath, updated, err)
	}
	if err = m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, Uninstall, "v2")); err != nil {
		t.Fatal(err)
	}
	if state, err := m.Observe(t.Context(), target); err != nil || state != "not_installed" {
		t.Fatalf("uninstall observation: %s %v", state, err)
	}
	if p, _, err := m.ActivatedArtifact(t.Context(), target); err == nil || p != "" {
		t.Fatalf("inactive artifact advertised: %q %v", p, err)
	}
	for _, retained := range []string{path, newPath, keyFile} {
		if _, err := os.Stat(retained); err != nil {
			t.Fatalf("uninstall deleted retained file %q: %v", retained, err)
		}
	}
}

func TestArtifactFixtureRejectsChangedDigestBeforeJournal(t *testing.T) {
	o, target := artifactLinuxOptions(t)
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	if err = os.WriteFile(o.Pins["v1"].SourceFile, []byte("changed source bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	j := &memoryJournal{}
	b := fixtureBroker(j, m, map[string]Target{target.ID: target})
	if _, err = b.Run(t.Context(), "artifact-install-1234", "operator", artifactLinuxRequest(o, target, Install, "v1")); err == nil || j.key != "" {
		t.Fatalf("digest mismatch journaled: %q %v", j.key, err)
	}
	if state, err := m.Observe(t.Context(), target); err != nil || state != "not_installed" {
		t.Fatalf("digest mismatch activated artifact: %s %v", state, err)
	}
}

func TestArtifactFixtureRefusesLiveRuntimeAndHoldsOwnership(t *testing.T) {
	o, target := artifactLinuxOptions(t)
	state := o.Targets[target.ID].StateDir
	lock, err := os.OpenFile(filepath.Join(state, "owner.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err = lock.WriteString("runtime-v1\n"); err != nil {
		t.Fatal(err)
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if m, err := NewArtifactManager(o); err == nil {
		m.Shutdown(context.Background())
		t.Fatal("live runtime target adopted")
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		t.Fatal("artifact manager released runtime lifetime lock")
	}
	if second, err := NewArtifactManager(o); err == nil {
		second.Shutdown(context.Background())
		t.Fatal("duplicate fixture owner admitted")
	}
	if err = m.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("runtime lock not released: %v", err)
	}
	if err = m.Validate(target, Install); err == nil {
		t.Fatal("closed manager admitted install")
	}
}

func TestArtifactFixtureObservationVerifiesReceiptAndBytes(t *testing.T) {
	for _, mutation := range []string{"bytes", "target", "version", "digest", "path", "malformed", "symlink"} {
		t.Run(mutation, func(t *testing.T) {
			o, target := artifactLinuxOptions(t)
			m, err := NewArtifactManager(o)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Shutdown(context.Background())
			if err = m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, Install, "v1")); err != nil {
				t.Fatal(err)
			}
			path, receipt, err := m.ActivatedArtifact(t.Context(), target)
			if err != nil {
				t.Fatal(err)
			}
			receiptPath := filepath.Join(o.ScopeRoot, ".smartdns-artifacts", target.ID, "receipt.json")
			switch mutation {
			case "bytes":
				if err = os.Chmod(path, 0700); err == nil {
					err = os.WriteFile(path, []byte("bad bytes"), 0500)
				}
			case "symlink":
				if err = os.Remove(receiptPath); err == nil {
					err = os.Symlink(o.Pins["v1"].SourceFile, receiptPath)
				}
			case "malformed":
				err = os.WriteFile(receiptPath, []byte(`{"format":1,"format":1}`), 0600)
			default:
				switch mutation {
				case "target":
					receipt.TargetID = "b8229940-1234-4234-9234-123456789abc"
				case "version":
					receipt.Version = "v2"
				case "digest":
					receipt.SHA256 = strings.Repeat("b", 64)
				case "path":
					receipt.Path = o.Pins["v1"].SourceFile
				}
				body, marshalErr := json.Marshal(receipt)
				if marshalErr != nil {
					t.Fatal(marshalErr)
				}
				err = os.WriteFile(receiptPath, body, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if state, err := m.Observe(t.Context(), target); err == nil || state != "unknown" {
				t.Fatalf("tampered receipt/bytes observed installed: %s %v", state, err)
			}
			if err := m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, Uninstall, "v1")); err == nil {
				t.Fatal("malformed/foreign activation deactivated")
			}
		})
	}
}

func TestArtifactFixtureRejectsUnsafePathsAndUnsupportedActions(t *testing.T) {
	for _, mutation := range []string{"public scope", "source symlink", "state symlink", "purpose", "foreign owner"} {
		t.Run(mutation, func(t *testing.T) {
			o, target := artifactLinuxOptions(t)
			switch mutation {
			case "public scope":
				if err := os.Chmod(o.ScopeRoot, 0755); err != nil {
					t.Fatal(err)
				}
			case "source symlink":
				p := o.Pins["v1"]
				if err := os.Symlink(o.Pins["v2"].SourceFile, p.SourceFile+".link"); err != nil {
					t.Fatal(err)
				}
				p.SourceFile += ".link"
				o.Pins["v1"] = p
			case "state symlink":
				a := o.Targets[target.ID]
				if err := os.Symlink(a.StateDir, a.StateDir+".link"); err != nil {
					t.Fatal(err)
				}
				a.StateDir += ".link"
				o.Targets[target.ID] = a
			case "purpose":
				if err := os.WriteFile(filepath.Join(o.Targets[target.ID].StateDir, "owner.lock"), []byte("journal-v1\n"), 0600); err != nil {
					t.Fatal(err)
				}
			case "foreign owner":
				if os.Geteuid() != 0 {
					t.Skip("chown requires root fixture")
				}
				if err := os.Chown(o.Pins["v1"].SourceFile, 65534, 65534); err != nil {
					t.Fatal(err)
				}
			}
			if m, err := NewArtifactManager(o); err == nil {
				m.Shutdown(context.Background())
				t.Fatal("unsafe fixture accepted")
			}
		})
	}
	o, target := artifactLinuxOptions(t)
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	for _, action := range []Action{Start, Stop, Restart, "install;exec"} {
		if m.Validate(target, action) == nil || m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, action, "v1")) == nil {
			t.Errorf("unsupported action %q admitted", action)
		}
	}
	delete(o.Targets, target.ID)
	delete(o.Pins, "v1")
	if err := m.ExecuteRequest(t.Context(), target, Request{TargetID: target.ID, Action: Install, Artifact: &ArtifactRequest{Version: "v1", SHA256: artifactLinuxPin(t, filepath.Join(o.ScopeRoot, "source-v1"))}}); err != nil {
		t.Fatalf("caller mutated immutable inventory: %v", err)
	}
}

func artifactLinuxPin(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func TestArtifactFixtureJournalFailureNeverReturnsSuccess(t *testing.T) {
	o, target := artifactLinuxOptions(t)
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	b := fixtureBroker(&terminalFailureJournal{}, m, map[string]Target{target.ID: target})
	op, err := b.Run(t.Context(), "artifact-install-1234", "operator", artifactLinuxRequest(o, target, Install, "v1"))
	if err == nil || op.State != "unknown" {
		t.Fatalf("post-effect persistence failure: %+v %v", op, err)
	}
	if _, err = b.Run(t.Context(), "new-artifact-key-1234", "operator", artifactLinuxRequest(o, target, Install, "v1")); err == nil {
		t.Fatal("poisoned broker replayed effect")
	}
}

func TestArtifactFixtureReceiptRequiresEveryFieldOnReopen(t *testing.T) {
	for _, field := range []string{"format", "targetId", "role", "scopeRoot", "stateDir", "uid", "version", "sha256", "apiMajor", "schemaVersion", "path", "bytes", "active"} {
		t.Run(field, func(t *testing.T) {
			o, target := artifactLinuxOptions(t)
			m, err := NewArtifactManager(o)
			if err != nil {
				t.Fatal(err)
			}
			if err = m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, Install, "v1")); err != nil {
				t.Fatal(err)
			}
			if err = m.Shutdown(t.Context()); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(o.ScopeRoot, ".smartdns-artifacts", target.ID, "receipt.json")
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err = json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			delete(fields, field)
			body, err = json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, body, 0600); err != nil {
				t.Fatal(err)
			}
			if other, err := NewArtifactManager(o); err == nil {
				other.Shutdown(context.Background())
				t.Fatal("incomplete activation receipt accepted on reopen")
			}
		})
	}
}

func TestArtifactFixtureRejectsOversizedSource(t *testing.T) {
	o, _ := artifactLinuxOptions(t)
	o.MaxBytes = 8
	if m, err := NewArtifactManager(o); err == nil {
		m.Shutdown(context.Background())
		t.Fatal("oversized source accepted")
	}
}
