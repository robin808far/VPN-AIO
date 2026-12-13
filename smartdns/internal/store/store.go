// Package store owns only SmartDNS SQLite data. A non-CGO build fails closed.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

var (
	ErrUnavailable = errors.New("native_sqlite_required")
	ErrConflict    = errors.New("revision or identity conflict")
	ErrNotFound    = errors.New("resource not found")
	ErrSchema      = errors.New("unsupported database schema")
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db        *sql.DB
	owner     io.Closer
	closeOnce sync.Once
	closeErr  error
}

// Open rejects relative paths and symlink components before opening owned data.
func Open(ctx context.Context, stateDir string) (*Store, error) {
	if !filepath.IsAbs(stateDir) || filepath.Clean(stateDir) != stateDir {
		return nil, errors.New("state directory must be absolute and clean")
	}
	if !NativeAvailable() {
		return nil, ErrUnavailable
	}
	if err := privateDirectory(stateDir); err != nil {
		return nil, err
	}
	db, err := openNative(ctx, filepath.Join(stateDir, "smartdns.db"))
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err = s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func privateDirectoryPath(dir string) error {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return errors.New("state directory must be absolute and clean")
	}
	return privateDirectory(dir)
}

func privateDirectory(dir string) error {
	for p := dir; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink in state directory")
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("state directory must be private (0700)")
	}
	return nil
}

func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.db.Close()
		if s.owner != nil {
			s.closeErr = errors.Join(s.closeErr, s.owner.Close())
		}
	})
	return s.closeErr
}

type queryTx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s *Store) transaction(ctx context.Context, fn func(queryTx) error) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > 1 {
		return ErrSchema
	}
	body, err := migrations.ReadFile("migrations/001_initial.sql")
	if err != nil {
		return err
	}
	checksum := fmt.Sprintf("%x", sha256.Sum256(body))
	if version == 0 {
		if _, err = tx.ExecContext(ctx, string(body)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations(version,checksum) VALUES(1,?)", checksum); err != nil {
			return err
		}
	} else {
		var stored string
		if err = tx.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version=1").Scan(&stored); err != nil || stored != checksum {
			return ErrSchema
		}
	}
	return tx.Commit()
}

// FenceForRecovery marks a deliberately restored state unready. No API in this
// foundation clears this gate or revives prior trust/credit leases.
func (s *Store) FenceForRecovery(ctx context.Context) error {
	return s.transaction(ctx, func(tx queryTx) error {
		_, err := tx.ExecContext(ctx, "UPDATE recovery_gate SET disabled=1 WHERE singleton=1")
		return err
	})
}
func (s *Store) RecoveryDisabled(ctx context.Context) (bool, error) {
	var disabled bool
	err := s.db.QueryRowContext(ctx, "SELECT disabled FROM recovery_gate WHERE singleton=1").Scan(&disabled)
	return disabled, err
}

// BindIdentity fences accidentally reusing the state directory for another role.
func (s *Store) BindIdentity(ctx context.Context, id string, role contract.Role) error {
	if !contract.ValidID(id) || !role.Valid() {
		return ErrConflict
	}
	return s.transaction(ctx, func(tx queryTx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO identity_scope(singleton,node_id,role) VALUES(1,?,?) ON CONFLICT(singleton) DO NOTHING", id, string(role))
		if err != nil {
			return err
		}
		// A conditional no-op produces one affected row only for the matching scope.
		r, err := tx.ExecContext(ctx, "UPDATE identity_scope SET node_id=node_id WHERE singleton=1 AND node_id=? AND role=?", id, string(role))
		if err != nil {
			return err
		}
		count, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrConflict
		}
		return nil
	})
}

func (s *Store) CreateNode(ctx context.Context, n contract.Node) error {
	if err := n.Validate(); err != nil {
		return err
	}
	return s.transaction(ctx, func(tx queryTx) error {
		r, err := tx.ExecContext(ctx, "INSERT INTO nodes(id,role,name,endpoint,trust_ref,revision) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING", n.ID, string(n.Role), n.Name, n.Endpoint, n.TrustRef, n.Revision)
		if err != nil {
			return err
		}
		count, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrConflict
		}
		return nil
	})
}

func (s *Store) GetNode(ctx context.Context, id string) (contract.Node, error) {
	var n contract.Node
	err := s.db.QueryRowContext(ctx, "SELECT id,role,name,endpoint,trust_ref,revision FROM nodes WHERE id=?", id).Scan(&n.ID, &n.Role, &n.Name, &n.Endpoint, &n.TrustRef, &n.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

func (s *Store) ListNodes(ctx context.Context, limit int) ([]contract.Node, error) {
	if limit < 1 || limit > 100 {
		return nil, errors.New("list limit must be between 1 and 100")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,role,name,endpoint,trust_ref,revision FROM nodes ORDER BY id LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []contract.Node{}
	for rows.Next() {
		var n contract.Node
		if err = rows.Scan(&n.ID, &n.Role, &n.Name, &n.Endpoint, &n.TrustRef, &n.Revision); err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, rows.Err()
}

func (s *Store) UpdateNode(ctx context.Context, n contract.Node, expected uint64) error {
	if err := n.Validate(); err != nil {
		return err
	}
	if expected == 0 || expected >= 1<<53-1 || n.Revision != expected+1 {
		return ErrConflict
	}
	return s.transaction(ctx, func(tx queryTx) error {
		r, err := tx.ExecContext(ctx, "UPDATE nodes SET name=?,endpoint=?,trust_ref=?,revision=? WHERE id=? AND role=? AND revision=?", n.Name, n.Endpoint, n.TrustRef, n.Revision, n.ID, string(n.Role), expected)
		if err != nil {
			return err
		}
		count, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrConflict
		}
		return nil
	})
}

type ConfigRevision struct {
	SchemaVersion int    `json:"schemaVersion"`
	Revision      uint64 `json:"revision"`
	Maintenance   bool   `json:"maintenance"`
}

func (s *Store) GetConfig(ctx context.Context) (ConfigRevision, error) {
	var cfg ConfigRevision
	err := s.db.QueryRowContext(ctx, "SELECT schema_version,revision,maintenance FROM desired_config WHERE singleton=1").Scan(&cfg.SchemaVersion, &cfg.Revision, &cfg.Maintenance)
	return cfg, err
}

func (s *Store) SetConfig(ctx context.Context, cfg ConfigRevision, expected uint64) error {
	if cfg.SchemaVersion != 1 || expected == 0 || expected >= 1<<53-1 || cfg.Revision != expected+1 {
		return ErrConflict
	}
	return s.transaction(ctx, func(tx queryTx) error {
		r, err := tx.ExecContext(ctx, "UPDATE desired_config SET revision=?,maintenance=? WHERE singleton=1 AND revision=?", cfg.Revision, cfg.Maintenance, expected)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrConflict
		}
		return nil
	})
}

// AcceptOperation persists intent before any executor can be called. Unknown
// results survive process restart and must never be automatically replayed.
func (s *Store) AcceptOperation(ctx context.Context, key string, op contract.Operation) (contract.Operation, bool, error) {
	if len(key) < 16 || len(key) > 128 || !contract.ValidID(op.ID) || !contract.ValidID(op.TargetID) || op.Actor == "" || len(op.Actor) > 128 || len(op.BodyDigest) != 64 || op.State != "queued" {
		return op, false, ErrConflict
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return op, false, err
	}
	defer tx.Rollback()
	var data []byte
	var old contract.Operation
	err = tx.QueryRowContext(ctx, "SELECT document FROM operations WHERE actor=? AND idempotency_key=?", op.Actor, key).Scan(&data)
	if err == nil {
		if err = json.Unmarshal(data, &old); err != nil {
			return op, false, err
		}
		if old.TargetID != op.TargetID || old.Action != op.Action || old.BodyDigest != op.BodyDigest {
			return old, true, ErrConflict
		}
		return old, true, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return op, false, err
	}
	var active string
	err = tx.QueryRowContext(ctx, "SELECT id FROM operations WHERE target_id=? AND state IN ('queued','running','unknown')", op.TargetID).Scan(&active)
	if err == nil {
		return op, false, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return op, false, err
	}
	data, err = json.Marshal(op)
	if err != nil {
		return op, false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO operations(id,actor,idempotency_key,target_id,state,document) VALUES(?,?,?,?,?,?)", op.ID, op.Actor, key, op.TargetID, op.State, data); err != nil {
		return op, false, err
	}
	if err = tx.Commit(); err != nil {
		return op, false, err
	}
	return op, false, nil
}

func (s *Store) GetOperation(ctx context.Context, id string) (contract.Operation, error) {
	var op contract.Operation
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT document FROM operations WHERE id=?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return op, ErrNotFound
	}
	if err != nil {
		return op, err
	}
	err = json.Unmarshal(data, &op)
	return op, err
}

func (s *Store) AdvanceOperation(ctx context.Context, id, expected, next string) error {
	if !(expected == "queued" && next == "running" || expected == "running" && (next == "unknown" || next == "failed" || next == "succeeded")) {
		return ErrConflict
	}
	op, err := s.GetOperation(ctx, id)
	if err != nil {
		return err
	}
	if op.State != expected {
		return ErrConflict
	}
	op.State = next
	op.UpdatedAt = time.Now().UTC()
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	return s.transaction(ctx, func(tx queryTx) error {
		r, err := tx.ExecContext(ctx, "UPDATE operations SET state=?,document=? WHERE id=? AND state=?", next, data, id, expected)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrConflict
		}
		return nil
	})
}
