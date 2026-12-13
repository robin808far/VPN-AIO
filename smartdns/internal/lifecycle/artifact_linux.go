//go:build linux

package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

type artifactStateLock struct {
	file *os.File
	info os.FileInfo
}

type linuxArtifactManager struct {
	options     ArtifactOptions
	root        *os.Root
	scope       os.FileInfo
	scopeLock   *os.File
	processLock *os.File
	states      map[string]artifactStateLock
	expected    map[string]ArtifactReceipt
	gate        chan struct{}
	mu          sync.Mutex
	closed      bool
	uncertain   error // accessed only under gate; never cleared by observation
}

func newArtifactBackend(o ArtifactOptions) (artifactBackend, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = artifactMaxBytes
	}
	// Never retain the caller's maps or derive trusted pins from staged bytes.
	pins, targets := make(map[string]ArtifactPin, len(o.Pins)), make(map[string]ArtifactTarget, len(o.Targets))
	for version, p := range o.Pins {
		pins[version] = p
	}
	for id, target := range o.Targets {
		targets[id] = target
	}
	o.Pins, o.Targets = pins, targets
	if err := processPrivatePath(o.ScopeRoot, true, false); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(o.ScopeRoot)
	if err != nil {
		return nil, err
	}
	m := &linuxArtifactManager{options: o, root: root, states: map[string]artifactStateLock{}, expected: map[string]ArtifactReceipt{}, gate: make(chan struct{}, 1)}
	m.scope, err = root.Stat(".")
	if err != nil {
		root.Close()
		return nil, err
	}
	fail := func(err error) (artifactBackend, error) {
		for _, state := range m.states {
			err = errors.Join(err, state.file.Close())
		}
		if m.scopeLock != nil {
			err = errors.Join(err, m.scopeLock.Close())
		}
		if m.processLock != nil {
			err = errors.Join(err, m.processLock.Close())
		}
		return nil, errors.Join(err, root.Close())
	}
	// The same lifetime lock guards process generations and artifact mutation.
	// A stopped manager must drain and shut down before update or uninstall.
	m.processLock, err = processLockScope(o.ScopeRoot)
	if err != nil {
		return fail(err)
	}
	m.scopeLock, err = m.lock(".smartdns-artifact.lock")
	if err != nil {
		return fail(err)
	}
	ids := make([]string, 0, len(targets))
	for id := range targets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, id := range ids {
		a := targets[id]
		if err = m.private(a.StateDir, true); err != nil {
			return fail(err)
		}
		stateInfo, statErr := os.Lstat(a.StateDir)
		if statErr != nil {
			return fail(statErr)
		}
		lock, lockErr := m.lock(m.relative(filepath.Join(a.StateDir, "owner.lock")))
		if lockErr != nil {
			return fail(lockErr)
		}
		m.states[id] = artifactStateLock{file: lock, info: stateInfo}
		marker, readErr := io.ReadAll(io.LimitReader(lock, 64))
		if readErr != nil || len(marker) != 0 && string(marker) != "runtime-v1\n" {
			return fail(errors.New("unknown or incompatible runtime ownership marker"))
		}
		_, dbErr := m.root.Lstat(m.relative(filepath.Join(a.StateDir, "smartdns.db")))
		if len(marker) == 0 && !os.IsNotExist(dbErr) {
			return fail(errors.New("existing runtime data requires its runtime ownership marker"))
		}
		if err = m.checkState(ctx, a); err != nil {
			return fail(err)
		}
		if len(marker) == 0 {
			if _, err = lock.WriteAt([]byte("runtime-v1\n"), 0); err != nil {
				return fail(err)
			}
			if err = lock.Sync(); err != nil {
				return fail(err)
			}
			if err = m.syncDir(a.StateDir); err != nil {
				return fail(err)
			}
		}
	}
	for _, pin := range pins {
		file, _, openErr := m.verified(ctx, pin.SourceFile, pin, false)
		if openErr != nil {
			return fail(openErr)
		}
		if err = file.Close(); err != nil {
			return fail(err)
		}
	}
	if err = m.ensureDir(filepath.Join(o.ScopeRoot, artifactDirectory)); err != nil {
		return fail(err)
	}
	for _, id := range ids {
		a := targets[id]
		if err = m.ensureDir(m.targetDir(a.Target)); err != nil {
			return fail(err)
		}
		receipt, exists, readErr := m.readReceipt(ctx, a)
		if readErr != nil {
			return fail(readErr)
		}
		if exists {
			m.expected[id] = receipt
		}
	}
	return m, nil
}

func (m *linuxArtifactManager) relative(path string) string {
	rel, _ := filepath.Rel(m.options.ScopeRoot, path) // every caller uses validated inventory paths
	return rel
}

func (m *linuxArtifactManager) private(path string, directory bool) error {
	if path != m.options.ScopeRoot && !artifactChild(m.options.ScopeRoot, path) {
		return errors.New("artifact path outside private scope")
	}
	for p := path; ; p = filepath.Dir(p) {
		if err := processPrivatePath(p, p != path || directory, false); err != nil {
			return err
		}
		if p == m.options.ScopeRoot {
			break
		}
	}
	opened, err := m.root.Stat(".")
	current, pathErr := os.Lstat(m.options.ScopeRoot)
	if err != nil || pathErr != nil || !os.SameFile(opened, current) || !os.SameFile(opened, m.scope) {
		return errors.New("artifact scope was replaced")
	}
	return nil
}

func (m *linuxArtifactManager) openPrivate(path string, flags int) (*os.File, error) {
	if err := m.private(path, false); err != nil {
		return nil, err
	}
	f, err := m.root.OpenFile(m.relative(path), flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, statErr := f.Stat()
	current, pathErr := m.root.Lstat(m.relative(path))
	if statErr != nil || pathErr != nil || !os.SameFile(info, current) || !artifactPrivateFile(info) {
		f.Close()
		return nil, errors.New("artifact file changed or has foreign ownership")
	}
	return f, nil
}

func artifactPrivateFile(info os.FileInfo) bool {
	if info == nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 && info.Mode()&(os.ModeSetuid|os.ModeSetgid) == 0 && stat.Uid == uint32(os.Geteuid()) && stat.Nlink == 1
}

func (m *linuxArtifactManager) lock(rel string) (*os.File, error) {
	path := filepath.Join(m.options.ScopeRoot, rel)
	if err := m.private(filepath.Dir(path), true); err != nil {
		return nil, err
	}
	f, err := m.root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	created := err == nil
	if os.IsExist(err) {
		f, err = m.openPrivate(path, os.O_RDWR)
	}
	if err != nil {
		return nil, err
	}
	info, statErr := f.Stat()
	current, pathErr := m.root.Lstat(rel)
	if statErr != nil || pathErr != nil || !artifactPrivateFile(info) || !os.SameFile(info, current) {
		f.Close()
		return nil, errors.New("unsafe artifact/runtime lock")
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("artifact scope or runtime state has a live owner")
	}
	if created {
		if err = f.Sync(); err == nil {
			err = m.syncDir(filepath.Dir(path))
		}
		if err != nil {
			f.Close()
			return nil, err
		}
	}
	return f, nil
}

func (m *linuxArtifactManager) syncDir(path string) error {
	f, err := m.root.OpenFile(m.relative(path), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (m *linuxArtifactManager) ensureDir(path string) error {
	if err := m.private(filepath.Dir(path), true); err != nil {
		return err
	}
	err := m.root.Mkdir(m.relative(path), 0700)
	if err != nil && !os.IsExist(err) {
		return err
	}
	if err = m.private(path, true); err != nil {
		return err
	}
	if err = m.syncDir(path); err != nil {
		return err
	}
	return m.syncDir(filepath.Dir(path))
}

func (m *linuxArtifactManager) checkState(ctx context.Context, a ArtifactTarget) error {
	if err := m.private(a.StateDir, true); err != nil {
		return err
	}
	count := 0
	err := filepath.WalkDir(a.StateDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		count++
		if count > 1024 {
			return errors.New("artifact runtime state exceeds validation bound")
		}
		return m.private(path, entry.IsDir())
	})
	if err != nil {
		return err
	}
	// Crash residue may require SQLite recovery. This fixture never performs it
	// or reads an uncheckpointed main DB as if its schema were authoritative.
	for _, suffix := range []string{"-wal", "-journal"} {
		info, err := m.root.Lstat(m.relative(filepath.Join(a.StateDir, "smartdns.db"+suffix)))
		if err == nil && info.Size() != 0 {
			return errors.New("runtime recovery required before artifact management")
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return artifactCheckDatabase(ctx, a)
}

func (m *linuxArtifactManager) target(target Target) (ArtifactTarget, error) {
	a, ok := m.options.Targets[target.ID]
	if !ok || a.Target != target || !target.Owned || !target.Local {
		return ArtifactTarget{}, errors.New("invalid or unowned artifact target")
	}
	return a, nil
}

func (m *linuxArtifactManager) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case m.gate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed || m.uncertain != nil {
		<-m.gate
		return errors.Join(errors.New("artifact manager unavailable or uncertain"), m.uncertain)
	}
	return nil
}

func (m *linuxArtifactManager) release() { <-m.gate }

func (m *linuxArtifactManager) checkLocks(a ArtifactTarget) error {
	if err := m.private(m.options.ScopeRoot, true); err != nil {
		return err
	}
	for _, pair := range []struct {
		file *os.File
		path string
	}{
		{m.scopeLock, filepath.Join(m.options.ScopeRoot, ".smartdns-artifact.lock")},
		{m.processLock, filepath.Join(m.options.ScopeRoot, ".smartdns-process.lock")},
		{m.states[a.Target.ID].file, filepath.Join(a.StateDir, "owner.lock")},
	} {
		if pair.file == nil {
			return errors.New("artifact lifetime ownership unavailable")
		}
		opened, err := pair.file.Stat()
		current, pathErr := m.root.Lstat(m.relative(pair.path))
		if err != nil || pathErr != nil || !artifactPrivateFile(opened) || !os.SameFile(opened, current) {
			return errors.New("artifact/runtime ownership lock changed")
		}
	}
	stateInfo, err := os.Lstat(a.StateDir)
	if err != nil || !os.SameFile(stateInfo, m.states[a.Target.ID].info) {
		return errors.New("artifact runtime state was replaced")
	}
	marker := make([]byte, 64)
	n, err := m.states[a.Target.ID].file.ReadAt(marker, 0)
	if err != nil && err != io.EOF || string(marker[:n]) != "runtime-v1\n" {
		return errors.New("runtime ownership purpose changed")
	}
	return nil
}

func artifactAction(a Action) bool { return a == Install || a == Update || a == Uninstall }

func (m *linuxArtifactManager) validate(t Target, action Action) error {
	if !artifactAction(action) {
		return errors.New("artifact fixture action unavailable")
	}
	a, err := m.target(t)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = m.acquire(ctx); err != nil {
		return err
	}
	defer m.release()
	return m.checkLocks(a)
}

func (m *linuxArtifactManager) validateRequest(t Target, r Request) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.acquire(ctx); err != nil {
		return err
	}
	defer m.release()
	_, _, _, err := m.preflight(ctx, t, r)
	return err
}

func (m *linuxArtifactManager) preflight(ctx context.Context, t Target, r Request) (ArtifactTarget, ArtifactPin, ArtifactReceipt, error) {
	var empty ArtifactReceipt
	a, err := m.target(t)
	if err != nil {
		return a, ArtifactPin{}, empty, err
	}
	if !artifactAction(r.Action) || r.TargetID != t.ID || r.Artifact == nil {
		return a, ArtifactPin{}, empty, errors.New("exact artifact request required")
	}
	p, ok := m.options.Pins[r.Artifact.Version]
	if !ok || p.SHA256 != r.Artifact.SHA256 {
		return a, p, empty, errors.New("artifact request does not match trusted version/digest pin")
	}
	if err = m.checkLocks(a); err != nil {
		return a, p, empty, err
	}
	if err = m.checkState(ctx, a); err != nil {
		return a, p, empty, err
	}
	receipt, exists, err := m.readReceipt(ctx, a)
	if err == nil {
		err = m.matchesExpected(t, receipt, exists)
	}
	if err != nil {
		return a, p, empty, err
	}
	if r.Action == Uninstall {
		if !exists || receipt.Version != p.Version || receipt.SHA256 != p.SHA256 {
			return a, p, empty, errors.New("uninstall requires the exact owned activation receipt")
		}
	} else {
		f, _, openErr := m.verified(ctx, p.SourceFile, p, false)
		if openErr != nil {
			return a, p, empty, openErr
		}
		if err = f.Close(); err != nil {
			return a, p, empty, err
		}
		if r.Action == Install && exists && receipt.Active && receipt.Version != p.Version {
			return a, p, empty, errors.New("installed fixture requires explicit update")
		}
		if r.Action == Update && (!exists || !receipt.Active) {
			return a, p, empty, errors.New("update requires an owned active fixture receipt")
		}
	}
	return a, p, receipt, nil
}

func (m *linuxArtifactManager) targetDir(t Target) string {
	return filepath.Join(m.options.ScopeRoot, artifactDirectory, t.ID)
}
func (m *linuxArtifactManager) receiptPath(t Target) string {
	return filepath.Join(m.targetDir(t), "receipt.json")
}
func (m *linuxArtifactManager) artifactPath(t Target, p ArtifactPin) string {
	return filepath.Join(m.targetDir(t), p.Version+"-"+p.SHA256+".artifact")
}

func (m *linuxArtifactManager) verified(ctx context.Context, path string, p ArtifactPin, staged bool) (*os.File, int64, error) {
	f, err := m.openPrivate(path, os.O_RDONLY)
	if err != nil {
		return nil, 0, err
	}
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(artifactContextReader{ctx: ctx, reader: f}, m.options.MaxBytes+1))
	info, statErr := f.Stat()
	if err != nil || statErr != nil || size == 0 || size > m.options.MaxBytes || hex.EncodeToString(digest.Sum(nil)) != p.SHA256 || staged && (info.Mode().Perm() != 0500) {
		f.Close()
		return nil, 0, errors.New("artifact bytes, digest or staged permissions mismatch")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, size, nil
}

type artifactContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r artifactContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func (m *linuxArtifactManager) readReceipt(ctx context.Context, a ArtifactTarget) (ArtifactReceipt, bool, error) {
	var receipt ArtifactReceipt
	if err := m.private(m.targetDir(a.Target), true); err != nil {
		return receipt, false, err
	}
	path := m.receiptPath(a.Target)
	if _, err := m.root.Lstat(m.relative(path)); os.IsNotExist(err) {
		return receipt, false, nil
	} else if err != nil {
		return receipt, false, err
	}
	f, err := m.openPrivate(path, os.O_RDONLY)
	if err != nil {
		return receipt, false, err
	}
	body, readErr := io.ReadAll(io.LimitReader(f, (16<<10)+1))
	closeErr := f.Close()
	if readErr != nil || closeErr != nil || len(body) > 16<<10 || contract.DecodeJSON(bytes.NewReader(body), &receipt) != nil {
		return receipt, false, errors.New("malformed artifact receipt")
	}
	canonical, err := json.Marshal(receipt)
	if err != nil || !bytes.Equal(body, canonical) {
		return receipt, false, errors.New("artifact receipt must have every canonical field")
	}
	p, ok := m.options.Pins[receipt.Version]
	if !ok || receipt.Format != 1 || receipt.TargetID != a.Target.ID || receipt.Role != a.Target.Role || receipt.ScopeRoot != m.options.ScopeRoot || receipt.StateDir != a.StateDir || receipt.UID != uint32(os.Geteuid()) || receipt.SHA256 != p.SHA256 || receipt.APIMajor != p.APIMajor || receipt.SchemaVersion != p.SchemaVersion || receipt.Path != m.artifactPath(a.Target, p) {
		return receipt, false, errors.New("foreign or incompatible artifact receipt")
	}
	verified, size, err := m.verified(ctx, receipt.Path, p, true)
	if err != nil {
		return receipt, false, err
	}
	if err = verified.Close(); err != nil {
		return receipt, false, err
	}
	if receipt.Bytes != size {
		return receipt, false, errors.New("artifact receipt byte count mismatch")
	}
	return receipt, true, nil
}

func (m *linuxArtifactManager) matchesExpected(t Target, receipt ArtifactReceipt, exists bool) error {
	expected, had := m.expected[t.ID]
	if had != exists || had && receipt != expected {
		return errors.New("artifact receipt differs from observed activation")
	}
	return nil
}

func (m *linuxArtifactManager) stage(ctx context.Context, t Target, pin ArtifactPin) (int64, error) {
	path := m.artifactPath(t, pin)
	if _, err := m.root.Lstat(m.relative(path)); err == nil {
		f, size, err := m.verified(ctx, path, pin, true)
		if err != nil {
			return 0, err
		}
		return size, f.Close()
	} else if !os.IsNotExist(err) {
		return 0, err
	}
	source, _, err := m.verified(ctx, pin.SourceFile, pin, false)
	if err != nil {
		return 0, err
	}
	defer source.Close()
	id, err := newID()
	if err != nil {
		return 0, err
	}
	tmp := filepath.Join(m.targetDir(t), ".stage-"+id)
	f, err := m.root.OpenFile(m.relative(tmp), os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0700)
	if err != nil {
		return 0, err
	}
	defer m.root.Remove(m.relative(tmp)) // only the exclusive temporary file created above
	digest := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(f, digest), io.LimitReader(artifactContextReader{ctx: ctx, reader: source}, m.options.MaxBytes+1))
	if copyErr == nil && (size == 0 || size > m.options.MaxBytes || hex.EncodeToString(digest.Sum(nil)) != pin.SHA256) {
		copyErr = errors.New("staged artifact digest mismatch")
	}
	if copyErr == nil {
		copyErr = f.Chmod(0500)
	}
	if copyErr == nil {
		copyErr = f.Sync()
	}
	if err = errors.Join(copyErr, f.Close()); err != nil {
		return 0, err
	}
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	// Hardlink publication cannot overwrite a pre-existing foreign inode. The
	// temporary link is removed before this file can be observed as installed.
	if err = m.root.Link(m.relative(tmp), m.relative(path)); err != nil {
		return 0, err
	}
	if err = m.root.Remove(m.relative(tmp)); err != nil {
		return 0, err
	}
	return size, m.syncDir(m.targetDir(t))
}

func (m *linuxArtifactManager) writeReceipt(ctx context.Context, t Target, receipt ArtifactReceipt) error {
	body, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	id, err := newID()
	if err != nil {
		return err
	}
	tmp := filepath.Join(m.targetDir(t), ".receipt-"+id)
	f, err := m.root.OpenFile(m.relative(tmp), os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer m.root.Remove(m.relative(tmp))
	_, writeErr := f.Write(body)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// Revalidate the existing receipt before replacing only this manager's file.
	a := m.options.Targets[t.ID]
	old, exists, err := m.readReceipt(ctx, a)
	if err == nil {
		err = m.matchesExpected(t, old, exists)
	}
	if err != nil {
		return err
	}
	if err = m.root.Rename(m.relative(tmp), m.relative(m.receiptPath(t))); err != nil {
		return err
	}
	return m.syncDir(m.targetDir(t))
}

func (m *linuxArtifactManager) execute(ctx context.Context, t Target, r Request) error {
	if r.Artifact != nil {
		pin := *r.Artifact
		r.Artifact = &pin
	}
	if err := m.acquire(ctx); err != nil {
		return err
	}
	defer m.release()
	a, pin, old, err := m.preflight(ctx, t, r)
	if err != nil {
		return err
	}
	receipt := old
	if r.Action == Uninstall {
		if !old.Active {
			return nil
		}
		receipt.Active = false
	} else {
		size, stageErr := m.stage(ctx, t, pin)
		if stageErr != nil {
			m.uncertain = stageErr
			return stageErr
		}
		receipt = ArtifactReceipt{Format: 1, TargetID: t.ID, Role: t.Role, ScopeRoot: m.options.ScopeRoot, StateDir: a.StateDir, UID: uint32(os.Geteuid()), Version: pin.Version, SHA256: pin.SHA256, APIMajor: pin.APIMajor, SchemaVersion: pin.SchemaVersion, Path: m.artifactPath(t, pin), Bytes: size, Active: true}
	}
	if err = m.writeReceipt(ctx, t, receipt); err != nil {
		m.uncertain = err
		return err
	}
	m.expected[t.ID] = receipt
	current, exists, err := m.readReceipt(ctx, a)
	if err == nil {
		err = m.matchesExpected(t, current, exists)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		m.uncertain = err
	}
	return err
}

func (m *linuxArtifactManager) readback(ctx context.Context, t Target) (ArtifactReceipt, bool, error) {
	a, err := m.target(t)
	if err != nil {
		return ArtifactReceipt{}, false, err
	}
	if err = m.checkLocks(a); err != nil {
		return ArtifactReceipt{}, false, err
	}
	if err = m.checkState(ctx, a); err != nil {
		return ArtifactReceipt{}, false, err
	}
	receipt, exists, err := m.readReceipt(ctx, a)
	if err == nil {
		err = m.matchesExpected(t, receipt, exists)
	}
	return receipt, exists, err
}

func (m *linuxArtifactManager) observe(ctx context.Context, t Target) (string, error) {
	if err := m.acquire(ctx); err != nil {
		return "unknown", err
	}
	defer m.release()
	receipt, exists, err := m.readback(ctx, t)
	if err != nil {
		return "unknown", err
	}
	if !exists || !receipt.Active {
		return "not_installed", nil
	}
	return "installed", nil
}

func (m *linuxArtifactManager) activated(ctx context.Context, t Target) (string, ArtifactReceipt, error) {
	if err := m.acquire(ctx); err != nil {
		return "", ArtifactReceipt{}, err
	}
	defer m.release()
	receipt, exists, err := m.readback(ctx, t)
	if err != nil {
		return "", receipt, err
	}
	if !exists || !receipt.Active {
		return "", receipt, errors.New("no active private artifact fixture")
	}
	return receipt.Path, receipt, nil
}

func (m *linuxArtifactManager) shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	select {
	case m.gate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer m.release()
	if m.root == nil {
		return nil
	}
	var err error
	for id, state := range m.states {
		err = errors.Join(err, state.file.Close())
		delete(m.states, id)
	}
	if m.scopeLock != nil {
		err = errors.Join(err, m.scopeLock.Close())
		m.scopeLock = nil
	}
	if m.processLock != nil {
		err = errors.Join(err, m.processLock.Close())
		m.processLock = nil
	}
	err = errors.Join(err, m.root.Close())
	m.root = nil
	return err
}
