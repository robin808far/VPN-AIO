package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func journalGet(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("journal get", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "existing private broker journal directory")
	id := flags.String("id", "", "operation UUID")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || !filepath.IsAbs(*dir) || filepath.Clean(*dir) != *dir || !contract.ValidID(*id) {
		fmt.Fprintln(stderr, "journal get requires --dir ABSOLUTE_DIRECTORY --id UUID")
		return 2
	}
	op, err := store.ReadJournalOperation(ctx, *dir, *id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fmt.Fprintln(stderr, "operation_not_found")
			return 1
		}
		fmt.Fprintln(stderr, "journal_unavailable: existing idle broker journal required; no recovery or execution performed")
		return 3
	}
	if err := json.NewEncoder(stdout).Encode(op); err != nil {
		return 1
	}
	return 0
}
