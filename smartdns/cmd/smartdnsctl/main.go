package main

import (
	"context"
	"github.com/robin808far/VPN-AIO/smartdns/internal/cli"
	"os"
)

func main() { os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr)) }
