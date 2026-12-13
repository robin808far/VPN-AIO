//go:build linux

package lifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

const hostSocketName = ".smartdns-host.sock"

func loadHostInventory(ctx context.Context, file string) (HostInventory, error) {
	var empty HostInventory
	if ctx.Err() != nil || processPrivatePath(file, false, false) != nil {
		return empty, ErrHostUnavailable
	}
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return empty, ErrHostUnavailable
	}
	defer f.Close()
	opened, err := f.Stat()
	current, pathErr := os.Lstat(file)
	if err != nil || pathErr != nil || !os.SameFile(opened, current) || !opened.Mode().IsRegular() {
		return empty, ErrHostUnavailable
	}
	i, err := DecodeHostInventory(f)
	if err != nil || ctx.Err() != nil || processPrivatePath(i.ScopeRoot, true, false) != nil ||
		!artifactChild(i.ScopeRoot, file) || artifactWithin(i.JournalDir, file) || len(filepath.Join(i.ScopeRoot, hostSocketName)) > 107 {
		return empty, ErrHostUnavailable
	}
	return i, nil
}

func hostSocketInfo(path string) (os.FileInfo, error) {
	if processNoSymlinks(path) != nil {
		return nil, ErrHostUnavailable
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm()&0077 != 0 {
		return nil, ErrHostUnavailable
	}
	return info, nil
}

func hostSameUID(c *net.UnixConn) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	var cred *syscall.Ucred
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		cred, sockErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return false
	}
	return sockErr == nil && cred != nil && cred.Uid == uint32(os.Geteuid())
}

// Only an exclusive ProcessManager owner can reclaim an abandoned socket, and
// only ECONNREFUSED proves it has no listener. A live/slow/foreign path is kept.
func hostListen(ctx context.Context, scope string) (*net.UnixListener, os.FileInfo, error) {
	path := filepath.Join(scope, hostSocketName)
	if info, err := os.Lstat(path); err == nil {
		prior, err := hostSocketInfo(path)
		if err != nil || !os.SameFile(info, prior) {
			return nil, nil, ErrHostUnavailable
		}
		dialCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		conn, dialErr := (&net.Dialer{}).DialContext(dialCtx, "unix", path)
		cancel()
		if conn != nil {
			conn.Close()
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) {
			return nil, nil, ErrHostUnavailable
		}
		now, err := hostSocketInfo(path)
		if err != nil || !os.SameFile(prior, now) {
			return nil, nil, ErrHostUnavailable
		}
		if err := os.Remove(path); err != nil {
			return nil, nil, ErrHostUnavailable
		}
	} else if !os.IsNotExist(err) {
		return nil, nil, ErrHostUnavailable
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, nil, ErrHostUnavailable
	}
	l.SetUnlinkOnClose(false)
	if err := os.Chmod(path, 0600); err != nil {
		l.Close()
		return nil, nil, ErrHostUnavailable
	}
	info, err := hostSocketInfo(path)
	if err != nil {
		l.Close()
		return nil, nil, err
	}
	return l, info, nil
}

type hostConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *hostConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}

type hostListener struct {
	*net.UnixListener
	slots chan struct{}
}

func (l *hostListener) Accept() (net.Conn, error) {
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if !hostSameUID(c) {
			c.Close()
			continue
		}
		select {
		case l.slots <- struct{}{}:
			return &hostConn{Conn: c, release: func() { <-l.slots }}, nil
		default:
			c.Close()
		}
	}
}

// Request awareness preserves the actual execution error in Broker.Run while
// retaining its durable unknown fence and existing operation schema.
type hostEffects struct{ *ProcessManager }

func (m hostEffects) ValidateRequest(_ Target, r Request) error {
	if r.Artifact != nil {
		return ErrHostUnavailable
	}
	return nil
}
func (m hostEffects) ExecuteRequest(ctx context.Context, t Target, r Request) error {
	return m.Execute(ctx, t, r.Action)
}

type hostHandler struct {
	inventory HostInventory
	manager   *ProcessManager
	broker    *Broker
	mu        sync.Mutex
	closing   bool
	active    sync.WaitGroup
}

func (h *hostHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if h.closing {
		h.mu.Unlock()
		http.Error(w, "host_stopping", 503)
		return
	}
	h.active.Add(1)
	h.mu.Unlock()
	defer h.active.Done()
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost || r.URL.RequestURI() != "/host/v1/call" || r.Host != "smartdns-host" {
		http.Error(w, "invalid_host_request", 400)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var request HostRequest
	if err != nil || contract.DecodeJSON(bytes.NewReader(body), &request) != nil || !h.inventory.requestValid(request) {
		http.Error(w, "invalid_host_request", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	target, _ := h.inventory.target(request.TargetID)
	result := HostResult{Format: 1, InventorySHA256: h.inventory.digest(), TargetID: target.ID, Role: target.Role, Action: request.Action, State: "observed"}
	if hostMutation(request.Action) {
		op, err := h.broker.Run(ctx, request.RequestID, "uid:"+strconv.Itoa(os.Geteuid()), Request{TargetID: target.ID, Action: Action(request.Action)})
		result.OperationID, result.State = op.ID, op.State
		if errors.Is(err, store.ErrConflict) {
			// A conflicting key belongs to another intent. Its previous success
			// is not the state or operation ID of this rejected request.
			result.OperationID, result.State = "", "rejected"
		}
		if err != nil || op.State != "succeeded" {
			result.Error = "operation_unconfirmed"
			if op.ID == "" {
				result.State = "rejected"
			}
			if errors.Is(err, context.DeadlineExceeded) {
				result.Error = "deadline_exceeded"
			}
			if errors.Is(err, context.Canceled) {
				result.Error = "cancelled"
			}
		}
	}
	state, observeErr := h.manager.Observe(ctx, target)
	result.Runtime = state
	result.Health = contract.Health{Control: state, Data: "not_available"}
	if state == "running" {
		result.Health.Control = "ready"
	}
	if observeErr != nil {
		result.Runtime, result.Health.Control = "unknown", "unknown"
		if result.Error == "" {
			result.Error = "observation_unavailable"
		}
	}
	result.ObservedAt = time.Now().UTC()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func serveHost(ctx context.Context, file string, ready func()) error {
	if !store.NativeAvailable() {
		return ErrHostPlatform
	}
	i, err := loadHostInventory(ctx, file)
	if err != nil {
		return err
	}
	target := i.Targets[0]
	options := ProcessOptions{ScopeRoot: i.ScopeRoot, Executable: i.Executable, ExecutableSHA256: i.ExecutableSHA256, Artifact: i.Artifact,
		Targets:           map[string]ProcessTarget{target.ID: {Target: Target{ID: target.ID, Role: target.Role, Owned: true, Local: true}, BootstrapFile: target.BootstrapFile}},
		HealthCredentials: ProcessCredentials(i.Credentials), StartTimeout: time.Duration(i.StartTimeoutMS) * time.Millisecond,
		StopTimeout: time.Duration(i.StopTimeoutMS) * time.Millisecond, KillTimeout: time.Duration(i.KillTimeoutMS) * time.Millisecond}
	manager, err := NewProcessManager(options)
	if err != nil {
		return ErrHostUnavailable
	}
	// Cleanup failure deliberately retains locks. It cannot authorize another
	// manager or close the journal while an owned child may still execute.
	var broker *Broker
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if manager.Shutdown(cleanup) == nil && broker != nil {
			_ = broker.Shutdown(cleanup)
		}
	}()
	// Reuse the validated, bounded immutable launch already owned by this
	// ProcessManager. Loading the pathname with config.Load before construction
	// could block on a special file and bypass the private launch boundary.
	native := manager.backend.(*linuxProcessManager)
	cfg := native.launch[target.ID].config
	if artifactWithin(cfg.StateDir, i.JournalDir) || artifactWithin(i.JournalDir, cfg.StateDir) {
		return ErrHostUnavailable
	}
	// Reclaim only after the process lifetime scope lock has been acquired. A
	// foreign socket is rejected before journal bootstrap/recovery is attempted.
	listener, socketIdentity, err := hostListen(ctx, i.ScopeRoot)
	if err != nil {
		return err
	}
	defer listener.Close()
	defer func() {
		if now, err := hostSocketInfo(filepath.Join(i.ScopeRoot, hostSocketName)); err == nil && os.SameFile(socketIdentity, now) {
			_ = os.Remove(filepath.Join(i.ScopeRoot, hostSocketName))
		}
	}()
	owned, _ := i.target(target.ID)
	broker, err = Open(ctx, Options{JournalDir: i.JournalDir, Targets: []Target{owned}, Manager: hostEffects{manager}, OperationTimeout: 55 * time.Second})
	if err != nil {
		return ErrHostUnavailable
	}
	life, cancelLife := context.WithCancel(ctx)
	defer cancelLife()
	handler := &hostHandler{inventory: i, manager: manager, broker: broker}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 65 * time.Second, IdleTimeout: time.Second,
		MaxHeaderBytes: 4096, ErrorLog: log.New(io.Discard, "", 0), BaseContext: func(net.Listener) context.Context { return life }}
	server.SetKeepAlivesEnabled(false)
	served := make(chan error, 1)
	go func() { served <- server.Serve(&hostListener{UnixListener: listener, slots: make(chan struct{}, 8)}) }()
	if ready != nil {
		ready()
	}
	select {
	case <-ctx.Done():
	case err = <-served:
		if !errors.Is(err, http.ErrServerClosed) {
			err = ErrHostUnavailable
		} else {
			err = nil
		}
	}
	handler.mu.Lock()
	handler.closing = true
	handler.mu.Unlock()
	cancelLife()
	_ = server.Close()
	drained := make(chan struct{})
	go func() { handler.active.Wait(); close(drained) }()
	cleanup, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	select {
	case <-drained:
	case <-cleanup.Done():
		return ErrHostUnavailable
	}
	if manager.Shutdown(cleanup) != nil {
		return ErrHostUnavailable
	}
	if broker.Shutdown(cleanup) != nil {
		return ErrHostUnavailable
	}
	return err
}

func callHost(ctx context.Context, file, action, targetID, requestID string) (HostResult, error) {
	var result HostResult
	i, err := loadHostInventory(ctx, file)
	if err != nil {
		return result, err
	}
	request := HostRequest{Format: 1, InventorySHA256: i.digest(), Action: action, TargetID: targetID, RequestID: requestID}
	if !i.requestValid(request) {
		return result, ErrHostUnavailable
	}
	path := filepath.Join(i.ScopeRoot, hostSocketName)
	prior, err := hostSocketInfo(path)
	if err != nil {
		return result, ErrHostUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true, ResponseHeaderTimeout: 60 * time.Second, MaxResponseHeaderBytes: 4096,
		DialContext: func(dialCtx context.Context, _, _ string) (net.Conn, error) {
			c, err := (&net.Dialer{Timeout: time.Second}).DialContext(dialCtx, "unix", path)
			if err != nil {
				return nil, ErrHostUnavailable
			}
			u, ok := c.(*net.UnixConn)
			now, pathErr := hostSocketInfo(path)
			if !ok || !hostSameUID(u) || pathErr != nil || !os.SameFile(prior, now) {
				c.Close()
				return nil, ErrHostUnavailable
			}
			return c, nil
		}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	body, _ := json.Marshal(request)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://smartdns-host/host/v1/call", bytes.NewReader(body))
	if err != nil {
		return result, ErrHostUnavailable
	}
	response, err := client.Do(r)
	if err != nil {
		return result, ErrHostUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return result, ErrHostUnavailable
	}
	body, err = io.ReadAll(io.LimitReader(response.Body, (16<<10)+1))
	var fields map[string]json.RawMessage
	complete := json.Unmarshal(body, &fields) == nil && len(fields) == 11
	for _, name := range []string{"format", "inventorySHA256", "targetId", "role", "runtime", "health", "observedAt", "operationId", "action", "state", "error"} {
		if len(fields[name]) == 0 || bytes.Equal(bytes.TrimSpace(fields[name]), []byte("null")) {
			complete = false
		}
	}
	if err != nil || len(body) > 16<<10 || !complete || contract.DecodeJSON(bytes.NewReader(body), &result) != nil || !i.resultValid(request, result) || ctx.Err() != nil {
		return HostResult{}, ErrHostUnavailable
	}
	return result, nil
}
