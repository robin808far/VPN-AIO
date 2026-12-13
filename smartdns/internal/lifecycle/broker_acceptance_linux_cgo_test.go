//go:build linux && cgo

package lifecycle

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

type serializedManager struct {
	first   chan struct{}
	release chan struct{}
	calls   atomic.Int32
	active  atomic.Int32
	overlap atomic.Bool
}

func (m *serializedManager) Validate(Target, Action) error { return nil }
func (m *serializedManager) Execute(ctx context.Context, _ Target, _ Action) error {
	if m.active.Add(1) != 1 {
		m.overlap.Store(true)
	}
	defer m.active.Add(-1)
	if m.calls.Add(1) == 1 {
		close(m.first)
		select {
		case <-m.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
func (m *serializedManager) Observe(context.Context, Target) (string, error) { return "stopped", nil }

func TestBrokerSerializesConflictingRequestsAndDuplicateKeys(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &serializedManager{first: make(chan struct{}), release: make(chan struct{})}
	o := Options{JournalDir: filepath.Join(t.TempDir(), "broker"), Targets: []Target{{ID: id, Role: contract.RoleController, Owned: true, Local: true}}, Manager: m, OperationTimeout: 5 * time.Second}
	b, err := Open(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown(context.Background())
	if other, err := Open(t.Context(), o); !errors.Is(err, store.ErrOwned) {
		if other != nil {
			other.Shutdown(context.Background())
		}
		t.Fatalf("second executor owner admitted: %v", err)
	}
	result := make(chan error, 3)
	r := Request{TargetID: id, Action: Stop}
	go func() { _, err := b.Run(t.Context(), "original-key-123456", "operator", r); result <- err }()
	<-m.first
	go func() { _, err := b.Run(t.Context(), "fresh-key-123456789", "operator", r); result <- err }()
	go func() { _, err := b.Run(t.Context(), "original-key-123456", "operator", r); result <- err }()
	close(m.release)
	for range 3 {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	if m.calls.Load() != 2 || m.overlap.Load() {
		t.Fatalf("effects not serialized/idempotent: calls=%d overlap=%v", m.calls.Load(), m.overlap.Load())
	}
}

func TestBrokerShutdownRetainsNativeOwnerUntilEffectFinishes(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &serializedManager{first: make(chan struct{}), release: make(chan struct{})}
	dir := filepath.Join(t.TempDir(), "broker")
	b, err := Open(t.Context(), Options{JournalDir: dir, Targets: []Target{{ID: id, Role: contract.RoleController, Owned: true, Local: true}}, Manager: m, OperationTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := b.Run(t.Context(), "original-key-123456", "operator", Request{TargetID: id, Action: Stop})
		done <- err
	}()
	<-m.first
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = b.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("deadline ignored: %v", err)
	}
	if j, err := store.OpenJournal(t.Context(), dir); !errors.Is(err, store.ErrOwned) {
		if j != nil {
			j.Close()
		}
		t.Fatalf("owner released early: %v", err)
	}
	close(m.release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = b.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	j, err := store.OpenJournal(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
}
