//go:build linux

package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

const processExecutableLimit = 256 << 20

type processLaunch struct {
	target ProcessTarget
	config config.Bootstrap
	digest [sha256.Size]byte
}

type ownedProcess struct {
	cmd     *exec.Cmd
	done    chan struct{}
	waitErr error // written before closing done; read only after receiving done
}

type linuxProcessManager struct {
	options       ProcessOptions // Targets is nil: the private launches map is authoritative
	pin           []byte
	launch        map[string]processLaunch
	gate          chan struct{} // serializes child handles; waits always have a deadline
	children      map[string]*ownedProcess
	lifetime      context.Context
	cancel        context.CancelFunc
	mu            sync.Mutex // protects closed only; never held during readiness or Wait
	closed        bool
	scopeLock     *os.File    // accessed only while gate is held, after construction
	scopeIdentity os.FileInfo // immutable identity of the process lifetime lock
}

func newProcessBackend(o ProcessOptions) (processBackend, error) {
	for _, duration := range []struct {
		value             *time.Duration
		fallback, maximum time.Duration
	}{
		{&o.StartTimeout, 5 * time.Second, 30 * time.Second},
		{&o.StopTimeout, 5 * time.Second, 10 * time.Second},
		{&o.KillTimeout, 2 * time.Second, 5 * time.Second},
		{&o.ProbeInterval, 25 * time.Millisecond, time.Second},
		{&o.ProbeTimeout, 500 * time.Millisecond, 2 * time.Second},
	} {
		if *duration.value == 0 {
			*duration.value = duration.fallback
		}
		if *duration.value < time.Millisecond || *duration.value > duration.maximum {
			return nil, errors.New("invalid bounded process timeout")
		}
	}
	if err := processPrivatePath(o.ScopeRoot, true, false); err != nil {
		return nil, err
	}
	if len(o.Targets) == 0 || len(o.Targets) > 100 {
		return nil, errors.New("between 1 and 100 owned process targets required")
	}
	pin, err := hex.DecodeString(o.ExecutableSHA256)
	if err != nil || len(pin) != sha256.Size {
		return nil, errors.New("explicit executable SHA256 pin required")
	}
	life, cancel := context.WithCancel(context.Background())
	m := &linuxProcessManager{options: o, pin: append([]byte(nil), pin...), launch: make(map[string]processLaunch, len(o.Targets)), children: map[string]*ownedProcess{}, gate: make(chan struct{}, 1), lifetime: life, cancel: cancel}
	m.options.Targets = nil
	if o.Artifact != nil {
		receipt := *o.Artifact
		m.options.Artifact = &receipt
	}
	m.scopeLock, err = processLockScope(o.ScopeRoot)
	if err != nil {
		cancel()
		return nil, err
	}
	fail := func(err error) (processBackend, error) {
		cancel()
		return nil, errors.Join(err, m.scopeLock.Close())
	}
	m.scopeIdentity, err = m.scopeLock.Stat()
	if err != nil {
		return fail(err)
	}
	executable, err := m.openExecutable()
	if err != nil {
		return fail(err)
	}
	_ = executable.Close()
	for key, pt := range o.Targets {
		if key != pt.Target.ID || !contract.ValidID(key) || !pt.Target.Role.Valid() || !pt.Target.Owned || !pt.Target.Local {
			return fail(errors.New("invalid or unowned process target"))
		}
		launch, _, err := m.readLaunch(pt)
		if err != nil {
			return fail(err)
		}
		if err = m.verifyArtifact(context.Background(), launch); err != nil {
			return fail(err)
		}
		for _, existing := range m.launch {
			if existing.config.Listen == launch.config.Listen || processContains(existing.config.StateDir, launch.config.StateDir) || processContains(launch.config.StateDir, existing.config.StateDir) || existing.target.BootstrapFile == pt.BootstrapFile {
				return fail(errors.New("process targets must have distinct listeners, bootstrap files and state directories"))
			}
		}
		m.launch[key] = launch
	}
	return m, nil
}

// verifyArtifact shares the bounded receipt/byte reader with ArtifactManager,
// without opening SQLite, recovering state or acquiring runtime ownership.
// The process lifetime lock already excludes every artifact manager generation.
func (m *linuxProcessManager) verifyArtifact(ctx context.Context, launch processLaunch) error {
	expected := m.options.Artifact
	staged := strings.Contains(m.options.Executable, string(filepath.Separator)+artifactDirectory+string(filepath.Separator))
	if expected == nil {
		if staged {
			return errors.New("staged process executable requires its active artifact receipt")
		}
		return nil
	}
	if !expected.Active || expected.ScopeRoot != m.options.ScopeRoot || expected.StateDir != launch.config.StateDir || expected.TargetID != launch.target.Target.ID || expected.Role != launch.target.Target.Role || expected.Path != m.options.Executable || expected.SHA256 != m.options.ExecutableSHA256 || !contract.ValidReference(expected.Version) || len(expected.Version) > 64 {
		return errors.New("process artifact receipt does not match the owned launch")
	}
	current, pathErr := os.Lstat(filepath.Join(m.options.ScopeRoot, ".smartdns-process.lock"))
	if pathErr != nil || !artifactPrivateFile(m.scopeIdentity) || !os.SameFile(m.scopeIdentity, current) {
		return errors.New("process artifact ownership changed")
	}
	root, err := os.OpenRoot(m.options.ScopeRoot)
	if err != nil {
		return err
	}
	defer root.Close()
	scope, err := root.Stat(".")
	if err != nil {
		return err
	}
	pin := ArtifactPin{Version: expected.Version, SHA256: expected.SHA256, APIMajor: 1, SchemaVersion: 1}
	reader := &linuxArtifactManager{root: root, scope: scope, options: ArtifactOptions{ScopeRoot: m.options.ScopeRoot, MaxBytes: artifactMaxBytes, Pins: map[string]ArtifactPin{pin.Version: pin}}}
	actual, exists, err := reader.readReceipt(ctx, ArtifactTarget{Target: launch.target.Target, StateDir: launch.config.StateDir})
	if err != nil {
		return err
	}
	if !exists || actual != *expected {
		return errors.New("process requires the exact active artifact receipt")
	}
	return nil
}

func processContains(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func processNoSymlinks(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("process paths must be absolute and clean")
	}
	for p := path; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil {
			return errors.New("process path unavailable")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink in process path")
		}
		if filepath.Dir(p) == p {
			return nil
		}
	}
}

func processPrivatePath(path string, directory, executable bool) error {
	if err := processNoSymlinks(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return errors.New("process path unavailable")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("process path ownership unavailable")
	}
	if directory {
		if !info.IsDir() || info.Mode().Perm()&0077 != 0 || stat.Uid != uint32(os.Geteuid()) {
			return errors.New("process directory must be owned and private (0700)")
		}
	} else {
		if !info.Mode().IsRegular() || stat.Nlink != 1 || stat.Uid != uint32(os.Geteuid()) && !(executable && stat.Uid == 0) {
			return errors.New("process file must be an owned regular file without hardlinks")
		}
		if executable {
			if info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0111 == 0 || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
				return errors.New("unsafe process executable permissions")
			}
		} else if info.Mode().Perm()&0077 != 0 {
			return errors.New("process input must be private (0600)")
		}
	}
	return nil
}

func (m *linuxProcessManager) privateInput(path string, directory bool) error {
	if path == m.options.ScopeRoot || !processContains(m.options.ScopeRoot, path) {
		return errors.New("process input is outside its private scope")
	}
	if err := processPrivatePath(m.options.ScopeRoot, true, false); err != nil {
		return err
	}
	if err := processPrivatePath(path, directory, false); err != nil {
		return err
	}
	for p := filepath.Dir(path); p != m.options.ScopeRoot; p = filepath.Dir(p) {
		if err := processPrivatePath(p, true, false); err != nil {
			return err
		}
	}
	return nil
}

func (m *linuxProcessManager) readPrivate(path string) ([]byte, error) {
	if err := m.privateInput(path, false); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(m.options.ScopeRoot)
	if err != nil {
		return nil, errors.New("private process scope unavailable")
	}
	defer root.Close()
	rel, err := filepath.Rel(m.options.ScopeRoot, path)
	if err != nil {
		return nil, err
	}
	file, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, errors.New("private process input unavailable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("invalid private process input")
	}
	body, err := io.ReadAll(io.LimitReader(file, contract.MaxJSONBytes+1))
	if err != nil || len(body) > contract.MaxJSONBytes {
		return nil, errors.New("invalid or oversized process input")
	}
	return body, nil
}

func (m *linuxProcessManager) readLaunch(pt ProcessTarget) (processLaunch, *tls.Config, error) {
	var empty processLaunch
	body, err := m.readPrivate(pt.BootstrapFile)
	if err != nil {
		return empty, nil, err
	}
	cfg, err := config.Decode(bytes.NewReader(body))
	if err != nil {
		return empty, nil, errors.New("invalid process bootstrap")
	}
	if cfg.NodeID != pt.Target.ID || cfg.Role != pt.Target.Role {
		return empty, nil, errors.New("bootstrap identity does not match owned process target")
	}
	if err = m.privateInput(cfg.StateDir, true); err != nil {
		return empty, nil, err
	}
	// SQLite may create sidecar files. Reject links, shared permissions and special
	// files already present so the daemon cannot follow preplanted state resources.
	stateEntries := 0
	err = filepath.WalkDir(cfg.StateDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return errors.New("process state unavailable")
		}
		stateEntries++
		if stateEntries > 1024 {
			return errors.New("process state exceeds validation bound")
		}
		return processPrivatePath(path, entry.IsDir(), false)
	})
	if err != nil {
		return empty, nil, err
	}
	serverCertPEM, err := m.readPrivate(cfg.CertFile)
	if err != nil {
		return empty, nil, err
	}
	serverKeyPEM, err := m.readPrivate(cfg.KeyFile)
	if err != nil {
		return empty, nil, err
	}
	serverCA, err := m.readPrivate(cfg.CAFile)
	if err != nil {
		return empty, nil, err
	}
	serverRoots := x509.NewCertPool()
	if !serverRoots.AppendCertsFromPEM(serverCA) {
		return empty, nil, errors.New("invalid process trust roots")
	}
	serverCert, err := tls.X509KeyPair(serverCertPEM, serverKeyPEM)
	if err != nil || len(serverCert.Certificate) == 0 {
		return empty, nil, errors.New("invalid process TLS identity")
	}
	serverLeaf, err := x509.ParseCertificate(serverCert.Certificate[0])
	if err != nil {
		return empty, nil, errors.New("invalid process TLS identity")
	}
	if err = identity.Verify(serverLeaf, serverRoots, identity.Identity{NodeID: cfg.NodeID, Role: cfg.Role}, time.Now()); err != nil {
		return empty, nil, errors.New("invalid process TLS identity")
	}
	creds := m.options.HealthCredentials
	clientCertPEM, err := m.readPrivate(creds.CertFile)
	if err != nil {
		return empty, nil, err
	}
	clientKeyPEM, err := m.readPrivate(creds.KeyFile)
	if err != nil {
		return empty, nil, err
	}
	clientCA, err := m.readPrivate(creds.CAFile)
	if err != nil {
		return empty, nil, err
	}
	clientCert, err := tls.X509KeyPair(clientCertPEM, clientKeyPEM)
	if err != nil || len(clientCert.Certificate) == 0 {
		return empty, nil, errors.New("invalid readiness client identity")
	}
	clientLeaf, err := x509.ParseCertificate(clientCert.Certificate[0])
	if err != nil {
		return empty, nil, errors.New("invalid readiness client identity")
	}
	clientID, err := identity.FromCertificate(clientLeaf)
	if err != nil || clientID.Role != contract.RoleController {
		return empty, nil, errors.New("readiness requires an enrolled controller identity")
	}
	allowed := false
	for _, peer := range cfg.AllowedPeers {
		if peer == clientID.NodeID {
			allowed = true
		}
	}
	if !allowed {
		return empty, nil, errors.New("readiness controller identity is not allowed by the target")
	}
	if err = identity.Verify(clientLeaf, serverRoots, clientID, time.Now()); err != nil {
		return empty, nil, errors.New("untrusted readiness client identity")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(clientCA) {
		return empty, nil, errors.New("invalid readiness trust roots")
	}
	if err = identity.Verify(serverLeaf, roots, identity.Identity{NodeID: cfg.NodeID, Role: cfg.Role}, time.Now()); err != nil {
		return empty, nil, errors.New("untrusted readiness server identity")
	}
	tlsConfig, err := identity.ClientTLS(clientCert, roots, identity.Identity{NodeID: cfg.NodeID, Role: cfg.Role})
	if err != nil {
		return empty, nil, err
	}
	return processLaunch{target: pt, config: cfg, digest: sha256.Sum256(body)}, tlsConfig, nil
}

func (m *linuxProcessManager) openExecutable() (*os.File, error) {
	if err := processPrivatePath(m.options.Executable, false, true); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(m.options.Executable, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, errors.New("pinned executable unavailable")
	}
	opened, statErr := file.Stat()
	pathInfo, pathErr := os.Lstat(m.options.Executable)
	if statErr != nil || pathErr != nil || !os.SameFile(opened, pathInfo) || !opened.Mode().IsRegular() {
		file.Close()
		return nil, errors.New("pinned executable changed while opening")
	}
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(file, processExecutableLimit+1))
	if err != nil || size == 0 || size > processExecutableLimit || !bytes.Equal(digest.Sum(nil), m.pin) {
		file.Close()
		return nil, errors.New("executable SHA256 pin mismatch")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func processLockScope(scope string) (*os.File, error) {
	root, err := os.OpenRoot(scope)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.OpenFile(".smartdns-process.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, errors.New("process scope lock unavailable")
	}
	if err := processPrivatePath(filepath.Join(scope, ".smartdns-process.lock"), false, false); err != nil {
		file.Close()
		return nil, err
	}
	opened, statErr := file.Stat()
	pathInfo, pathErr := root.Lstat(".smartdns-process.lock")
	if statErr != nil || pathErr != nil || !os.SameFile(opened, pathInfo) || !opened.Mode().IsRegular() {
		file.Close()
		return nil, errors.New("process scope lock changed while opening")
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, errors.New("process scope already has an owner")
	}
	return file, nil
}

func (m *linuxProcessManager) target(target Target) (processLaunch, error) {
	launch, ok := m.launch[target.ID]
	if !ok || target != launch.target.Target || !target.Owned || !target.Local {
		return processLaunch{}, errors.New("invalid or unowned process target")
	}
	return launch, nil
}

func (m *linuxProcessManager) isClosed() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.closed }

func (m *linuxProcessManager) validate(target Target, action Action) error {
	if action != Start && action != Stop && action != Restart {
		return errors.New("lifecycle action unavailable for owned child processes")
	}
	launch, err := m.target(target)
	if err != nil {
		return err
	}
	if action == Stop {
		return nil
	} // cleanup must survive tampered/missing inputs
	if m.isClosed() {
		return errors.New("process manager is shut down")
	}
	executable, err := m.openExecutable()
	if err != nil {
		return err
	}
	_ = executable.Close()
	current, _, err := m.readLaunch(launch.target)
	if err != nil {
		return err
	}
	if current.digest != launch.digest {
		return errors.New("process bootstrap changed; construct a new manager after shutdown")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.verifyArtifact(ctx, launch)
}

func (m *linuxProcessManager) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case m.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (m *linuxProcessManager) release() { <-m.gate }

func (m *linuxProcessManager) execute(ctx context.Context, target Target, action Action) error {
	// Cheap authorization happens before acquiring a handle or creating any effect.
	if action != Start && action != Stop && action != Restart {
		return errors.New("lifecycle action unavailable for owned child processes")
	}
	launch, err := m.target(target)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, m.options.StartTimeout+m.options.StopTimeout+2*m.options.KillTimeout)
	defer cancel()
	if err = m.acquire(ctx); err != nil {
		return err
	}
	defer m.release()
	if action == Stop {
		return m.stop(ctx, target.ID)
	}
	if err = m.validate(target, action); err != nil {
		return err
	}
	opCtx, stop := context.WithCancel(ctx)
	defer stop()
	after := context.AfterFunc(m.lifetime, stop)
	defer after()
	if action == Restart {
		// An explicit restart may replace a child whose Wait already confirmed
		// death. A timeout or an unconfirmed stop still returns an error below.
		if child := m.children[target.ID]; child != nil {
			select {
			case <-child.done:
				delete(m.children, target.ID)
			default:
			}
		}
		if err = m.stop(opCtx, target.ID); err != nil {
			return err
		}
	}
	if child := m.children[target.ID]; child != nil {
		select {
		case <-child.done:
			delete(m.children, target.ID)
		default:
			return m.probe(opCtx, launch, child)
		}
	}
	return m.start(opCtx, launch)
}

func (m *linuxProcessManager) start(ctx context.Context, launch processLaunch) error {
	ctx, cancel := context.WithTimeout(ctx, m.options.StartTimeout)
	defer cancel()
	current, tlsConfig, err := m.readLaunch(launch.target)
	if err != nil {
		return err
	}
	if current.digest != launch.digest {
		return errors.New("process bootstrap changed")
	}
	executable, err := m.openExecutable()
	if err != nil {
		return err
	}
	defer executable.Close()
	if err = m.verifyArtifact(ctx, launch); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// A live external listener is never adopted as this child's readiness.
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", launch.config.Listen)
	if err != nil {
		return errors.New("owned management listener is already occupied or unavailable")
	}
	if err = listener.Close(); err != nil {
		return err
	}
	// Execute the verified open inode, closing the pathname-replacement window for
	// the pinned artifact. argv remains exactly smartdnsd --config FILE. Linux
	// /proc/self/fd must be available in the caller's private PID/mount namespace.
	cmd := exec.Command(m.options.Executable, "--config", launch.target.BootstrapFile)
	cmd.Path = "/proc/self/fd/3"
	cmd.ExtraFiles = []*os.File{executable}
	cmd.Dir = m.options.ScopeRoot
	cmd.Env = []string{"LANG=C"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	// nil stdio connects to the null device; no output buffers or copy workers.
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return errors.New("process manager is shut down")
	}
	if err = ctx.Err(); err != nil {
		m.mu.Unlock()
		return err
	}
	child, err := processStartOwned(cmd)
	m.mu.Unlock()
	if err != nil {
		return fmt.Errorf("start owned smartdnsd: %w", err)
	}
	m.children[launch.target.Target.ID] = child
	for {
		if err = m.probeWithTLS(ctx, launch, child, tlsConfig); err == nil {
			return nil
		}
		select {
		case <-child.done:
			return errors.Join(errors.New("owned smartdnsd exited before readiness"), child.waitErr)
		case <-ctx.Done():
			return errors.Join(ctx.Err(), m.killAndWait(launch.target.Target.ID, child))
		case <-time.After(m.options.ProbeInterval):
		}
	}
}

func processStartOwned(cmd *exec.Cmd) (*ownedProcess, error) {
	child := &ownedProcess{cmd: cmd, done: make(chan struct{})}
	started := make(chan error, 1)
	go func() {
		// Linux Pdeathsig follows the creating OS thread. Keep that thread alive
		// through Wait instead of relying on an arbitrary Go worker's lifetime.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := cmd.Start()
		started <- err
		if err != nil {
			return
		}
		child.waitErr = cmd.Wait()
		close(child.done)
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return child, nil
}

func (m *linuxProcessManager) probe(ctx context.Context, launch processLaunch, child *ownedProcess) error {
	current, tlsConfig, err := m.readLaunch(launch.target)
	if err != nil {
		return err
	}
	if current.digest != launch.digest {
		return errors.New("process bootstrap changed")
	}
	return m.probeWithTLS(ctx, launch, child, tlsConfig)
}

func (m *linuxProcessManager) probeWithTLS(ctx context.Context, launch processLaunch, child *ownedProcess, tlsConfig *tls.Config) error {
	select {
	case <-child.done:
		return errors.Join(errors.New("owned smartdnsd exited"), child.waitErr)
	default:
	}
	ctx, cancel := context.WithTimeout(ctx, m.options.ProbeTimeout)
	defer cancel()
	transport := &http.Transport{TLSClientConfig: tlsConfig, Proxy: nil, DisableKeepAlives: true, TLSHandshakeTimeout: m.options.ProbeTimeout, ResponseHeaderTimeout: m.options.ProbeTimeout, MaxResponseHeaderBytes: 16 << 10, DialContext: (&net.Dialer{Timeout: m.options.ProbeTimeout}).DialContext}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: m.options.ProbeTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+launch.config.Listen+"/api/v1/status", nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return errors.New("owned management TLS readiness unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("owned management readiness denied")
	}
	// UUID and role are both bound by identity.ClientTLS. Status additionally
	// checks the role and control readiness; API v1 has no nodeId response field.
	var status contract.Status
	body, err := io.ReadAll(io.LimitReader(response.Body, (16<<10)+1))
	if err != nil || len(body) > 16<<10 || json.Unmarshal(body, &status) != nil || status.APIMajor != 1 || status.SchemaVersion != 1 || status.Role != launch.target.Target.Role || status.Runtime != "running" || status.Health.Control != "ready" || !status.Capabilities.Management {
		return errors.New("invalid owned management readiness")
	}
	if m.options.Artifact != nil && status.Version != m.options.Artifact.Version {
		return errors.New("owned management version differs from the pinned artifact receipt")
	}
	select {
	case <-child.done:
		return errors.Join(errors.New("owned smartdnsd exited during readiness"), child.waitErr)
	default:
		return ctx.Err()
	}
}

func (m *linuxProcessManager) stop(ctx context.Context, id string) error {
	child := m.children[id]
	if child == nil {
		return nil
	}
	select {
	case <-child.done:
		delete(m.children, id)
		return errors.Join(errors.New("owned smartdnsd exited unexpectedly"), child.waitErr)
	default:
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, m.killAndWait(id, child))
	}
	if err := child.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return errors.Join(err, m.killAndWait(id, child))
	}
	timer := time.NewTimer(m.options.StopTimeout)
	defer timer.Stop()
	select {
	case <-child.done:
		delete(m.children, id)
		return child.waitErr
	case <-ctx.Done():
		return errors.Join(ctx.Err(), m.killAndWait(id, child))
	case <-timer.C:
		return errors.Join(context.DeadlineExceeded, m.killAndWait(id, child))
	}
}

func (m *linuxProcessManager) killAndWait(id string, child *ownedProcess) error {
	err := child.cmd.Process.Kill() // only this retained child handle, never a PID lookup
	if errors.Is(err, os.ErrProcessDone) {
		err = nil
	}
	timer := time.NewTimer(m.options.KillTimeout)
	defer timer.Stop()
	select {
	case <-child.done:
		delete(m.children, id)
		return err // the caller retains the timeout/failure; SIGKILL is expected here
	case <-timer.C:
		return errors.Join(err, errors.New("owned child did not complete Wait within kill timeout"))
	}
}

func (m *linuxProcessManager) observe(ctx context.Context, target Target) (string, error) {
	launch, err := m.target(target)
	if err != nil {
		return "unknown", err
	}
	ctx, cancel := context.WithTimeout(ctx, m.options.ProbeTimeout)
	defer cancel()
	if err = m.acquire(ctx); err != nil {
		return "unknown", err
	}
	defer m.release()
	child := m.children[target.ID]
	if child == nil {
		return "stopped", nil
	}
	if err = m.probe(ctx, launch, child); err != nil {
		return "unknown", err
	}
	return "running", nil
}

func (m *linuxProcessManager) shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.closed = true
	m.cancel()
	m.mu.Unlock()
	// Cancellation makes an in-flight start kill and Wait. Even an already
	// canceled shutdown gets a bounded opportunity to acquire those handles.
	waitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.options.StartTimeout+m.options.StopTimeout+2*m.options.KillTimeout)
	defer cancel()
	if err := m.acquire(waitCtx); err != nil {
		return err
	}
	defer m.release()
	if m.scopeLock == nil {
		return nil
	}
	stopCtx, stopCancel := context.WithTimeout(ctx, m.options.StopTimeout)
	defer stopCancel()
	var result error
	// All children are signaled before waiting, so a multi-role drain has one
	// common bound rather than a fresh timeout for every target.
	for _, child := range m.children {
		select {
		case <-child.done:
		default:
			if err := child.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
				result = errors.Join(result, err)
			}
		}
	}
	for id, child := range m.children {
		select {
		case <-child.done:
			delete(m.children, id)
		case <-stopCtx.Done():
			// Stop every remaining child before waiting again. A single kill
			// deadline bounds the entire inventory, including an unresponsive one.
			result = errors.Join(result, stopCtx.Err())
			for _, pending := range m.children {
				if err := pending.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
					result = errors.Join(result, err)
				}
			}
			killCtx, killCancel := context.WithTimeout(context.WithoutCancel(ctx), m.options.KillTimeout)
			defer killCancel()
			for pendingID, pending := range m.children {
				select {
				case <-pending.done:
					delete(m.children, pendingID)
				case <-killCtx.Done():
					return errors.Join(result, errors.New("owned children did not complete Wait within shutdown timeout"))
				}
			}
		}
	}
	if len(m.children) == 0 {
		// Never unlink a lifetime lock: another opener could otherwise acquire a
		// different inode while an existing owner still retains its descriptor.
		result = errors.Join(result, syscall.Flock(int(m.scopeLock.Fd()), syscall.LOCK_UN), m.scopeLock.Close())
		m.scopeLock = nil
	}
	return result
}
