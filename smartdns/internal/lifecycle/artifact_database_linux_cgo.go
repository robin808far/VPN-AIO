//go:build linux && cgo

package lifecycle

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

// Runtime ownership is held by the caller for this entire read. immutable=1
// prevents SQLite from creating sidecars; nonempty WAL/journal is rejected by
// checkState before opening. No migration or schema write is permitted here.
func artifactCheckDatabase(ctx context.Context, target ArtifactTarget) error {
	path := filepath.Join(target.StateDir, "smartdns.db")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	q := u.Query()
	q.Set("mode", "ro")
	q.Set("immutable", "1")
	q.Set("_query_only", "on")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	var version, disabled, operations int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 1 {
		return errors.New("artifact fixture requires compatible schema1 runtime data")
	}
	if err = db.QueryRowContext(ctx, "SELECT disabled FROM recovery_gate WHERE singleton=1").Scan(&disabled); err != nil || disabled != 0 {
		return errors.New("artifact runtime state is recovery fenced")
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM operations").Scan(&operations); err != nil || operations != 0 {
		return errors.New("artifact state contains broker operations")
	}
	var id, role string
	if err = db.QueryRowContext(ctx, "SELECT node_id,role FROM identity_scope WHERE singleton=1").Scan(&id, &role); err != nil || id != target.Target.ID || role != string(target.Target.Role) {
		return errors.New("artifact runtime identity does not match target")
	}
	return ctx.Err()
}
