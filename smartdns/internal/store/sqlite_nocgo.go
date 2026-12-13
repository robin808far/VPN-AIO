//go:build !cgo

package store

import (
	"context"
	"database/sql"
)

func NativeAvailable() bool                               { return false }
func openNative(context.Context, string) (*sql.DB, error) { return nil, ErrUnavailable }
