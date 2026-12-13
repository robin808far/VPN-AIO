package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestNoNativeSQLiteNeverStartsListener(t *testing.T) {
	if store.NativeAvailable() {
		t.Skip("non-CGO guard only")
	}
	dir := t.TempDir()
	cfg := config.Bootstrap{SchemaVersion: 1, NodeID: "a8229940-1234-4234-9234-123456789abc", Role: contract.RoleRelay, StateDir: dir, Listen: "127.0.0.1:9443", CertFile: filepath.Join(dir, "cert.pem"), KeyFile: filepath.Join(dir, "key.pem"), CAFile: filepath.Join(dir, "ca.pem"), AllowedPeers: []string{"b8229940-1234-4234-9234-123456789abc"}}
	if err := Run(context.Background(), cfg, "dev"); !errors.Is(err, store.ErrUnavailable) {
		t.Fatalf("unexpected startup: %v", err)
	}
}
