package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
)

func hostCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	usage := func() int {
		fmt.Fprintln(stderr, "host requires serve --file INVENTORY or start|stop|restart|status|health --file INVENTORY --target UUID [--request-id UUID]; mutations require --request-id")
		return 2
	}
	if len(args) == 0 {
		return usage()
	}
	action := args[0]
	if action != "serve" && action != "start" && action != "stop" && action != "restart" && action != "status" && action != "health" {
		return usage()
	}
	flags := flag.NewFlagSet("host", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	file := flags.String("file", "", "private host inventory")
	target := flags.String("target", "", "owned target UUID")
	requestID := flags.String("request-id", "", "idempotent operation UUID")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *file == "" {
		return usage()
	}
	mutation := action == "start" || action == "stop" || action == "restart"
	if action == "serve" && (*target != "" || *requestID != "") || action != "serve" && !contract.ValidID(*target) ||
		mutation && !contract.ValidID(*requestID) || !mutation && *requestID != "" {
		return usage()
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, "host_unavailable: owned host operation could not be confirmed")
		if errors.Is(err, lifecycle.ErrHostPlatform) {
			return 3
		}
		return 1
	}
	if action == "serve" {
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := lifecycle.ServeHost(ctx, *file, nil); err != nil {
			return fail(err)
		}
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	result, err := lifecycle.CallHost(ctx, *file, action, *target, *requestID)
	if err != nil {
		return fail(err)
	}
	if json.NewEncoder(stdout).Encode(result) != nil {
		return 1
	}
	if result.Error != "" || mutation && result.State != "succeeded" || action == "health" && result.Health.Control != "ready" {
		return 1
	}
	return 0
}
