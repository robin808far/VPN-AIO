//go:build cgo

package store

import (
	"context"
	"errors"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"testing"
)

func TestFreshUpgradeAndRevisionPersistence(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	n := contract.Node{ID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleRelay, Name: "relay", Endpoint: "https://relay.example.test", TrustRef: "ca", Revision: 1}
	if err = s.CreateNode(ctx, n); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateNode(ctx, n); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	n.Name = "changed"
	n.Revision = 2
	if err = s.UpdateNode(ctx, n, 1); err != nil {
		t.Fatal(err)
	}
	if err = s.UpdateNode(ctx, n, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.GetNode(ctx, n.ID)
	if err != nil || got.Name != "changed" || got.Revision != 2 {
		t.Fatalf("reopen: %+v %v", got, err)
	}
}

func TestCommitFailureDoesNotPublish(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.db.ExecContext(ctx, "CREATE TABLE commit_child (id INTEGER, parent INTEGER REFERENCES nodes(id) DEFERRABLE INITIALLY DEFERRED)"); err != nil {
		t.Fatal(err)
	}
	err = s.transaction(ctx, func(tx queryTx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO commit_child VALUES(1, 42)")
		return err
	})
	if err == nil {
		t.Fatal("commit failure ignored")
	}
	var count int
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM commit_child").Scan(&count); err != nil || count != 0 {
		t.Fatalf("transaction published: %d %v", count, err)
	}
}

func TestUnknownSchemaRejected(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err = Open(ctx, dir); !errors.Is(err, ErrSchema) {
		t.Fatalf("future schema admitted: %v", err)
	}
}

func TestScopeMigrationChecksumAndRestoreFence(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	id := "a8229940-1234-4234-9234-123456789abc"
	if err = s.BindIdentity(ctx, id, contract.RoleRelay); err != nil {
		t.Fatal(err)
	}
	if err = s.BindIdentity(ctx, id, contract.RoleExit); !errors.Is(err, ErrConflict) {
		t.Fatal("role state reused")
	}
	if err = s.FenceForRecovery(ctx); err != nil {
		t.Fatal(err)
	}
	blocked, err := s.RecoveryDisabled(ctx)
	if err != nil || !blocked {
		t.Fatal("restore not fenced")
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE schema_migrations SET checksum='corrupt'"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err = Open(ctx, dir); !errors.Is(err, ErrSchema) {
		t.Fatalf("migration drift admitted: %v", err)
	}
}
