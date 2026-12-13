// Package lifecycle coordinates typed, owned management effects. The production
// host executor is intentionally unavailable until native qualification.
package lifecycle

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

type Action string

const (
	Install   Action = "install"
	Start     Action = "start"
	Stop      Action = "stop"
	Restart   Action = "restart"
	Update    Action = "update"
	Uninstall Action = "uninstall"
)

func (a Action) Valid() bool {
	return a == Install || a == Start || a == Stop || a == Restart || a == Update || a == Uninstall
}

type Target struct {
	ID    string
	Role  contract.Role
	Owned bool
	Local bool
}

type Request struct {
	TargetID string           `json:"targetId"`
	Action   Action           `json:"action"`
	Artifact *ArtifactRequest `json:"artifact,omitempty"`
}

// ArtifactRequest selects an exact trusted inventory entry, never a source path
// or URL supplied by a caller. Omission preserves legacy request body digests.
type ArtifactRequest struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

type Journal interface {
	AcceptOperation(context.Context, string, contract.Operation) (contract.Operation, bool, error)
	AdvanceOperation(context.Context, string, string, string) error
}
type Manager interface {
	Validate(Target, Action) error
	Execute(context.Context, Target, Action) error
	Observe(context.Context, Target) (string, error)
}

// RequestManager is optional for existing managers. Artifact requests require
// both methods; they are never dispatched through the legacy Execute method.
type RequestManager interface {
	Manager
	ValidateRequest(Target, Request) error
	ExecuteRequest(context.Context, Target, Request) error
}

type Broker struct {
	journal      Journal
	manager      Manager
	targets      map[string]Target
	timeout      time.Duration
	gate         chan struct{}
	stopping     chan struct{}
	finished     chan struct{}
	mu           sync.Mutex
	poisoned     error
	closing      bool
	closeErr     error
	closeJournal func() error
}

type Options struct {
	JournalDir       string
	Targets          []Target
	Manager          Manager
	OperationTimeout time.Duration
}

// Open is the only production bootstrap: an exclusive OS owner recovers the
// journal before any executor can run. Targets are copied and never replaced.
func Open(ctx context.Context, o Options) (*Broker, error) {
	if o.Manager == nil || o.OperationTimeout <= 0 || o.OperationTimeout > 5*time.Minute || len(o.Targets) == 0 || len(o.Targets) > 100 {
		return nil, errors.New("invalid lifecycle options")
	}
	targets := make(map[string]Target, len(o.Targets))
	for _, t := range o.Targets {
		if !contract.ValidID(t.ID) || !t.Role.Valid() || !t.Owned || !t.Local {
			return nil, errors.New("invalid or unowned lifecycle target")
		}
		if _, exists := targets[t.ID]; exists {
			return nil, errors.New("duplicate lifecycle target")
		}
		targets[t.ID] = t
	}
	j, err := store.OpenJournal(ctx, o.JournalDir)
	if err != nil {
		return nil, err
	}
	b := &Broker{journal: j, manager: o.Manager, targets: targets, timeout: o.OperationTimeout, gate: make(chan struct{}, 1), stopping: make(chan struct{}), finished: make(chan struct{}), closeJournal: j.Close}
	b.gate <- struct{}{}
	return b, nil
}

// Shutdown stops admission immediately. A deadline does not release journal
// ownership while an effect is still running: cleanup continues after it exits.
func (b *Broker) Shutdown(ctx context.Context) error {
	if b.journal == nil {
		return errors.New("lifecycle_unavailable")
	}
	b.mu.Lock()
	if !b.closing {
		b.closing = true
		close(b.stopping)
		go func() {
			<-b.gate
			err := b.closeJournal()
			b.mu.Lock()
			b.closeErr = err
			b.mu.Unlock()
			close(b.finished)
		}()
	}
	b.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-b.finished:
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.closeErr
	}
}

func (b *Broker) poison(err error) {
	b.mu.Lock()
	b.poisoned = err
	b.mu.Unlock()
}

func (b *Broker) enter(ctx context.Context) error {
	if b.journal == nil || b.manager == nil || b.gate == nil {
		return errors.New("lifecycle_unavailable")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-b.stopping:
		return errors.New("lifecycle_stopping")
	case <-b.gate:
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closing || b.poisoned != nil || ctx.Err() != nil {
		b.gate <- struct{}{}
		return errors.Join(errors.New("lifecycle_unavailable"), b.poisoned, ctx.Err())
	}
	return nil
}

func (b *Broker) GetOperation(ctx context.Context, id string) (contract.Operation, error) {
	if err := b.enter(ctx); err != nil {
		return contract.Operation{}, err
	}
	defer func() { b.gate <- struct{}{} }()
	j, ok := b.journal.(interface {
		GetOperation(context.Context, string) (contract.Operation, error)
	})
	if !ok {
		return contract.Operation{}, errors.New("journal read unavailable")
	}
	return j.GetOperation(ctx, id)
}

func (b *Broker) Run(ctx context.Context, key, actor string, r Request) (contract.Operation, error) {
	var empty contract.Operation
	if r.Artifact != nil {
		pin := *r.Artifact
		r.Artifact = &pin
	}
	if err := b.enter(ctx); err != nil {
		return empty, err
	}
	defer func() { b.gate <- struct{}{} }()
	t, ok := b.targets[r.TargetID]
	if !ok || !contract.ValidID(t.ID) || t.ID != r.TargetID || !t.Role.Valid() || !t.Owned || !t.Local || !r.Action.Valid() || len(key) < 16 || len(key) > 128 || actor == "" || len(actor) > 128 {
		return empty, errors.New("invalid or unowned lifecycle target")
	}
	if err := b.manager.Validate(t, r.Action); err != nil {
		return empty, err
	}
	requestManager, requestAware := b.manager.(RequestManager)
	if r.Artifact != nil && !requestAware {
		return empty, errors.New("artifact request requires a request-aware lifecycle manager")
	}
	if requestAware {
		validation := r
		if r.Artifact != nil {
			pin := *r.Artifact
			validation.Artifact = &pin
		}
		if err := requestManager.ValidateRequest(t, validation); err != nil {
			return empty, err
		}
	}
	ctx, cancelOperation := context.WithTimeout(ctx, b.timeout)
	defer cancelOperation()
	id, err := newID()
	if err != nil {
		return empty, err
	}
	body, err := json.Marshal(r)
	if err != nil {
		return empty, err
	}
	digest := sha256.Sum256(body)
	now := time.Now().UTC()
	op := contract.Operation{ID: id, TargetID: t.ID, Actor: actor, Action: string(r.Action), BodyDigest: hex.EncodeToString(digest[:]), State: "queued", CreatedAt: now, UpdatedAt: now}
	op, existing, err := b.journal.AcceptOperation(ctx, key, op)
	if err != nil || existing {
		if err != nil && !errors.Is(err, store.ErrConflict) {
			b.poison(err)
		}
		return op, err
	}
	if err = b.journal.AdvanceOperation(ctx, op.ID, "queued", "running"); err != nil {
		op.State = "unknown"
		b.poison(err)
		return op, err
	}
	op.State = "running"
	// A manager error may occur after an effect. Record unknown, never retry here.
	if requestAware {
		err = requestManager.ExecuteRequest(ctx, t, r)
	} else {
		err = b.manager.Execute(ctx, t, r.Action)
	}
	if err != nil {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		op.State = "unknown"
		if saveErr := b.journal.AdvanceOperation(saveCtx, op.ID, "running", "unknown"); saveErr != nil {
			b.poison(saveErr)
			return op, saveErr
		}
		op.State = "unknown"
		if requestAware {
			return op, err
		}
		return op, nil
	}
	observed, observeErr := b.manager.Observe(ctx, t)
	state := "unknown"
	if observeErr == nil && ((r.Action == Stop && observed == "stopped") || (r.Action == Start || r.Action == Restart) && observed == "running" || (r.Action == Install || r.Action == Update) && observed == "installed" || r.Action == Uninstall && observed == "not_installed") {
		state = "succeeded"
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = b.journal.AdvanceOperation(saveCtx, op.ID, "running", state); err != nil {
		op.State = "unknown"
		b.poison(err)
		return op, err
	}
	op.State = state
	op.UpdatedAt = time.Now().UTC()
	if requestAware && state == "unknown" {
		return op, errors.Join(errors.New("lifecycle observation did not confirm the requested effect"), observeErr)
	}
	return op, nil
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

type UnavailableManager struct{}

func (UnavailableManager) Validate(Target, Action) error { return errors.New("lifecycle_unavailable") }

func (UnavailableManager) Execute(context.Context, Target, Action) error {
	return errors.New("lifecycle_unavailable: native host executor is not enabled in P0-A")
}
func (UnavailableManager) Observe(context.Context, Target) (string, error) {
	return "unknown", errors.New("lifecycle_unavailable")
}
