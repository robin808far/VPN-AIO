// Package config reads a strict, management-only bootstrap configuration.
package config

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

type Bootstrap struct {
	SchemaVersion int           `json:"schemaVersion"`
	NodeID        string        `json:"nodeId"`
	Role          contract.Role `json:"role"`
	StateDir      string        `json:"stateDir"`
	Listen        string        `json:"listen"`
	CertFile      string        `json:"certFile"`
	KeyFile       string        `json:"keyFile"`
	CAFile        string        `json:"caFile"`
	AllowedPeers  []string      `json:"allowedPeers"`
}

func Decode(r io.Reader) (Bootstrap, error) {
	var b Bootstrap
	if err := contract.DecodeJSON(r, &b); err != nil {
		return b, err
	}
	return b, b.Validate()
}

func Load(path string) (Bootstrap, error) {
	f, err := os.Open(path)
	if err != nil {
		return Bootstrap{}, err
	}
	defer f.Close()
	return Decode(f)
}

func (b Bootstrap) Validate() error {
	if b.SchemaVersion != 1 || !contract.ValidID(b.NodeID) || !b.Role.Valid() {
		return errors.New("unsupported bootstrap schema or invalid node identity")
	}
	for _, p := range []string{b.StateDir, b.CertFile, b.KeyFile, b.CAFile} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return errors.New("bootstrap paths must be absolute and clean")
		}
	}
	if b.CertFile == b.KeyFile || b.CertFile == b.CAFile || b.KeyFile == b.CAFile {
		return errors.New("certificate, key and CA paths must be distinct")
	}
	host, port, err := net.SplitHostPort(b.Listen)
	if err != nil {
		return errors.New("invalid management listen address")
	}
	ip := net.ParseIP(host)
	p, err := strconv.Atoi(port)
	if ip == nil || !ip.IsLoopback() || err != nil || p < 1024 || p > 65535 {
		return errors.New("P0 management listener requires an explicit loopback IP and unprivileged port")
	}
	if len(b.AllowedPeers) == 0 || len(b.AllowedPeers) > 100 {
		return errors.New("between 1 and 100 explicit peer identities required")
	}
	seen := map[string]bool{}
	for _, id := range b.AllowedPeers {
		if !contract.ValidID(id) || seen[id] {
			return errors.New("invalid or duplicate allowed peer identity")
		}
		seen[id] = true
	}
	return nil
}
