package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

type memoryJournal struct {
	op  contract.Operation
	key string
}

func (j *memoryJournal) AcceptOperation(_ context.Context, key string, op contract.Operation) (contract.Operation, bool, error) {
	if j.key != "" {
		if j.key != key || j.op.TargetID != op.TargetID || j.op.Action != op.Action || j.op.BodyDigest != op.BodyDigest {
			return j.op, true, errors.New("conflict")
		}
		return j.op, true, nil
	}
	j.key = key
	j.op = op
	return op, false, nil
}
func (j *memoryJournal) AdvanceOperation(_ context.Context, id, from, to string) error {
	if j.op.ID != id || j.op.State != from {
		return errors.New("conflict")
	}
	j.op.State = to
	return nil
}

type fakeManager struct {
	calls int
	fail  bool
}

func (m *fakeManager) Validate(Target, Action) error { return nil }

func fixtureBroker(j Journal, m Manager, targets map[string]Target) *Broker {
	b := &Broker{journal: j, manager: m, targets: targets, timeout: time.Second, gate: make(chan struct{}, 1), stopping: make(chan struct{}), finished: make(chan struct{}), closeJournal: func() error { return nil }}
	b.gate <- struct{}{}
	return b
}

func (m *fakeManager) Execute(context.Context, Target, Action) error {
	m.calls++
	if m.fail {
		return context.DeadlineExceeded
	}
	return nil
}
func (m *fakeManager) Observe(context.Context, Target) (string, error) { return "stopped", nil }

func TestUnknownTargetNeverFallsBackLocal(t *testing.T) {
	m := &fakeManager{}
	b := fixtureBroker(&memoryJournal{}, m, map[string]Target{})
	if _, err := b.Run(context.Background(), "1234567890123456", "operator", Request{TargetID: "missing", Action: Stop}); err == nil || m.calls != 0 {
		t.Fatal("unknown target executed")
	}
}

func TestOperationResumeWithoutReplay(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &fakeManager{fail: true}
	j := &memoryJournal{}
	b := fixtureBroker(j, m, map[string]Target{id: {ID: id, Role: contract.RoleRelay, Owned: true, Local: true}})
	r := Request{TargetID: id, Action: Stop}
	op, err := b.Run(context.Background(), "1234567890123456", "operator", r)
	if err != nil || op.State != "unknown" {
		t.Fatalf("timeout: %+v %v", op, err)
	}
	_, err = b.Run(context.Background(), "1234567890123456", "operator", r)
	if err != nil || m.calls != 1 {
		t.Fatalf("operation replayed: %d %v", m.calls, err)
	}
}

func TestLifecycleOwnedTargetsOnly(t *testing.T) {
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &fakeManager{}
	b := fixtureBroker(&memoryJournal{}, m, map[string]Target{id: {ID: id, Role: contract.RoleRelay, Owned: false, Local: true}})
	if _, err := b.Run(context.Background(), "1234567890123456", "operator", Request{TargetID: id, Action: Uninstall}); err == nil || m.calls != 0 {
		t.Fatal("foreign target removed")
	}
}
