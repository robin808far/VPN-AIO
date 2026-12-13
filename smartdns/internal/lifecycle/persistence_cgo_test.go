//go:build cgo

package lifecycle

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestBrokerJournalIndependentOfControllerAndRestart(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	controller, err := store.Open(ctx, filepath.Join(root, "controller"))
	if err != nil {
		t.Fatal(err)
	}
	if err = controller.Close(); err != nil {
		t.Fatal(err)
	}
	id := "a8229940-1234-4234-9234-123456789abc"
	m := &fakeManager{}
	o := Options{JournalDir: filepath.Join(root, "broker"), Manager: m, Targets: []Target{{ID: id, Role: contract.RoleController, Owned: true, Local: true}}, OperationTimeout: time.Second}
	b, err := Open(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	op, err := b.Run(ctx, "key-1234567890123456", "local:admin", Request{TargetID: id, Action: Stop})
	if err != nil || op.State != "succeeded" {
		t.Fatalf("stop controller down: %+v %v", op, err)
	}
	if err = b.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	b, err = Open(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown(ctx)
	got, err := b.Run(ctx, "key-1234567890123456", "local:admin", Request{TargetID: id, Action: Stop})
	if err != nil || got.ID != op.ID || m.calls != 1 {
		t.Fatalf("restart replayed effect: %+v %v calls%d", got, err, m.calls)
	}
}
