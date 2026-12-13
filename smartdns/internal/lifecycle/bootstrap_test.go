package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestUnbootstrappedBrokerCannotExecute(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &fakeManager{}
	b := Broker{}
	_, err := b.Run(context.Background(), "1234567890123456", "operator", Request{TargetID: id, Action: Stop})
	if err == nil || m.calls != 0 {
		t.Fatalf("unbootstrapped broker executed: calls=%d err=%v", m.calls, err)
	}
}

type terminalFailureJournal struct{ memoryJournal }

func (j *terminalFailureJournal) AdvanceOperation(ctx context.Context, id, from, to string) error {
	if to == "succeeded" || to == "unknown" {
		return errors.New("durability failure")
	}
	return j.memoryJournal.AdvanceOperation(ctx, id, from, to)
}

func TestPersistenceFailureAfterEffectIsUnknown(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &fakeManager{}
	b := fixtureBroker(&terminalFailureJournal{}, m, map[string]Target{id: {ID: id, Role: contract.RoleRelay, Owned: true, Local: true}})
	op, err := b.Run(context.Background(), "1234567890123456", "operator", Request{TargetID: id, Action: Stop})
	if err == nil || op.State != "unknown" || m.calls != 1 {
		t.Fatalf("uncertain result not reported: %+v calls=%d err=%v", op, m.calls, err)
	}
	if _, err = b.Run(context.Background(), "new-key-123456789012", "operator", Request{TargetID: id, Action: Stop}); err == nil || m.calls != 1 {
		t.Fatal("poisoned broker admitted another effect")
	}
}

type blockingManager struct {
	started chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (m *blockingManager) Validate(Target, Action) error { return nil }
func (m *blockingManager) Execute(context.Context, Target, Action) error {
	m.calls.Add(1)
	close(m.started)
	<-m.release
	return nil
}
func (m *blockingManager) Observe(context.Context, Target) (string, error) { return "stopped", nil }

func TestBrokerShutdownWaitsForEffectAndFinalization(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &blockingManager{started: make(chan struct{}), release: make(chan struct{})}
	b := fixtureBroker(&memoryJournal{}, m, map[string]Target{id: {ID: id, Role: contract.RoleRelay, Owned: true, Local: true}})
	var closed atomic.Bool
	b.closeJournal = func() error { closed.Store(true); return nil }
	done := make(chan error, 1)
	go func() {
		_, err := b.Run(context.Background(), "1234567890123456", "operator", Request{TargetID: id, Action: Stop})
		done <- err
	}()
	<-m.started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := b.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown deadline lost: %v", err)
	}
	if closed.Load() {
		t.Fatal("journal released while effect active")
	}
	if _, err := b.Run(context.Background(), "new-key-123456789012", "operator", Request{TargetID: id, Action: Start}); err == nil || m.calls.Load() != 1 {
		t.Fatal("shutdown admitted effect")
	}
	close(m.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := b.Shutdown(ctx); err != nil || !closed.Load() {
		t.Fatalf("not drained: %v", err)
	}
}

func TestBrokerWaitingRequestCanCancelWithoutEffect(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &blockingManager{started: make(chan struct{}), release: make(chan struct{})}
	b := fixtureBroker(&memoryJournal{}, m, map[string]Target{id: {ID: id, Role: contract.RoleRelay, Owned: true, Local: true}})
	done := make(chan error, 1)
	go func() {
		_, err := b.Run(context.Background(), "1234567890123456", "operator", Request{TargetID: id, Action: Stop})
		done <- err
	}()
	<-m.started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.Run(ctx, "new-key-123456789012", "operator", Request{TargetID: id, Action: Start}); !errors.Is(err, context.Canceled) || m.calls.Load() != 1 {
		t.Fatal("waiting cancellation executed")
	}
	close(m.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := b.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
