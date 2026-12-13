package store

import (
	"context"
	"errors"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

// ReadJournalOperation opens an existing broker journal for local readback. It
// never creates or migrates a database, recovers pending work, or executes it.
// A live broker retains exclusive ownership, so readback fails until it exits.
func ReadJournalOperation(ctx context.Context, dir, id string) (contract.Operation, error) {
	if ctx == nil || !contract.ValidID(id) {
		return contract.Operation{}, errors.New("invalid journal readback")
	}
	if err := ctx.Err(); err != nil {
		return contract.Operation{}, err
	}
	return readJournalOperation(ctx, dir, id)
}
