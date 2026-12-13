//go:build cgo

package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func openNativeAcceptanceStore(t *testing.T, ctx context.Context, dir string) *Store {
	t.Helper()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatalf("open native store: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("close native store: %v", err)
		}
	})
	return s
}

func TestNativeInitialMigrationRollsBackAtomically(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "smartdns.db")
	db, err := openNative(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if db != nil {
			db.Close()
		}
	})
	// nodes occurs after several DDL statements and an INSERT in migration 1.
	// Its incompatible legacy shape forces a real mid-migration SQL failure.
	if _, err = db.ExecContext(ctx, "CREATE TABLE nodes (legacy_id TEXT PRIMARY KEY, payload TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO nodes VALUES ('legacy', 'preserve-me')"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	failed, err := Open(ctx, dir)
	if failed != nil {
		failed.Close()
		t.Fatal("failed migration published a Store")
	}
	if err == nil {
		t.Fatal("incompatible preexisting nodes table did not fail migration")
	}
	db, err = openNative(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var version, migrationsCount, otherTables int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 0 {
		t.Fatalf("failed migration changed version: version=%d err=%v", version, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'").Scan(&migrationsCount); err != nil || migrationsCount != 0 {
		t.Fatalf("schema_migrations survived rollback: count=%d err=%v", migrationsCount, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name<>'nodes'").Scan(&otherTables); err != nil || otherTables != 0 {
		t.Fatalf("partial migration tables survived: count=%d err=%v", otherTables, err)
	}
	var payload string
	if err = db.QueryRowContext(ctx, "SELECT payload FROM nodes WHERE legacy_id='legacy'").Scan(&payload); err != nil || payload != "preserve-me" {
		t.Fatalf("legacy data changed: payload=%q err=%v", payload, err)
	}
	// Removing only the deliberately incompatible fixture permits a clean retry.
	if _, err = db.ExecContext(ctx, "DROP TABLE nodes"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s := openNativeAcceptanceStore(t, ctx, dir)
	if err = s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 1 {
		t.Fatalf("clean retry version: version=%d err=%v", version, err)
	}
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations WHERE version=1").Scan(&migrationsCount); err != nil || migrationsCount != 1 {
		t.Fatalf("clean retry migration receipt: count=%d err=%v", migrationsCount, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopening also verifies the persisted migration checksum, not just PRAGMA.
	openNativeAcceptanceStore(t, ctx, dir)
}

func TestNativeCanceledTransactionDoesNotPublish(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	s := openNativeAcceptanceStore(t, ctx, dir)
	before, err := s.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	txCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	wrote := false
	err = s.transaction(txCtx, func(tx queryTx) error {
		result, err := tx.ExecContext(txCtx, "UPDATE desired_config SET revision=revision+1, maintenance=0 WHERE singleton=1")
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("fixture did not update the configuration row")
		}
		wrote = true
		cancel()
		return nil // The statement succeeded; the transaction must still fail.
	})
	if !wrote {
		t.Fatalf("cancellation did not follow a successful statement: %v", err)
	}
	// database/sql may roll back asynchronously before Commit sees cancellation.
	if !errors.Is(err, context.Canceled) && !errors.Is(err, sql.ErrTxDone) {
		t.Fatalf("canceled transaction reported success or unrelated error: %v", err)
	}
	got, err := s.GetConfig(ctx)
	if err != nil || got != before {
		t.Fatalf("canceled statement published: got=%+v want=%+v err=%v", got, before, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openNativeAcceptanceStore(t, ctx, dir)
	got, err = s.GetConfig(ctx)
	if err != nil || got != before {
		t.Fatalf("canceled statement persisted after reopen: got=%+v want=%+v err=%v", got, before, err)
	}
}

func TestNativeCompetingHandlesCAS(t *testing.T) {
	for _, resource := range []string{"node", "config"} {
		t.Run(resource, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			dir := t.TempDir()
			handles := []*Store{openNativeAcceptanceStore(t, ctx, dir), openNativeAcceptanceStore(t, ctx, dir)}
			node := contract.Node{ID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleRelay, Name: "initial", Endpoint: "https://relay.example.test", TrustRef: "relay-ca", Revision: 1}
			if resource == "node" {
				if err := handles[0].CreateNode(ctx, node); err != nil {
					t.Fatal(err)
				}
			}
			type result struct {
				writer int
				err    error
			}
			start := make(chan struct{})
			results := make(chan result, 2)
			var ready sync.WaitGroup
			ready.Add(2)
			for i, s := range handles {
				go func() {
					ready.Done()
					<-start
					var err error
					if resource == "node" {
						next := node
						next.Name = []string{"writer-one", "writer-two"}[i]
						next.Revision = 2
						err = s.UpdateNode(ctx, next, 1)
					} else {
						err = s.SetConfig(ctx, ConfigRevision{SchemaVersion: 1, Revision: 2, Maintenance: i == 0}, 1)
					}
					results <- result{writer: i, err: err}
				}()
			}
			ready.Wait()
			close(start)
			winner, successes, conflicts := -1, 0, 0
			for range 2 {
				r := <-results
				switch {
				case r.err == nil:
					winner = r.writer
					successes++
				case errors.Is(r.err, ErrConflict):
					conflicts++
				default:
					t.Errorf("writer %d returned unexpected CAS error: %v", r.writer, r.err)
				}
			}
			if successes != 1 || conflicts != 1 {
				t.Fatalf("competing CAS: successes=%d conflicts=%d; want one of each", successes, conflicts)
			}
			assertWinner := func(s *Store) {
				t.Helper()
				if resource == "node" {
					want := node
					want.Name = []string{"writer-one", "writer-two"}[winner]
					want.Revision = 2
					got, err := s.GetNode(ctx, node.ID)
					if err != nil || got != want {
						t.Fatalf("CAS winner not visible: got=%+v want=%+v err=%v", got, want, err)
					}
				} else {
					want := ConfigRevision{SchemaVersion: 1, Revision: 2, Maintenance: winner == 0}
					got, err := s.GetConfig(ctx)
					if err != nil || got != want {
						t.Fatalf("CAS winner not visible: got=%+v want=%+v err=%v", got, want, err)
					}
				}
			}
			for _, s := range handles {
				assertWinner(s)
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
			}
			assertWinner(openNativeAcceptanceStore(t, ctx, dir))
		})
	}
}

func TestNativeIndependentJournalPersistsActiveTargetFence(t *testing.T) {
	for _, state := range []string{"queued", "running", "unknown"} {
		t.Run(state, func(t *testing.T) {
			ctx := t.Context()
			root := t.TempDir()
			controller := openNativeAcceptanceStore(t, ctx, filepath.Join(root, "controller"))
			if err := controller.SetConfig(ctx, ConfigRevision{SchemaVersion: 1, Revision: 2, Maintenance: false}, 1); err != nil {
				t.Fatal(err)
			}
			journalDir := filepath.Join(root, "broker")
			journal := openNativeAcceptanceStore(t, ctx, journalDir)
			now := time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)
			op := contract.Operation{ID: "a8229940-1234-4234-9234-123456789abc", TargetID: "b8229940-1234-4234-9234-123456789abc", Actor: "local:admin", Action: "stop", BodyDigest: strings.Repeat("a", 64), State: "queued", CreatedAt: now, UpdatedAt: now}
			const originalKey = "journal-original-key"
			accepted, existing, err := journal.AcceptOperation(ctx, originalKey, op)
			if err != nil || existing || !reflect.DeepEqual(accepted, op) {
				t.Fatalf("initial intent: op=%+v existing=%v err=%v", accepted, existing, err)
			}
			if state != "queued" {
				if err = journal.AdvanceOperation(ctx, op.ID, "queued", "running"); err != nil {
					t.Fatal(err)
				}
			}
			if state == "unknown" {
				if err = journal.AdvanceOperation(ctx, op.ID, "running", "unknown"); err != nil {
					t.Fatal(err)
				}
			}
			persisted, err := journal.GetOperation(ctx, op.ID)
			if err != nil || persisted.State != state {
				t.Fatalf("persisted intent before close: %+v err=%v", persisted, err)
			}
			if err = controller.Close(); err != nil {
				t.Fatal(err)
			}
			if err = journal.Close(); err != nil {
				t.Fatal(err)
			}
			// The Controller remains closed; only the separate broker DB is reopened.
			journal = openNativeAcceptanceStore(t, ctx, journalDir)
			cfg, err := journal.GetConfig(ctx)
			if err != nil || cfg != (ConfigRevision{SchemaVersion: 1, Revision: 1, Maintenance: true}) {
				t.Fatalf("journal depends on Controller config: %+v err=%v", cfg, err)
			}
			retry := op
			retry.ID = "c8229940-1234-4234-9234-123456789abc"
			got, existing, err := journal.AcceptOperation(ctx, originalKey, retry)
			if err != nil || !existing || !reflect.DeepEqual(got, persisted) {
				t.Fatalf("restart replay changed intent: got=%+v want=%+v existing=%v err=%v", got, persisted, existing, err)
			}
			if _, existing, err = journal.AcceptOperation(ctx, "journal-fresh-key-01", retry); err == nil || existing {
				t.Fatalf("fresh key bypassed %s target fence: existing=%v err=%v", state, existing, err)
			}
			if _, err = journal.GetOperation(ctx, retry.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("rejected fresh-key intent was published: %v", err)
			}
			got, err = journal.GetOperation(ctx, op.ID)
			if err != nil || !reflect.DeepEqual(got, persisted) {
				t.Fatalf("rejected fresh key changed original intent: got=%+v want=%+v err=%v", got, persisted, err)
			}
			var sqlState string
			if err = journal.db.QueryRowContext(ctx, "SELECT state FROM operations WHERE id=?", op.ID).Scan(&sqlState); err != nil || sqlState != state {
				t.Fatalf("journal document/index state disagree: state=%q want=%q err=%v", sqlState, state, err)
			}
			var count int
			if err = journal.db.QueryRowContext(ctx, "SELECT count(*) FROM operations").Scan(&count); err != nil || count != 1 {
				t.Fatalf("rejected intent leaked journal row: count=%d err=%v", count, err)
			}
			// A different owned target must remain usable while this target is fenced.
			retry.TargetID = "d8229940-1234-4234-9234-123456789abc"
			if _, existing, err = journal.AcceptOperation(ctx, "journal-other-target", retry); err != nil || existing {
				t.Fatalf("target fence became a global journal lock: existing=%v err=%v", existing, err)
			}
		})
	}
}
