//go:build !linux || !cgo

package store

import (
	"context"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func readJournalOperation(context.Context, string, string) (contract.Operation, error) {
	if !NativeAvailable() {
		return contract.Operation{}, ErrUnavailable
	}
	return contract.Operation{}, ErrUnsupportedPlatform
}
