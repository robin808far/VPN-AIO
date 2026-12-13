// Package cli implements commands without process exits. Host effects require
// an explicitly started, independently owned host adapter.
package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

// Version may be set by the standalone artifact build with -ldflags -X.
var Version = "0.0.0-p0a"

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: smartdnsctl version | config validate --file FILE | health --file FILE")
		return 2
	}
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(stdout, "smartdns", Version)
		return 0
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "help") {
		fmt.Fprintln(stdout, "smartdnsctl: version; config validate --file FILE; health --file FILE; status --file FILE --client-cert CERT --client-key KEY; journal get --dir DIR --id UUID; host serve|start|stop|restart|status|health --file INVENTORY. Host mutations require --target UUID --request-id UUID and an explicit running owner. Status verifies management only; host installation and DNS are not certified.")
		return 0
	}
	if args[0] == "status" {
		return remoteStatus(ctx, args[1:], stdout, stderr)
	}
	if args[0] == "host" {
		return hostCommand(ctx, args[1:], stdout, stderr)
	}
	if len(args) >= 2 && args[0] == "journal" && args[1] == "get" {
		return journalGet(ctx, args[2:], stdout, stderr)
	}
	if action := args[0]; action == "install" || action == "start" || action == "stop" || action == "restart" || action == "update" || action == "uninstall" {
		fmt.Fprintln(stderr, "lifecycle_unavailable: host executor requires separate native qualification")
		return 3
	}
	command := ""
	if len(args) >= 2 && args[0] == "config" && args[1] == "validate" {
		command = "validate"
		args = args[2:]
	} else if args[0] == "health" {
		command = "health"
		args = args[1:]
	} else {
		fmt.Fprintln(stderr, "unknown command")
		return 2
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	file := flags.String("file", "", "bootstrap configuration path")
	if err := flags.Parse(args); err != nil || *file == "" || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "--file and no positional arguments required")
		return 2
	}
	cfg, err := config.Load(*file)
	if err != nil {
		fmt.Fprintln(stderr, "invalid bootstrap configuration")
		return 1
	}
	if err = ctx.Err(); err != nil {
		fmt.Fprintln(stderr, "operation cancelled")
		return 1
	}
	if command == "validate" {
		fmt.Fprintln(stdout, "bootstrap schema v1 valid")
		return 0
	}
	// Local diagnostic does not open/migrate a DB or claim a running daemon.
	result := map[string]any{"nodeId": cfg.NodeID, "role": cfg.Role, "version": Version, "nativeSQLite": store.NativeAvailable(), "runtime": "unknown", "health": contract.Health{Control: "not_probed", Data: "not_available"}}
	if err = json.NewEncoder(stdout).Encode(result); err != nil {
		return 1
	}
	if !store.NativeAvailable() {
		return 3
	}
	return 0
}
