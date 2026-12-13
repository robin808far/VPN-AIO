//go:build !linux

package store

import "io"

func lockState(string, string) (io.Closer, error) { return nil, ErrUnsupportedPlatform }
