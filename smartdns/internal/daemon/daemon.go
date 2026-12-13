// Package daemon wires Controller, Relay and Exit as independent management-only
// processes. Public DNS, carrier and origin listeners are not part of P0-A.
package daemon

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/controller"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func Run(ctx context.Context, cfg config.Bootstrap, version string) (runErr error) {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if !store.NativeAvailable() {
		return store.ErrUnavailable
	}
	// Validate key permissions and identity before opening the state or listening.
	info, err := os.Lstat(cfg.KeyFile)
	if err != nil {
		return errors.New("private key unavailable")
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return errors.New("private key must be a private regular file")
	}
	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return errors.New("invalid TLS key pair")
	}
	roots := x509.NewCertPool()
	ca, err := os.ReadFile(cfg.CAFile)
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return errors.New("invalid trust roots")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return errors.New("invalid certificate")
	}
	if err = identity.Verify(leaf, roots, identity.Identity{NodeID: cfg.NodeID, Role: cfg.Role}, time.Now()); err != nil {
		return err
	}
	tlsConfig, err := identity.ServerTLS(cert, roots, contract.RoleController)
	if err != nil {
		return err
	}
	s, err := store.OpenRuntime(ctx, cfg.StateDir)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, s.Close()) }()
	if err = s.BindIdentity(ctx, cfg.NodeID, cfg.Role); err != nil {
		return err
	}
	disabled, err := s.RecoveryDisabled(ctx)
	if err != nil {
		return err
	}
	if disabled {
		return errors.New("recovery_disabled: restored trust requires explicit reconciliation")
	}
	options := controller.Options{Role: cfg.Role, Version: version, AllowedPeers: cfg.AllowedPeers, Config: s, Jobs: s, PeerCredentials: s}
	if cfg.Role == contract.RoleController {
		options.Repository = s
	}
	server := &http.Server{Handler: controller.New(options), TLSConfig: tlsConfig, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		return err
	}
	return serve(ctx, server, tls.NewListener(listener, tlsConfig), 5*time.Second)
}

func serve(ctx context.Context, server *http.Server, listener net.Listener, shutdownTimeout time.Duration) error {
	defer listener.Close()
	// Close cancels connections but does not wait for their handlers. Admission
	// and the final Wait are serialized so SQLite and its ownership lock cannot
	// be released underneath a handler still unwinding after a timeout.
	var admission sync.Mutex
	var active sync.WaitGroup
	closing := false
	handler := server.Handler
	if handler == nil {
		handler = http.DefaultServeMux
	}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admission.Lock()
		if closing {
			admission.Unlock()
			http.Error(w, "management stopping", http.StatusServiceUnavailable)
			return
		}
		active.Add(1)
		admission.Unlock()
		defer active.Done()
		handler.ServeHTTP(w, r)
	})
	stopped := make(chan struct{})
	shutdown := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			deadline, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			defer cancel()
			err := server.Shutdown(deadline)
			if err != nil {
				err = errors.Join(err, server.Close())
			}
			shutdown <- err
		case <-stopped:
			shutdown <- nil
		}
	}()
	err := server.Serve(listener)
	close(stopped)
	// Serve returns as soon as Shutdown closes the listener. Keep the store
	// and process alive until the active requests drain or the bound expires.
	shutdownErr := <-shutdown
	admission.Lock()
	closing = true
	admission.Unlock()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		shutdownErr = errors.Join(shutdownErr, server.Close())
	}
	active.Wait()
	if errors.Is(err, http.ErrServerClosed) && ctx.Err() != nil {
		return shutdownErr
	}
	return errors.Join(err, shutdownErr)
}
