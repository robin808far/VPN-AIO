//go:build linux && cgo

package integration

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/enrollment"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

type processQAGroup struct {
	options lifecycle.ProcessOptions
	configs map[contract.Role]config.Bootstrap
	files   map[contract.Role]string
}

func processQAID(t *testing.T) string {
	t.Helper()
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	id[6], id[8] = id[6]&15|64, id[8]&63|128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func processQAListen(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func processQAGroupFor(t *testing.T, exe, pin string, roles ...contract.Role) *processQAGroup {
	t.Helper()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, body []byte) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	now := time.Now().Add(-time.Minute)
	ca, caKey, err := identity.NewCA(now)
	if err != nil {
		t.Fatal(err)
	}
	caFile := write("ca.pem", ca)
	issue := func(id string, role contract.Role, prefix string) (string, string) {
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := identity.Issue(ca, caKey, identity.Identity{NodeID: id, Role: role}, pub, now, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return write(prefix+".pem", cert), write(prefix+".key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	}
	clientID := processQAID(t)
	clientCert, clientKey := issue(clientID, contract.RoleController, "management-client")
	g := &processQAGroup{options: lifecycle.ProcessOptions{ScopeRoot: root, Executable: exe, ExecutableSHA256: pin, Targets: map[string]lifecycle.ProcessTarget{}, HealthCredentials: lifecycle.ProcessCredentials{CertFile: clientCert, KeyFile: clientKey, CAFile: caFile}, StartTimeout: 5 * time.Second, StopTimeout: 2 * time.Second, KillTimeout: 2 * time.Second, ProbeInterval: 20 * time.Millisecond, ProbeTimeout: 250 * time.Millisecond}, configs: map[contract.Role]config.Bootstrap{}, files: map[contract.Role]string{}}
	for _, role := range roles {
		id := processQAID(t)
		cert, key := issue(id, role, string(role))
		stateDir := filepath.Join(root, string(role)+"-state")
		if err := os.Mkdir(stateDir, 0700); err != nil {
			t.Fatal(err)
		}
		cfg := config.Bootstrap{SchemaVersion: 1, NodeID: id, Role: role, StateDir: stateDir, Listen: processQAListen(t), CertFile: cert, KeyFile: key, CAFile: caFile, AllowedPeers: []string{clientID}}
		body, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		file := write(string(role)+".json", body)
		g.configs[role], g.files[role] = cfg, file
		g.options.Targets[id] = lifecycle.ProcessTarget{Target: lifecycle.Target{ID: id, Role: role, Owned: true, Local: true}, BootstrapFile: file}
	}
	return g
}

func (g *processQAGroup) manager(t *testing.T) *lifecycle.ProcessManager {
	t.Helper()
	m, err := lifecycle.NewProcessManager(g.options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := m.Shutdown(ctx); err != nil {
			t.Errorf("manager cleanup: %v", err)
		}
	})
	return m
}

func (g *processQAGroup) target(role contract.Role) lifecycle.Target {
	return g.options.Targets[g.configs[role].NodeID].Target
}

func (g *processQAGroup) status(ctx context.Context, cfg config.Bootstrap) (contract.Status, error) {
	var status contract.Status
	cert, err := tls.LoadX509KeyPair(g.options.HealthCredentials.CertFile, g.options.HealthCredentials.KeyFile)
	if err != nil {
		return status, err
	}
	ca, err := os.ReadFile(g.options.HealthCredentials.CAFile)
	if err != nil {
		return status, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return status, errors.New("invalid QA CA")
	}
	tlsConfig, err := identity.ClientTLS(cert, roots, identity.Identity{NodeID: cfg.NodeID, Role: cfg.Role})
	if err != nil {
		return status, err
	}
	transport := &http.Transport{TLSClientConfig: tlsConfig, Proxy: nil, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+cfg.Listen+"/api/v1/status", nil)
	if err != nil {
		return status, err
	}
	response, err := client.Do(request)
	if err != nil {
		return status, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return status, fmt.Errorf("status HTTP %d", response.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&status)
	if err == nil && (status.Role != cfg.Role || status.Runtime != "running" || status.Health.Control != "ready" || status.Health.Data != "not_available") {
		err = errors.New("wrong management readiness")
	}
	return status, err
}

// Restrict enumeration to children of this test process. Never adopt a PID from
// a pidfile, process-name search or unrelated /proc entry.
func processQAChild(t *testing.T, bootstrap, executable string) *os.Process {
	t.Helper()
	paths, err := filepath.Glob("/proc/self/task/*/children")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(executable)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for _, path := range paths {
		body, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, value := range strings.Fields(string(body)) {
			pid, err := strconv.Atoi(value)
			if err != nil || seen[pid] {
				continue
			}
			seen[pid] = true
			cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
			if err != nil {
				continue
			}
			args := bytes.Split(bytes.TrimSuffix(cmdline, []byte{0}), []byte{0})
			if len(args) != 3 || string(args[1]) != "--config" || string(args[2]) != bootstrap {
				continue
			}
			actual, err := os.Stat(fmt.Sprintf("/proc/%d/exe", pid))
			if err != nil || !os.SameFile(want, actual) {
				continue
			}
			process, err := os.FindProcess(pid)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = process.Release() })
			return process
		}
	}
	t.Fatal("owned smartdnsd child not found")
	return nil
}

func processQAReleased(t *testing.T, pid int, address string) {
	t.Helper()
	if _, err := os.Stat(fmt.Sprintf("/proc/%d", pid)); !os.IsNotExist(err) {
		t.Fatalf("owned PID %d remains after Wait: %v", pid, err)
	}
	l, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("listener not released: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}

func processQASQLIdentity(t *testing.T, cfg config.Bootstrap) {
	t.Helper()
	file := filepath.Join(cfg.StateDir, "smartdns.db")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("unsafe/missing SQLite state: %v %v", info, err)
	}
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(file)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var id string
	var role contract.Role
	if err := db.QueryRow("SELECT node_id,role FROM identity_scope WHERE singleton=1").Scan(&id, &role); err != nil || id != cfg.NodeID || role != cfg.Role {
		t.Fatalf("native SQLite identity: %q %q %v", id, role, err)
	}
}

func TestNativeProcessLifecycle(t *testing.T) {
	// One real build serves every acceptance case; this executes cmd/smartdnsd
	// and daemon.Run in separate OS processes, with native SQLite enabled.
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	goTool := os.Getenv("SMARTDNS_TEST_GO")
	if goTool == "" {
		goTool = filepath.Join(runtime.GOROOT(), "bin", "go")
	}
	artifactDir := t.TempDir()
	if err := os.Chmod(artifactDir, 0700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(artifactDir, "smartdnsd")
	buildCtx, buildCancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer buildCancel()
	build := exec.CommandContext(buildCtx, goTool, "build", "-mod=readonly", "-buildvcs=false", "-o", exe, "./cmd/smartdnsd")
	build.Dir = moduleRoot
	build.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=1", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build actual daemon: %v\n%s", err, output)
	}
	if err := os.Chmod(exe, 0700); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(body)
	pin := hex.EncodeToString(digest[:])

	witness := processQAGroupFor(t, exe, pin, contract.RoleController)
	witnessCfg := witness.configs[contract.RoleController]
	witnessCmd := exec.Command(exe, "--config", witness.files[contract.RoleController])
	witnessCmd.Dir = witness.options.ScopeRoot
	witnessCmd.Env = []string{"LANG=C"}
	if err := witnessCmd.Start(); err != nil {
		t.Fatal(err)
	}
	witnessDone := make(chan error, 1)
	go func() { witnessDone <- witnessCmd.Wait() }()
	t.Cleanup(func() {
		_ = witnessCmd.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-witnessDone:
			if err != nil {
				t.Errorf("witness exit: %v", err)
			}
		case <-time.After(3 * time.Second):
			_ = witnessCmd.Process.Kill()
			<-witnessDone
			t.Error("witness required forced cleanup")
		}
	})
	witnessCtx, witnessCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer witnessCancel()
	for {
		if _, err := witness.status(witnessCtx, witnessCfg); err == nil {
			break
		}
		select {
		case <-witnessCtx.Done():
			t.Fatal("unrelated witness did not become ready")
		case <-time.After(20 * time.Millisecond):
		}
	}
	assertWitness := func(t *testing.T) {
		t.Helper()
		if _, err := witness.status(context.Background(), witnessCfg); err != nil {
			t.Fatalf("unrelated witness affected: %v", err)
		}
	}

	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		t.Run(string(role)+" start stop restart", func(t *testing.T) {
			g := processQAGroupFor(t, exe, pin, role)
			m, target, cfg := g.manager(t), g.target(role), g.configs[role]
			if err := m.Execute(context.Background(), target, lifecycle.Start); err != nil {
				t.Fatal(err)
			}
			first := processQAChild(t, g.files[role], exe)
			if state, err := m.Observe(context.Background(), target); err != nil || state != "running" {
				t.Fatalf("observe real daemon: %s %v", state, err)
			}
			if _, err := g.status(context.Background(), cfg); err != nil {
				t.Fatal(err)
			}
			if err := m.Execute(context.Background(), target, lifecycle.Start); err != nil {
				t.Fatal(err)
			}
			if got := processQAChild(t, g.files[role], exe); got.Pid != first.Pid {
				t.Fatal("idempotent start replaced the child")
			}
			if err := m.Execute(context.Background(), target, lifecycle.Restart); err != nil {
				t.Fatal(err)
			}
			second := processQAChild(t, g.files[role], exe)
			if second.Pid == first.Pid {
				t.Fatal("restart did not replace the child")
			}
			if _, err := os.Stat(fmt.Sprintf("/proc/%d", first.Pid)); !os.IsNotExist(err) {
				t.Fatalf("restarted PID not reaped: %v", err)
			}
			if _, err := g.status(context.Background(), cfg); err != nil {
				t.Fatal(err)
			}
			if err := m.Execute(context.Background(), target, lifecycle.Stop); err != nil {
				t.Fatal(err)
			}
			if state, err := m.Observe(context.Background(), target); err != nil || state != "stopped" {
				t.Fatalf("stop observation: %s %v", state, err)
			}
			processQAReleased(t, second.Pid, cfg.Listen)
			processQASQLIdentity(t, cfg)
			assertWitness(t)
		})
	}

	t.Run("abrupt death is unknown and does not adopt another process", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleRelay)
		m, target, cfg := g.manager(t), g.target(contract.RoleRelay), g.configs[contract.RoleRelay]
		if err := m.Execute(context.Background(), target, lifecycle.Start); err != nil {
			t.Fatal(err)
		}
		child := processQAChild(t, g.files[cfg.Role], exe)
		if err := child.Kill(); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for {
			state, observeErr := m.Observe(ctx, target)
			if observeErr != nil && state == "unknown" {
				if _, err := os.Stat(fmt.Sprintf("/proc/%d", child.Pid)); os.IsNotExist(err) {
					break
				}
			}
			select {
			case <-ctx.Done():
				t.Fatal("abrupt child not reaped/reported unknown")
			case <-time.After(10 * time.Millisecond):
			}
		}
		processQAReleased(t, child.Pid, cfg.Listen)
		broker, err := lifecycle.Open(context.Background(), lifecycle.Options{JournalDir: filepath.Join(g.options.ScopeRoot, "restart-journal"), Targets: []lifecycle.Target{target}, Manager: m, OperationTimeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		defer broker.Shutdown(context.Background())
		restarted, err := broker.Run(context.Background(), "explicit-restart-after-crash", "process-qa", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Restart})
		if err != nil || restarted.State != "succeeded" {
			t.Fatalf("explicit broker restart after confirmed death: %+v %v", restarted, err)
		}
		replacement := processQAChild(t, g.files[cfg.Role], exe)
		if replacement.Pid == child.Pid {
			t.Fatal("restart reused dead child")
		}
		if _, err := g.status(context.Background(), cfg); err != nil {
			t.Fatal(err)
		}
		duplicate, err := broker.Run(context.Background(), "explicit-restart-after-crash", "process-qa", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Restart})
		if err != nil || duplicate.ID != restarted.ID || processQAChild(t, g.files[cfg.Role], exe).Pid != replacement.Pid {
			t.Fatal("duplicate restart replayed")
		}
		if err := m.Execute(context.Background(), target, lifecycle.Stop); err != nil {
			t.Fatal(err)
		}
		processQASQLIdentity(t, cfg)
		assertWitness(t)
	})

	t.Run("deadline kills and waits only the stopped owned child", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleExit)
		m, target, cfg := g.manager(t), g.target(contract.RoleExit), g.configs[contract.RoleExit]
		if err := m.Execute(context.Background(), target, lifecycle.Start); err != nil {
			t.Fatal(err)
		}
		child := processQAChild(t, g.files[cfg.Role], exe)
		if err := child.Signal(syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		started := time.Now()
		err := m.Execute(ctx, target, lifecycle.Stop)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("uncertain stop was successful: %v", err)
		}
		if elapsed := time.Since(started); elapsed > 3*time.Second {
			t.Fatalf("unbounded stop: %s", elapsed)
		}
		processQAReleased(t, child.Pid, cfg.Listen)
		assertWitness(t)
	})

	t.Run("broker persists unknown on an owned stop timeout", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleRelay)
		m, target, cfg := g.manager(t), g.target(contract.RoleRelay), g.configs[contract.RoleRelay]
		journalDir := filepath.Join(g.options.ScopeRoot, "broker-journal")
		broker, err := lifecycle.Open(context.Background(), lifecycle.Options{JournalDir: journalDir, Targets: []lifecycle.Target{target}, Manager: m, OperationTimeout: 3 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := broker.Shutdown(context.Background()); err != nil {
				t.Errorf("broker cleanup: %v", err)
			}
		})
		if op, err := broker.Run(context.Background(), "install-rejected-before-journal", "process-qa", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Install}); err == nil || op.ID != "" {
			t.Fatalf("unsupported install accepted: %+v %v", op, err)
		}
		start, err := broker.Run(context.Background(), "start-owned-native-daemon", "process-qa", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Start})
		if err != nil || start.State != "succeeded" {
			t.Fatalf("broker native start: %+v %v", start, err)
		}
		child := processQAChild(t, g.files[cfg.Role], exe)
		if err := child.Signal(syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		stop, err := broker.Run(ctx, "stop-owned-native-timeout", "process-qa", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Stop})
		if err != nil || stop.State != "unknown" {
			t.Fatalf("uncertain native stop not persisted unknown: %+v %v", stop, err)
		}
		processQAReleased(t, child.Pid, cfg.Listen)
		stored, err := broker.GetOperation(context.Background(), stop.ID)
		if err != nil || stored.State != "unknown" {
			t.Fatalf("durable timeout state: %+v %v", stored, err)
		}
		if err := broker.Shutdown(context.Background()); err != nil {
			t.Fatal(err)
		}
		reopened, err := lifecycle.Open(context.Background(), lifecycle.Options{JournalDir: journalDir, Targets: []lifecycle.Target{target}, Manager: m, OperationTimeout: 3 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Shutdown(context.Background())
		replayed, err := reopened.Run(context.Background(), "stop-owned-native-timeout", "process-qa", lifecycle.Request{TargetID: target.ID, Action: lifecycle.Stop})
		if err != nil || replayed.ID != stop.ID || replayed.State != "unknown" {
			t.Fatalf("unknown operation replayed: %+v %v", replayed, err)
		}
		assertWitness(t)
	})

	t.Run("occupied witness listener is not adopted or signaled", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleExit)
		cfg := g.configs[contract.RoleExit]
		cfg.Listen = witnessCfg.Listen
		body, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(g.files[cfg.Role], body, 0600); err != nil {
			t.Fatal(err)
		}
		g.configs[cfg.Role] = cfg
		m, target := g.manager(t), g.target(cfg.Role)
		if err := m.Execute(context.Background(), target, lifecycle.Start); err == nil {
			t.Fatal("external listener adopted as an owned child")
		}
		if state, err := m.Observe(context.Background(), target); err != nil || state != "stopped" {
			t.Fatalf("external process entered owned inventory: %s %v", state, err)
		}
		if err := m.Execute(context.Background(), target, lifecycle.Stop); err != nil {
			t.Fatal(err)
		}
		assertWitness(t)
	})

	t.Run("shutdown drains children and fences future starts", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleController, contract.RoleRelay, contract.RoleExit)
		m := g.manager(t)
		children := map[contract.Role]*os.Process{}
		for role := range g.configs {
			if err := m.Execute(context.Background(), g.target(role), lifecycle.Start); err != nil {
				t.Fatal(err)
			}
			children[role] = processQAChild(t, g.files[role], exe)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := m.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		for role, cfg := range g.configs {
			processQAReleased(t, children[role].Pid, cfg.Listen)
			if m.Validate(g.target(role), lifecycle.Start) == nil || m.Execute(context.Background(), g.target(role), lifecycle.Restart) == nil {
				t.Fatal("shutdown allowed another start")
			}
		}
		replacement := g.manager(t)
		if err := replacement.Shutdown(context.Background()); err != nil {
			t.Fatalf("scope remained locked after child Wait: %v", err)
		}
		assertWitness(t)
	})

	t.Run("concurrent starts own a single child", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleRelay)
		m, target := g.manager(t), g.target(contract.RoleRelay)
		var workers sync.WaitGroup
		errorsC := make(chan error, 4)
		for range 4 {
			workers.Go(func() { errorsC <- m.Execute(context.Background(), target, lifecycle.Start) })
		}
		workers.Wait()
		close(errorsC)
		for err := range errorsC {
			if err != nil {
				t.Fatal(err)
			}
		}
		child := processQAChild(t, g.files[contract.RoleRelay], exe)
		if err := m.Shutdown(context.Background()); err != nil {
			t.Fatal(err)
		}
		processQAReleased(t, child.Pid, g.configs[contract.RoleRelay].Listen)
		assertWitness(t)
	})

	t.Run("independent managers cannot share a live daemon state", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleRelay)
		nested := filepath.Join(g.options.ScopeRoot, "independent-manager")
		sharedState := filepath.Join(nested, "shared-state")
		if err := os.MkdirAll(sharedState, 0700); err != nil {
			t.Fatal(err)
		}
		cfg := g.configs[contract.RoleRelay]
		cfg.StateDir = sharedState
		body, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(g.files[cfg.Role], body, 0600); err != nil {
			t.Fatal(err)
		}
		g.configs[cfg.Role] = cfg
		copyFile := func(source, name string) string {
			body, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			dest := filepath.Join(nested, name)
			if err := os.WriteFile(dest, body, 0600); err != nil {
				t.Fatal(err)
			}
			return dest
		}
		otherCfg := cfg
		otherCfg.Listen = processQAListen(t)
		otherCfg.CertFile = copyFile(cfg.CertFile, "server.pem")
		otherCfg.KeyFile = copyFile(cfg.KeyFile, "server.key")
		otherCfg.CAFile = copyFile(cfg.CAFile, "ca.pem")
		otherFile := filepath.Join(nested, "relay.json")
		body, err = json.Marshal(otherCfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(otherFile, body, 0600); err != nil {
			t.Fatal(err)
		}
		otherOptions := g.options
		otherOptions.ScopeRoot = nested
		otherOptions.HealthCredentials = lifecycle.ProcessCredentials{CertFile: copyFile(g.options.HealthCredentials.CertFile, "client.pem"), KeyFile: copyFile(g.options.HealthCredentials.KeyFile, "client.key"), CAFile: otherCfg.CAFile}
		otherOptions.Targets = map[string]lifecycle.ProcessTarget{cfg.NodeID: {Target: g.target(cfg.Role), BootstrapFile: otherFile}}
		other := &processQAGroup{options: otherOptions, configs: map[contract.Role]config.Bootstrap{cfg.Role: otherCfg}, files: map[contract.Role]string{cfg.Role: otherFile}}
		first, second, target := g.manager(t), other.manager(t), g.target(cfg.Role)
		if err := first.Execute(context.Background(), target, lifecycle.Start); err != nil {
			t.Fatal(err)
		}
		firstChild := processQAChild(t, g.files[cfg.Role], exe)
		if err := second.Execute(context.Background(), target, lifecycle.Start); err == nil {
			t.Fatal("independent managers both started the same daemon state")
		}
		if _, err := g.status(context.Background(), cfg); err != nil {
			t.Fatalf("second manager disrupted first: %v", err)
		}
		if child := processQAChild(t, g.files[cfg.Role], exe); child.Pid != firstChild.Pid {
			t.Fatal("first owned child changed")
		}
		unused, err := net.Listen("tcp", otherCfg.Listen)
		if err != nil {
			t.Fatalf("rejected second child leaked listener: %v", err)
		}
		_ = unused.Close()
		if err := first.Execute(context.Background(), target, lifecycle.Stop); err != nil {
			t.Fatal(err)
		}
		processQAReleased(t, firstChild.Pid, cfg.Listen)
		if err := second.Execute(context.Background(), target, lifecycle.Start); err != nil {
			t.Fatalf("daemon lifetime lock not released: %v", err)
		}
		secondChild := processQAChild(t, otherFile, exe)
		if err := second.Execute(context.Background(), target, lifecycle.Stop); err != nil {
			t.Fatal(err)
		}
		processQAReleased(t, secondChild.Pid, otherCfg.Listen)
		assertWitness(t)
	})

	t.Run("failed readiness deadline kills and waits its daemon", func(t *testing.T) {
		g := processQAGroupFor(t, exe, pin, contract.RoleExit)
		cfg := g.configs[contract.RoleExit]
		// Durable revocation permits the actual daemon to listen but denies the
		// status probe. This exercises timeout cleanup after a real spawn.
		db, err := store.Open(context.Background(), cfg.StateDir)
		if err != nil {
			t.Fatal(err)
		}
		clientPEM, err := os.ReadFile(g.options.HealthCredentials.CertFile)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		block, _ := pem.Decode(clientPEM)
		if block == nil {
			db.Close()
			t.Fatal("missing management fixture certificate")
		}
		clientLeaf, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		clientID, err := identity.FromCertificate(clientLeaf)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		// Register the signed fixture leaf through the existing grant/commit API.
		publicKey, err := x509.MarshalPKIXPublicKey(clientLeaf.PublicKey)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		publicDigest := sha256.Sum256(publicKey)
		now := time.Now()
		_, grant, err := enrollment.NewGrant(clientID, now, time.Minute)
		if err == nil {
			err = db.RegisterGrant(context.Background(), grant)
		}
		if err == nil {
			err = db.CommitEnrollment(context.Background(), enrollment.Commit{TokenHash: grant.TokenHash, NodeID: clientID.NodeID, Role: clientID.Role, PublicKeyHash: hex.EncodeToString(publicDigest[:]), CertPEM: clientPEM, Now: now})
		}
		if err == nil {
			err = db.RevokeIdentity(context.Background(), clientID.NodeID)
		}
		err = errors.Join(err, db.Close())
		if err != nil {
			t.Fatal(err)
		}
		g.options.StartTimeout = 200 * time.Millisecond
		m, target := g.manager(t), g.target(cfg.Role)
		started := time.Now()
		if err := m.Execute(context.Background(), target, lifecycle.Start); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("readiness denial did not time out: %v", err)
		}
		if time.Since(started) > 3*time.Second {
			t.Fatal("start deadline cleanup was unbounded")
		}
		if state, err := m.Observe(context.Background(), target); err != nil || state != "stopped" {
			t.Fatalf("failed readiness left a child: %s %v", state, err)
		}
		if listener, err := net.Listen("tcp", cfg.Listen); err != nil {
			t.Fatalf("failed readiness leaked listener: %v", err)
		} else {
			listener.Close()
		}
		assertWitness(t)
	})
}
