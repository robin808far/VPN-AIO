package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/robin808far/VPN-AIO/smartdns/internal/cli"
	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/daemon"
)

func main() {
	flags := flag.NewFlagSet("smartdnsd", flag.ContinueOnError)
	file := flags.String("config", "", "absolute bootstrap config path")
	version := flags.Bool("version", false, "show version")
	if err := flags.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *version {
		fmt.Println("smartdns", cli.Version)
		return
	}
	if *file == "" || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "--config is required")
		os.Exit(2)
	}
	cfg, err := config.Load(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid bootstrap configuration")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err = daemon.Run(ctx, cfg, cli.Version); err != nil {
		fmt.Fprintln(os.Stderr, "SmartDNS management startup failed:", err)
		os.Exit(1)
	}
}
