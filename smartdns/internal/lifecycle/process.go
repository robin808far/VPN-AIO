package lifecycle

import (
	"context"
	"errors"
	"time"
)

// ProcessTarget is an explicitly owned local daemon, never a PID to adopt.
type ProcessTarget struct {
	Target        Target
	BootstrapFile string
}

// ProcessCredentials is a pre-enrolled controller identity authorized by each
// target. All three files must be private files inside ScopeRoot. These are
// readiness credentials, not credentials inherited by the child environment.
type ProcessCredentials struct {
	CertFile string
	KeyFile  string
	CAFile   string
}

// ProcessOptions describes an immutable inventory for a single manager. The
// caller must use one canonical broker JournalDir for this inventory. A Linux
// lifetime lock also prevents concurrent managers for the same ScopeRoot; it
// does not replace the daemon's independent lifetime state-directory lock.
// Executable is an absolute, non-symlink, SHA256-pinned smartdnsd binary. No
// install, update, uninstall, shell, unit or arbitrary argument API is provided.
type ProcessOptions struct {
	ScopeRoot        string
	Executable       string
	ExecutableSHA256 string
	// Artifact binds a staged executable to its exact active receipt. Required
	// for .smartdns-artifacts paths; copied at construction and checked on start.
	Artifact          *ArtifactReceipt
	Targets           map[string]ProcessTarget
	HealthCredentials ProcessCredentials
	StartTimeout      time.Duration // default 5s, maximum 30s
	StopTimeout       time.Duration // default 5s, maximum 10s
	KillTimeout       time.Duration // default 2s, maximum 5s, includes Wait
	ProbeInterval     time.Duration // default 25ms, maximum 1s
	ProbeTimeout      time.Duration // default 500ms, maximum 2s
}

var ErrProcessUnavailable = errors.New("lifecycle_unavailable: owned daemon processes require Linux")

type processBackend interface {
	validate(Target, Action) error
	execute(context.Context, Target, Action) error
	observe(context.Context, Target) (string, error)
	shutdown(context.Context) error
}

// ProcessManager implements Manager for children it started itself. Construct
// it with NewProcessManager and call Shutdown before releasing the enclosing
// scope. A zero value fails closed on every operation.
type ProcessManager struct{ backend processBackend }

func NewProcessManager(options ProcessOptions) (*ProcessManager, error) {
	backend, err := newProcessBackend(options)
	if err != nil {
		return nil, err
	}
	return &ProcessManager{backend: backend}, nil
}

// Validate performs no process, journal, network or filesystem mutation.
func (m *ProcessManager) Validate(target Target, action Action) error {
	if m == nil || m.backend == nil {
		return ErrProcessUnavailable
	}
	return m.backend.validate(target, action)
}

func (m *ProcessManager) Execute(ctx context.Context, target Target, action Action) error {
	if m == nil || m.backend == nil {
		return ErrProcessUnavailable
	}
	return m.backend.execute(ctx, target, action)
}

func (m *ProcessManager) Observe(ctx context.Context, target Target) (string, error) {
	if m == nil || m.backend == nil {
		return "unknown", ErrProcessUnavailable
	}
	return m.backend.observe(ctx, target)
}

// Shutdown permanently rejects new starts, drains only owned children and
// releases the scope lock only after their Wait calls have completed. It never
// closes or otherwise owns the broker or its journal.
func (m *ProcessManager) Shutdown(ctx context.Context) error {
	if m == nil || m.backend == nil {
		return ErrProcessUnavailable
	}
	return m.backend.shutdown(ctx)
}
