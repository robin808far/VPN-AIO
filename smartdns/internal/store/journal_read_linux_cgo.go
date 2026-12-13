//go:build linux && cgo

package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"syscall"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func existingJournalFile(root *os.Root, name string) (*os.File, error) {
	prior, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !prior.Mode().IsRegular() {
		return nil, errors.New("journal readback requires regular files")
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	path, pathErr := root.Lstat(name)
	if err == nil {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if pathErr != nil || !os.SameFile(prior, info) || !os.SameFile(info, path) || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
			err = errors.New("journal readback requires owned private regular files")
		}
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

func readJournalOperation(ctx context.Context, dir, id string) (op contract.Operation, result error) {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return op, errors.New("journal directory must be absolute and clean")
	}
	for current := dir; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return op, errors.New("existing journal directory unavailable")
		}
		if current == dir {
			stat, ok := info.Sys().(*syscall.Stat_t)
			if info.Mode().Perm()&0077 != 0 || !ok || stat.Uid != uint32(os.Geteuid()) {
				return op, errors.New("journal directory must be owned and private")
			}
		}
		if filepath.Dir(current) == current {
			break
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return op, err
	}
	defer func() { result = errors.Join(result, root.Close()) }()
	lock, err := existingJournalFile(root, "owner.lock")
	if err != nil {
		return op, err
	}
	defer func() { result = errors.Join(result, lock.Close()) }()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return op, ErrOwned
		}
		return op, err
	}
	marker, err := io.ReadAll(io.LimitReader(lock, 64))
	if err != nil || string(marker) != "journal-v1\n" {
		return op, errors.New("existing broker journal marker required")
	}
	file, err := existingJournalFile(root, "smartdns.db")
	if err != nil {
		return op, err
	}
	if err := file.Close(); err != nil {
		return op, err
	}
	// immutable prevents SQLite from creating WAL/SHM files during inspection.
	// Never silently ignore uncheckpointed crash state: a nonempty WAL/journal
	// requires explicit broker recovery before this diagnostic can read it.
	for _, name := range []string{"smartdns.db-wal", "smartdns.db-shm", "smartdns.db-journal"} {
		if _, err := root.Lstat(name); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return op, err
		}
		sidecar, err := existingJournalFile(root, name)
		if err != nil {
			return op, err
		}
		info, statErr := sidecar.Stat()
		closeErr := sidecar.Close()
		if statErr != nil || closeErr != nil {
			return op, errors.Join(statErr, closeErr)
		}
		if name != "smartdns.db-shm" && info.Size() != 0 {
			return op, errors.New("journal requires explicit recovery and checkpoint before readback")
		}
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "smartdns.db"))}
	q := u.Query()
	q.Set("mode", "ro")
	q.Set("immutable", "1")
	q.Set("_query_only", "1")
	q.Set("_busy_timeout", "1000")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return op, err
	}
	defer func() { result = errors.Join(result, db.Close()) }()
	db.SetMaxOpenConns(1)
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return op, err
	}
	if version != 1 {
		return op, ErrSchema
	}
	body, err := migrations.ReadFile("migrations/001_initial.sql")
	if err != nil {
		return op, err
	}
	var checksum string
	if err := db.QueryRowContext(ctx, "SELECT CASE WHEN length(CAST(checksum AS BLOB))=64 THEN checksum ELSE NULL END FROM schema_migrations WHERE version=1").Scan(&checksum); err != nil || checksum != fmt.Sprintf("%x", sha256.Sum256(body)) {
		return op, ErrSchema
	}
	var data []byte
	var actor, target, state string
	err = db.QueryRowContext(ctx, `SELECT
CASE WHEN length(CAST(actor AS BLOB)) BETWEEN 1 AND 128 THEN actor ELSE NULL END,
CASE WHEN length(CAST(target_id AS BLOB))=36 THEN target_id ELSE NULL END,
CASE WHEN length(CAST(state AS BLOB)) BETWEEN 1 AND 16 THEN state ELSE NULL END,
CASE WHEN length(CAST(document AS BLOB))<=? THEN document ELSE NULL END
FROM operations WHERE id=?`, contract.MaxJSONBytes, id).Scan(&actor, &target, &state, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return op, ErrNotFound
	}
	if err != nil {
		return op, err
	}
	if len(data) > contract.MaxJSONBytes || json.Unmarshal(data, &op) != nil || op.ID != id || op.Actor != actor || op.TargetID != target || op.State != state || !contract.ValidID(target) || !validDigest(op.BodyDigest) {
		return contract.Operation{}, errors.New("corrupt journal operation")
	}
	return op, nil
}
