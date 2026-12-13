//go:build linux && cgo

package integration

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

const processOwnerCrashMarker = "SMARTDNS_QA_MANAGER_READY "

type processOwnerCrashInput struct {
	Options lifecycle.ProcessOptions
	Target  lifecycle.Target
}

// Only diagnostics are captured; private configuration and key bytes never
// enter process output. Bound build/helper output even on an unexpected error.
type processOwnerCrashOutput struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (o *processOwnerCrashOutput) Write(body []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := len(body)
	if remaining := (16 << 10) - o.data.Len(); remaining > 0 {
		_, _ = o.data.Write(body[:min(remaining, len(body))])
	}
	return n, nil
}

func (o *processOwnerCrashOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.data.String()
}

type processOwnerCrashCommand struct {
	cmd     *exec.Cmd
	done    chan struct{}
	waitErr error // accessed only after done closes
}

func processOwnerCrashStart(t *testing.T, cmd *exec.Cmd) *processOwnerCrashCommand {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child := &processOwnerCrashCommand{cmd: cmd, done: make(chan struct{})}
	go func() {
		child.waitErr = cmd.Wait()
		close(child.done)
	}()
	t.Cleanup(func() {
		select {
		case <-child.done:
			return
		default:
		}
		// This is always a retained exec.Cmd handle belonging to this test.
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-child.done:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			select {
			case <-child.done:
			case <-time.After(2 * time.Second):
				t.Error("owned crash-test command did not complete Wait after kill")
			}
		}
	})
	return child
}

type processOwnerCrashState struct {
	state     string
	parentPID int
	started   string
}

func processOwnerCrashReadState(pid int) (processOwnerCrashState, error) {
	var result processOwnerCrashState
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return result, err
	}
	// comm is parenthesized and may contain spaces or ')'. The subsequent
	// fields start at state (field 3); starttime is field 22, index 19 here.
	end := bytes.LastIndexByte(body, ')')
	if end < 0 {
		return result, errors.New("invalid owned process stat")
	}
	fields := strings.Fields(string(body[end+1:]))
	if len(fields) < 20 {
		return result, errors.New("incomplete owned process stat")
	}
	parentPID, err := strconv.Atoi(fields[1])
	if err != nil {
		return result, err
	}
	if _, err := strconv.ParseUint(fields[19], 10, 64); err != nil {
		return result, err
	}
	return processOwnerCrashState{state: fields[0], parentPID: parentPID, started: fields[19]}, nil
}

func processOwnerCrashVerifyDaemon(t *testing.T, pid, ownerPID int, executable, bootstrap string) processOwnerCrashState {
	t.Helper()
	if pid <= 1 {
		t.Fatal("helper reported an invalid owned daemon PID")
	}
	state, err := processOwnerCrashReadState(pid)
	if err != nil || state.parentPID != ownerPID || state.state == "Z" || state.state == "X" {
		t.Fatalf("reported daemon is not a live child of the retained helper: %+v %v", state, err)
	}
	expected, err := os.Stat(executable)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.Stat(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil || !os.SameFile(expected, actual) {
		t.Fatalf("reported child executable does not match the built daemon: %v", err)
	}
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		t.Fatal(err)
	}
	args := bytes.Split(bytes.TrimSuffix(body, []byte{0}), []byte{0})
	if len(args) != 3 || string(args[0]) != executable || string(args[1]) != "--config" || string(args[2]) != bootstrap {
		t.Fatal("reported child argv does not match the owned daemon bootstrap")
	}
	return state
}

func processOwnerCrashHelper(t *testing.T, inputPath string) {
	t.Helper()
	file, err := os.Open(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(io.LimitReader(file, (64<<10)+1))
	err = errors.Join(err, file.Close())
	if err != nil || len(body) > 64<<10 {
		t.Fatal("invalid bounded crash helper input")
	}
	var input processOwnerCrashInput
	if err := json.Unmarshal(body, &input); err != nil {
		t.Fatal("invalid crash helper input JSON")
	}
	m, err := lifecycle.NewProcessManager(input.Options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := m.Shutdown(ctx); err != nil {
			t.Errorf("crash helper cleanup: %v", err)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Execute(ctx, input.Target, lifecycle.Start); err != nil {
		t.Fatal(err)
	}
	if state, err := m.Observe(ctx, input.Target); err != nil || state != "running" {
		t.Fatalf("crash helper daemon not ready: %s %v", state, err)
	}
	pt := input.Options.Targets[input.Target.ID]
	child := processQAChild(t, pt.BootstrapFile, input.Options.Executable)
	if _, err := fmt.Fprintf(os.Stdout, "%s%d\n", processOwnerCrashMarker, child.Pid); err != nil {
		t.Fatal(err)
	}
	// EOF permits bounded graceful cleanup on a failed parent assertion. The
	// actual test kills this helper, so no Go defer can stop the daemon for it.
	stdinClosed := make(chan struct{})
	go func() {
		var one [1]byte
		_, _ = os.Stdin.Read(one[:])
		close(stdinClosed)
	}()
	select {
	case <-stdinClosed:
	case <-time.After(20 * time.Second):
		t.Fatal("crash helper owner was not stopped within its lifetime bound")
	}
}

func TestNativeProcessOwnerCrash(t *testing.T) {
	if inputPath := os.Getenv("SMARTDNS_QA_MANAGER_CHILD"); inputPath != "" {
		processOwnerCrashHelper(t, inputPath)
		return
	}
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
	executable := filepath.Join(artifactDir, "smartdnsd")
	buildCtx, buildCancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer buildCancel()
	build := exec.CommandContext(buildCtx, goTool, "build", "-mod=readonly", "-buildvcs=false", "-o", executable, "./cmd/smartdnsd")
	build.Dir = moduleRoot
	build.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=1", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	var buildOutput processOwnerCrashOutput
	build.Stdout, build.Stderr = &buildOutput, &buildOutput
	if err := build.Run(); err != nil {
		t.Fatalf("build real crash-test daemon: %v\n%s", err, buildOutput.String())
	}
	if err := os.Chmod(executable, 0700); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(body)
	pin := hex.EncodeToString(digest[:])

	witness := processQAGroupFor(t, executable, pin, contract.RoleController)
	witnessCfg := witness.configs[contract.RoleController]
	witnessCmd := exec.Command(executable, "--config", witness.files[witnessCfg.Role])
	witnessCmd.Dir, witnessCmd.Env = witness.options.ScopeRoot, []string{"LANG=C"}
	witnessChild := processOwnerCrashStart(t, witnessCmd)
	witnessCtx, witnessCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer witnessCancel()
	for {
		if _, err := witness.status(witnessCtx, witnessCfg); err == nil {
			break
		}
		select {
		case <-witnessChild.done:
			t.Fatalf("independent witness exited: %v", witnessChild.waitErr)
		case <-witnessCtx.Done():
			t.Fatal("independent witness did not become ready")
		case <-time.After(20 * time.Millisecond):
		}
	}
	assertWitness := func() {
		t.Helper()
		select {
		case <-witnessChild.done:
			t.Fatalf("owner crash affected independent witness: %v", witnessChild.waitErr)
		default:
		}
		if _, err := witness.status(context.Background(), witnessCfg); err != nil {
			t.Fatalf("independent witness lost TLS readiness: %v", err)
		}
	}

	g := processQAGroupFor(t, executable, pin, contract.RoleRelay)
	target, cfg := g.target(contract.RoleRelay), g.configs[contract.RoleRelay]
	inputPath := filepath.Join(g.options.ScopeRoot, "manager-input.json")
	body, err = json.Marshal(processOwnerCrashInput{Options: g.options, Target: target})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inputPath, body, 0600); err != nil {
		t.Fatal(err)
	}
	testExecutable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdinR.Close(); _ = stdinW.Close() })
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdoutR.Close(); _ = stdoutW.Close() })
	ownerCmd := exec.Command(testExecutable, "-test.run=^TestNativeProcessOwnerCrash$", "-test.timeout=30s")
	ownerCmd.Dir = g.options.ScopeRoot
	ownerCmd.Env = []string{"LANG=C", "SMARTDNS_QA_MANAGER_CHILD=" + inputPath}
	ownerCmd.Stdin, ownerCmd.Stdout = stdinR, stdoutW
	var ownerOutput processOwnerCrashOutput
	ownerCmd.Stderr = &ownerOutput
	owner := processOwnerCrashStart(t, ownerCmd)
	_ = stdinR.Close()
	_ = stdoutW.Close()
	ready := make(chan int, 1)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		scanner := bufio.NewScanner(stdoutR)
		scanner.Buffer(make([]byte, 1024), 4096)
		for scanner.Scan() {
			line := scanner.Text()
			_, _ = ownerOutput.Write(append([]byte(line), '\n'))
			if strings.HasPrefix(line, processOwnerCrashMarker) {
				if pid, err := strconv.Atoi(strings.TrimPrefix(line, processOwnerCrashMarker)); err == nil {
					select {
					case ready <- pid:
					default:
					}
				}
			}
		}
		if err := scanner.Err(); err != nil {
			_, _ = fmt.Fprintf(&ownerOutput, "helper stdout: %v\n", err)
		}
	}()
	var daemonPID int
	select {
	case daemonPID = <-ready:
	case <-owner.done:
		t.Fatalf("manager helper exited before readiness: %v\n%s", owner.waitErr, ownerOutput.String())
	case <-readerDone:
		t.Fatalf("manager helper did not report its owned child\n%s", ownerOutput.String())
	case <-time.After(7 * time.Second):
		t.Fatalf("manager helper readiness deadline\n%s", ownerOutput.String())
	}
	before := processOwnerCrashVerifyDaemon(t, daemonPID, ownerCmd.Process.Pid, executable, g.files[cfg.Role])
	if _, err := g.status(context.Background(), cfg); err != nil {
		t.Fatalf("helper-owned daemon TLS status: %v", err)
	}
	if duplicate, err := lifecycle.NewProcessManager(g.options); err == nil {
		_ = duplicate.Shutdown(context.Background())
		t.Fatal("second manager acquired the live owner's scope")
	}
	if duplicate, err := store.OpenRuntime(context.Background(), cfg.StateDir); !errors.Is(err, store.ErrOwned) {
		if duplicate != nil {
			_ = duplicate.Close()
		}
		t.Fatalf("live daemon state did not retain its lifetime lock: %v", err)
	}
	assertWitness()

	// Only the retained manager helper handle is killed. The daemon is neither
	// signaled nor adopted by PID: Linux must deliver its configured Pdeathsig.
	if err := ownerCmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-owner.done:
		var exit *exec.ExitError
		if !errors.As(owner.waitErr, &exit) {
			t.Fatalf("manager helper was not terminated by SIGKILL: %v", owner.waitErr)
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
			t.Fatalf("unexpected manager helper exit: %v", owner.waitErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("manager helper was not reaped after SIGKILL")
	}
	deathCtx, deathCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer deathCancel()
	deadState := ""
	for {
		state, statErr := processOwnerCrashReadState(daemonPID)
		dead := os.IsNotExist(statErr)
		if statErr == nil {
			if state.started != before.started {
				t.Fatal("owned daemon PID was reused before its death could be classified")
			}
			dead = state.state == "Z"
			deadState = state.state
		} else if !os.IsNotExist(statErr) {
			t.Fatal(statErr)
		}
		if dead {
			listener, listenErr := (&net.ListenConfig{}).Listen(deathCtx, "tcp", cfg.Listen)
			if listenErr == nil {
				if err := listener.Close(); err != nil {
					t.Fatal(err)
				}
				runtimeState, stateErr := store.OpenRuntime(deathCtx, cfg.StateDir)
				if stateErr == nil {
					if err := runtimeState.Close(); err != nil {
						t.Fatal(err)
					}
					break
				}
				if !errors.Is(stateErr, store.ErrOwned) {
					t.Fatalf("daemon runtime unavailable after owner crash: %v", stateErr)
				}
			}
		}
		select {
		case <-deathCtx.Done():
			t.Fatalf("Pdeathsig did not release the owned daemon PID/listener/runtime lock; last state=%q", deadState)
		case <-time.After(20 * time.Millisecond):
		}
	}
	if deadState == "Z" {
		t.Logf("owned daemon PID %d is a nonexecuting zombie awaiting namespace PID 1; listener and runtime lock are released", daemonPID)
	}
	assertWitness()

	replacement := g.manager(t) // proves the crashed manager's scope lock released
	// Construction and observation must not replay a start. Holding a listener
	// here also prevents a delayed automatic start from claiming readiness.
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		t.Fatalf("new manager started the target during construction: %v", err)
	}
	for range 2 {
		if state, err := replacement.Observe(context.Background(), target); err != nil || state != "stopped" {
			_ = listener.Close()
			t.Fatalf("new manager adopted/replayed the crashed child: %s %v", state, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if state, err := store.OpenRuntime(context.Background(), cfg.StateDir); err != nil {
		t.Fatalf("new manager took runtime ownership without an explicit start: %v", err)
	} else if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := replacement.Execute(ctx, target, lifecycle.Start); err != nil {
		t.Fatalf("explicit restart after owner crash: %v", err)
	}
	restarted := processQAChild(t, g.files[cfg.Role], executable)
	if restarted.Pid == daemonPID {
		t.Fatal("explicit restart did not create a new child")
	}
	if _, err := g.status(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := replacement.Execute(ctx, target, lifecycle.Stop); err != nil {
		t.Fatal(err)
	}
	processQAReleased(t, restarted.Pid, cfg.Listen)
	processQASQLIdentity(t, cfg)
	if err := replacement.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	assertWitness()
}
