//go:build linux

package lifecycle

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// This opt-in qualification is run only by a private mount/net/PID-namespace
// wrapper. A replacement is a child of the Python fixture, never an unrelated
// host process. No PID lookup or numeric signal is used, including cleanup.
func TestProcessManagerDeterministicPIDReuse(t *testing.T) {
	if os.Getenv("SMARTDNS_PID_REUSE_TEST") != "1" {
		t.Skip("requires explicit private PID namespace acceptance runner")
	}
	initial := os.Getenv("SMARTDNS_INITIAL_PID_NS")
	current, err := os.Readlink("/proc/self/ns/pid")
	if err != nil || initial == "" || initial == current {
		t.Fatal("refuse PID reuse outside verified private PID namespace")
	}
	for _, mode := range []string{"stop_completed", "kill_completed", "shutdown_completed"} {
		t.Run(mode, func(t *testing.T) {
			options, target, _ := processQAUnitOptions(t)
			options.StopTimeout, options.KillTimeout = 10*time.Millisecond, 10*time.Millisecond
			manager, err := NewProcessManager(options)
			if err != nil {
				t.Fatal(err)
			}
			m := manager.backend.(*linuxProcessManager)
			t.Cleanup(func() { _ = manager.Shutdown(context.Background()) })
			cmd := exec.Command("/usr/bin/true")
			child, err := processStartOwned(cmd)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-child.done:
			case <-time.After(3 * time.Second):
				t.Fatal("fixture child did not complete Wait")
			}
			if child.waitErr != nil {
				t.Fatal(child.waitErr)
			}
			oldPID := cmd.Process.Pid
			if _, err := os.Stat(fmt.Sprintf("/proc/%d", oldPID)); !os.IsNotExist(err) {
				t.Fatal("original owned child was not reaped")
			}
			// Preserve the actual, now-reaped os.Process and its real done channel.
			m.children[target.ID] = child
			helper := filepath.Join("..", "..", "tests", "helpers", "pid_reuse.py")
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			t.Cleanup(cancel)
			fixture := exec.CommandContext(ctx, "/usr/bin/python3", "-B", helper, strconv.Itoa(oldPID), initial)
			input, err := fixture.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			output, err := fixture.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			fixture.Stderr = os.Stderr
			if err := fixture.Start(); err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(io.LimitReader(output, 32<<10))
			decode := func(value any) {
				t.Helper()
				line, err := reader.ReadBytes('\n')
				if err != nil || json.Unmarshal(line, value) != nil {
					t.Fatalf("PID fixture response unavailable: %v %s", err, line)
				}
			}
			cleaned := false
			t.Cleanup(func() {
				if !cleaned {
					_, _ = io.WriteString(input, "quit\n")
					_ = input.Close()
					if err := fixture.Wait(); err != nil {
						t.Errorf("replacement fixture cleanup: %v", err)
					}
				}
			})
			var ready struct {
				Ready          bool
				ReplacementPID int
				ControllerPID  int
				PIDNamespace   string
			}
			decode(&ready)
			if !ready.Ready || ready.ReplacementPID != oldPID || ready.PIDNamespace != current || ready.ControllerPID != fixture.Process.Pid {
				t.Fatalf("real exact PID reuse not established: %+v", ready)
			}
			type state struct {
				PID, PPID int
				Starttime string
				Signals   []int
			}
			ping := func() state {
				t.Helper()
				if _, err := io.WriteString(input, "ping\n"); err != nil {
					t.Fatal(err)
				}
				var s state
				decode(&s)
				if s.PID != oldPID || s.PPID != fixture.Process.Pid || len(s.Signals) != 0 || s.Starttime == "" {
					t.Fatalf("replacement was adopted, signaled or lost identity: %+v", s)
				}
				return s
			}
			before := ping()
			switch mode {
			case "stop_completed":
				if err := manager.Execute(context.Background(), target, Stop); err == nil {
					t.Fatal("unexpected original exit became a successful stop")
				}
			case "kill_completed":
				if err := m.killAndWait(target.ID, child); err != nil {
					t.Fatal(err)
				}
			case "shutdown_completed":
				if err := manager.Shutdown(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			after := ping()
			if before.PID != after.PID || before.PPID != after.PPID || before.Starttime != after.Starttime {
				t.Fatal("replacement identity changed")
			}
			if _, err := io.WriteString(input, "quit\n"); err != nil {
				t.Fatal(err)
			}
			_ = input.Close()
			var final struct {
				Cleaned   bool
				ReapedPID int
			}
			decode(&final)
			waitErr := fixture.Wait()
			cleaned = true
			if waitErr != nil || !final.Cleaned || final.ReapedPID != oldPID {
				t.Fatalf("replacement did not exit/reap through fixture IPC: %+v %v", final, waitErr)
			}
			if _, err := os.Stat(fmt.Sprintf("/proc/%d", oldPID)); !os.IsNotExist(err) {
				t.Fatal("fixture replacement PID remains")
			}
			t.Logf("exact reused PID=%d originalParent=%d replacementParent=%d namespace=%s mode=%s; replacement alive with zero signals, IPC cleanup/reap confirmed", oldPID, os.Getpid(), ready.ControllerPID, current, mode)
		})
	}
}
