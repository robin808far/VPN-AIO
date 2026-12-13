package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

var ErrOwned = errors.New("SmartDNS state already has a live owner")
var ErrUnsupportedPlatform = errors.New("exclusive SmartDNS state ownership unavailable on this platform")

// Journal is bootstrapped only after acquiring its lifetime OS lock. It must
// live in a dedicated broker directory, separate from every daemon state.
type Journal struct{ store *Store }

func OpenJournal(ctx context.Context, dir string) (*Journal, error) {
	s, err := openOwned(ctx, dir, "journal-v1")
	if err != nil {
		return nil, err
	}
	disabled, err := s.RecoveryDisabled(ctx)
	if err == nil && disabled {
		err = errors.New("recovery_disabled: broker reconciliation required")
	}
	if err == nil {
		err = s.recoverPending(ctx)
	}
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return &Journal{store: s}, nil
}

// OpenRuntime prevents independently launched daemons from sharing mutable
// runtime state even when they request different management listen ports.
func OpenRuntime(ctx context.Context, dir string) (*Store, error) {
	return openOwned(ctx, dir, "runtime-v1")
}

func openOwned(ctx context.Context, dir, purpose string) (*Store, error) {
	if !NativeAvailable() {
		return nil, ErrUnavailable
	}
	if err := privateDirectoryPath(dir); err != nil {
		return nil, err
	}
	lock, err := lockState(dir, "owner.lock")
	if err != nil {
		return nil, err
	}
	s, err := Open(ctx, dir)
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	s.owner = lock
	var identities, operations int
	err = s.db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM identity_scope),(SELECT count(*) FROM operations)").Scan(&identities, &operations)
	if err == nil && (purpose == "journal-v1" && identities != 0 || purpose == "runtime-v1" && operations != 0) {
		err = errors.New("incompatible SmartDNS state purpose")
	}
	if err == nil {
		err = claimPurpose(lock, purpose)
	}
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// The immutable purpose is fsynced while the common lifetime lock is held.
// A partial or mismatching marker fails closed and is never overwritten.
func claimPurpose(lock io.Closer, purpose string) error {
	f, ok := lock.(*os.File)
	if !ok {
		return ErrUnsupportedPlatform
	}
	data, err := io.ReadAll(io.LimitReader(f, 64))
	if err != nil {
		return err
	}
	if len(data) != 0 {
		if string(data) != purpose+"\n" {
			return errors.New("incompatible SmartDNS state purpose")
		}
		return nil
	}
	if _, err = f.WriteAt([]byte(purpose+"\n"), 0); err != nil {
		return err
	}
	return f.Sync()
}

func (j *Journal) Close() error { return j.store.Close() }
func (j *Journal) AcceptOperation(ctx context.Context, key string, op contract.Operation) (contract.Operation, bool, error) {
	return j.store.AcceptOperation(ctx, key, op)
}
func (j *Journal) AdvanceOperation(ctx context.Context, id, from, to string) error {
	return j.store.AdvanceOperation(ctx, id, from, to)
}
func (j *Journal) GetOperation(ctx context.Context, id string) (contract.Operation, error) {
	return j.store.GetOperation(ctx, id)
}

// recoverPending runs once under exclusive ownership. Both crash-before-effect
// and crash-after-effect are ambiguous; neither permits automatic replay.
func (s *Store) recoverPending(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT id,actor,target_id,state,document FROM operations WHERE state IN ('queued','running')")
	if err != nil {
		return err
	}
	var pending []contract.Operation
	for rows.Next() {
		var id, actor, target, state string
		var data []byte
		var op contract.Operation
		if err = rows.Scan(&id, &actor, &target, &state, &data); err != nil {
			break
		}
		if err = json.Unmarshal(data, &op); err != nil {
			break
		}
		if op.ID != id || op.Actor != actor || op.TargetID != target || op.State != state || !contract.ValidID(id) || !contract.ValidID(target) || !validDigest(op.BodyDigest) {
			err = errors.New("corrupt pending operation")
			break
		}
		op.State = "unknown"
		op.UpdatedAt = time.Now().UTC()
		pending = append(pending, op)
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	for _, op := range pending {
		data, err := json.Marshal(op)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE operations SET state='unknown',document=? WHERE id=?", data, op.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
