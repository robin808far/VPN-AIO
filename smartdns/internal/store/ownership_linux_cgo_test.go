//go:build linux && cgo

package store

import (
	"context"
	"errors"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestRuntimeAndJournalNeverShareState(t *testing.T) {
	ctx := context.Background()
	t.Run("live_runtime", func(t *testing.T) {
		dir := t.TempDir()
		s, err := OpenRuntime(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if j, err := OpenJournal(ctx, dir); err == nil {
			j.Close()
			t.Fatal("journal shared live daemon database")
		}
	})
	t.Run("prior_runtime", func(t *testing.T) {
		dir := t.TempDir()
		s, err := OpenRuntime(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.BindIdentity(ctx, "a8229940-1234-4234-9234-123456789abc", contract.RoleController); err != nil {
			t.Fatal(err)
		}
		s.Close()
		if j, err := OpenJournal(ctx, dir); err == nil {
			j.Close()
			t.Fatal("journal repurposed daemon database")
		}
	})
	t.Run("prior_empty_journal", func(t *testing.T) {
		dir := t.TempDir()
		j, err := OpenJournal(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		j.Close()
		if s, err := OpenRuntime(ctx, dir); err == nil {
			s.Close()
			t.Fatal("daemon repurposed empty journal database")
		}
	})
	t.Run("second_runtime", func(t *testing.T) {
		dir := t.TempDir()
		s, err := OpenRuntime(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if other, err := OpenRuntime(ctx, dir); !errors.Is(err, ErrOwned) {
			if other != nil {
				other.Close()
			}
			t.Fatalf("second runtime acquired state: %v", err)
		}
	})
}
