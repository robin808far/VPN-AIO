package daemon

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// A pipe listener exercises the actual HTTP server without a database, TLS
// fixture or real-time sleeps. Every wait remains visible to synctest.
type pipeListener struct {
	conn     net.Conn
	accepted bool
	closed   chan struct{}
	once     sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	if !l.accepted {
		l.accepted = true
		return l.conn, nil
	}
	<-l.closed
	return nil, net.ErrClosed
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return l.conn.LocalAddr() }

func requestOnPipe(t *testing.T, conn net.Conn) <-chan error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		_, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: smartdns.test\r\nConnection: close\r\n\r\n")
		if err == nil {
			var response *http.Response
			response, err = http.ReadResponse(bufio.NewReader(conn), nil)
			if err == nil {
				_, err = io.Copy(io.Discard, response.Body)
				_ = response.Body.Close()
			}
		}
		result <- err
	}()
	return result
}

func TestShutdownWaitsForActiveRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer clientConn.Close()
		listener := &pipeListener{conn: serverConn, closed: make(chan struct{})}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		started, release := make(chan struct{}), make(chan struct{})
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-release
			_, _ = io.WriteString(w, "drained")
		})}
		defer server.Close()
		done := make(chan error, 1)
		go func() { done <- serve(ctx, server, listener, 5*time.Second) }()
		response := requestOnPipe(t, clientConn)
		<-started
		cancel()
		<-listener.closed
		synctest.Wait()
		early := false
		select {
		case err := <-done:
			t.Errorf("daemon returned before active request drained: %v", err)
			early = true
		default:
		}
		close(release)
		if err := <-response; err != nil {
			t.Fatalf("active response did not finish: %v", err)
		}
		time.Sleep(5 * time.Second) // virtual time lets the RED worker finish too
		if !early {
			if err := <-done; err != nil {
				t.Fatalf("graceful shutdown: %v", err)
			}
		}
	})
}

func TestShutdownTimeoutClosesActiveRequestAndReportsFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer clientConn.Close()
		listener := &pipeListener{conn: serverConn, closed: make(chan struct{})}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		started, cancelled := make(chan struct{}), make(chan struct{})
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
			close(cancelled)
		})}
		defer server.Close()
		done := make(chan error, 1)
		go func() { done <- serve(ctx, server, listener, 5*time.Second) }()
		response := requestOnPipe(t, clientConn)
		<-started
		start := time.Now()
		cancel()
		err := <-done
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("shutdown timeout not reported: %v", err)
		}
		if elapsed := time.Since(start); elapsed != 5*time.Second {
			t.Errorf("shutdown did not honor bounded drain: %s", elapsed)
		}
		// Close explicitly on the RED implementation too, so its handler exits.
		_ = server.Close()
		<-cancelled
		if err := <-response; err == nil {
			t.Fatal("incomplete active response unexpectedly succeeded")
		}
		time.Sleep(5 * time.Second) // finish the old implementation's worker
	})
}

func TestServeFailureDoesNotLeaveShutdownWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer serverConn.Close()
		defer clientConn.Close()
		listener := &pipeListener{conn: serverConn, accepted: true, closed: make(chan struct{})}
		_ = listener.Close()
		if err := serve(context.Background(), &http.Server{}, listener, time.Second); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("listener failure was lost: %v", err)
		}
	})
}

func TestShutdownTimeoutRetainsResourcesUntilCancelledHandlerExits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		serverConn, clientConn := net.Pipe()
		defer clientConn.Close()
		listener := &pipeListener{conn: serverConn, closed: make(chan struct{})}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		started, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
			close(cancelled)
			<-release
		})}
		done := make(chan error, 1)
		go func() { done <- serve(ctx, server, listener, time.Second) }()
		response := requestOnPipe(t, clientConn)
		<-started
		cancel()
		<-cancelled
		synctest.Wait()
		early := false
		select {
		case err := <-done:
			t.Errorf("resources released while cancelled handler still active: %v", err)
			early = true
		default:
		}
		close(release)
		<-response
		if !early {
			if err := <-done; !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("deadline lost: %v", err)
			}
		}
	})
}
