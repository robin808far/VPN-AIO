//go:build !linux

package lifecycle

import "context"

func serveHost(context.Context, string, func()) error { return ErrHostPlatform }

func callHost(context.Context, string, string, string, string) (HostResult, error) {
	return HostResult{}, ErrHostPlatform
}
