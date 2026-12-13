//go:build linux && !cgo

package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

func artifactCheckDatabase(ctx context.Context, target ArtifactTarget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(target.StateDir, "smartdns.db")); os.IsNotExist(err) {
		return nil
	}
	return errors.New("native_sqlite_required: artifact runtime schema cannot be verified")
}
