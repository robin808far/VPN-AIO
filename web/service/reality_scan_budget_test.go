package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Tests using the package-wide permits must remain serial. Bubble-local
// channels with the production capacities let Wait prove that every worker is
// blocked, including workers waiting for a dial permit, without wall-clock sleeps.
func realityBudgetBubble(t *testing.T, work func(*testing.T)) {
	t.Helper()
	scanPermits, dialPermits := realityScanPermits, realityDialPermits
	if cap(scanPermits) != 4 || cap(dialPermits) != 16 || len(scanPermits) != 0 || len(dialPermits) != 0 {
		t.Fatalf("unexpected initial scan/dial capacity: %d/%d occupied %d/%d", cap(scanPermits), cap(dialPermits), len(scanPermits), len(dialPermits))
	}
	defer func() { realityScanPermits, realityDialPermits = scanPermits, dialPermits }()
	synctest.Test(t, func(t *testing.T) {
		realityScanPermits = make(chan struct{}, cap(scanPermits))
		realityDialPermits = make(chan struct{}, cap(dialPermits))
		work(t)
	})
}

// Count the client operation while the scanner still owns its dial permit.
// A fixture's server goroutine can outlive a cancelled client handshake and
// therefore cannot serve as the in-flight attempt counter.
type realityBudgetHelloConn struct {
	net.Conn
	once        sync.Once
	beforeHello func() error
	err         error
}

func (conn *realityBudgetHelloConn) Write(data []byte) (int, error) {
	conn.once.Do(func() { conn.err = conn.beforeHello() })
	if conn.err != nil {
		return 0, conn.err
	}
	return conn.Conn.Write(data)
}

func TestRealityScannerSharedCapacityLifecycle(t *testing.T) {
	certificate := realityTestCertificate(t, "budget fixture") // no SAN re-probe
	for _, stage := range []string{"resolve", "dial", "handshake"} {
		for _, ending := range []string{"completion", "cancellation", "timeout"} {
			t.Run(stage+"/"+ending, func(t *testing.T) {
				realityBudgetBubble(t, func(t *testing.T) {
					realityBudgetCapacityWave(t, certificate, stage, ending)
					// Exercise all four scan and sixteen dial slots again. Empty
					// counters alone would not prove that capacity is reusable.
					realityBudgetCapacityWave(t, certificate, "dial", "completion")
				})
			})
		}
	}
}

func realityBudgetCapacityWave(t *testing.T, certificate tls.Certificate, stage, ending string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	if ending == "timeout" {
		cancel()
		// The synctest clock advances to this deadline only after the
		// saturation assertions. No wall-clock delay schedules the workers.
		ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(time.Second))
	}
	defer cancel()
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	var active, maximum, calls atomic.Int32
	enter := func() {
		n := active.Add(1)
		for old := maximum.Load(); n > old && !maximum.CompareAndSwap(old, n); old = maximum.Load() {
		}
	}
	wait := func() error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	done := make(chan error, 4)
	for request := 0; request < 4; request++ {
		// Separate scanner instances must still share the same global caps.
		scanner := newRealityScanner(func(context.Context, string, string) ([]netip.Addr, error) {
			if err := wait(); err != nil {
				return nil, err
			}
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		}, func(probeCtx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || !strings.HasPrefix(address, "1.1.1.") || !strings.HasSuffix(address, ":443") {
				t.Errorf("unexpected pinned dial: %s %s", network, address)
			}
			calls.Add(1)
			if stage != "handshake" {
				enter()
				defer active.Add(-1)
				if err := wait(); err != nil {
					return nil, err
				}
				return nil, errors.New("fixture dial refusal")
			}
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				conn := tls.Server(server, &tls.Config{
					Certificates: []tls.Certificate{certificate},
					NextProtos:   []string{"h2"},
				})
				if err := conn.HandshakeContext(probeCtx); err != nil {
					if ending == "completion" {
						t.Errorf("released fixture handshake: %v", err)
					}
					return
				}
				var one [1]byte
				if n, err := conn.Read(one[:]); n != 0 || err != io.EOF {
					t.Errorf("scanner close after handshake: n=%d err=%v", n, err)
				}
			}()
			return &realityBudgetHelloConn{Conn: client, beforeHello: func() error {
				enter()
				defer active.Add(-1)
				return wait()
			}}, nil
		})
		go func() {
			if stage == "resolve" {
				_, err := scanner.scan(ctx, "edge.example")
				done <- err
				return
			}
			rows, err := scanner.find(ctx, "1.1.1.0/27")
			if err == nil && len(rows) != 32 {
				err = fmt.Errorf("finder returned %d rows, want 32", len(rows))
			}
			done <- err
		}()
	}
	synctest.Wait()
	if len(realityScanPermits) != 4 || len(done) != 0 {
		t.Fatalf("requests did not remain concurrently admitted: scans=%d completed=%d", len(realityScanPermits), len(done))
	}
	if stage == "resolve" {
		if calls.Load() != 0 || len(realityDialPermits) != 0 {
			t.Fatal("resolution barrier was bypassed")
		}
	} else if calls.Load() != 16 || active.Load() != 16 || len(realityDialPermits) != 16 {
		t.Fatalf("four finders must saturate exactly sixteen attempts: calls=%d active=%d permits=%d", calls.Load(), active.Load(), len(realityDialPermits))
	}
	extra := newRealityScanner(nil, func(context.Context, string, string) (net.Conn, error) {
		t.Error("overloaded request reached dial")
		return nil, errors.New("unexpected fixture dial")
	})
	if _, err := extra.scan(ctx, "1.1.1.1"); !errors.Is(err, ErrRealityScanBusy) {
		t.Fatalf("fifth request error=%v, want ErrRealityScanBusy", err)
	}
	switch ending {
	case "completion":
		unblock()
	case "cancellation":
		cancel()
	case "timeout":
		<-ctx.Done() // advance the fake clock to the request deadline
	}
	synctest.Wait()
	if len(done) != 4 || active.Load() != 0 || len(realityScanPermits) != 0 || len(realityDialPermits) != 0 {
		t.Fatalf("capacity leaked after %s: completed=%d active=%d scan=%d dial=%d", ending, len(done), active.Load(), len(realityScanPermits), len(realityDialPermits))
	}
	for request := 0; request < 4; request++ {
		err := <-done
		if ending == "completion" && err != nil || ending != "completion" && !errors.Is(err, ctx.Err()) {
			t.Errorf("%s request error=%v, context error=%v", ending, err, ctx.Err())
		}
	}
	if maximum.Load() > 16 {
		t.Fatalf("four requests oversubscribed the shared dial capacity: maximum=%d", maximum.Load())
	}
	if stage == "dial" && ending == "completion" && calls.Load() != 4*32*2 {
		t.Fatalf("queued attempts were lost: calls=%d want %d", calls.Load(), 4*32*2)
	}
	t.Logf("%s/%s: requests=4 calls=%d max-blocked-attempts=%d scan=0 dial=0", stage, ending, calls.Load(), maximum.Load())
}

func TestRealityFinderBudgetIsIndependentPerConcurrentRequest(t *testing.T) {
	local := realityTestTLSServer(t, &tls.Config{
		Certificates:     []tls.Certificate{realityTestCertificate(t, "discovery", "selected.example")},
		NextProtos:       []string{"h2"},
		CurvePreferences: []tls.CurveID{tls.CurveP256},
	})
	type requestKey struct{}
	type outcome struct {
		request int
		rows    []*RealityScanResult
		err     error
	}
	var dials [2]atomic.Int32
	entered := make(chan int, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dial := realityTestPublicDial(t, local)
	scanner := newRealityScanner(nil, func(ctx context.Context, network, address string) (net.Conn, error) {
		request := ctx.Value(requestKey{}).(int)
		if dials[request].Add(1) == 1 {
			entered <- request
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return dial(ctx, network, address)
	})
	done := make(chan outcome, 2)
	for request := 0; request < 2; request++ {
		go func() {
			rows, err := scanner.find(context.WithValue(ctx, requestKey{}, request), "1.1.1.0/24")
			done <- outcome{request: request, rows: rows, err: err}
		}()
	}
	for request := 0; request < 2; request++ {
		select {
		case <-entered:
		case <-time.After(10 * time.Second):
			t.Fatal("concurrent finders did not both reach the dial barrier")
		}
	}
	unblock()
	for request := 0; request < 2; request++ {
		var result outcome
		select {
		case result = <-done:
		case <-time.After(15 * time.Second):
			t.Fatal("concurrent finders did not finish")
		}
		if result.err != nil || len(result.rows) != 256 || dials[result.request].Load() != 512 {
			t.Fatalf("request %d: rows=%d err=%v dials=%d, want an independent budget of 512", result.request, len(result.rows), result.err, dials[result.request].Load())
		}
		var exhausted, tested int
		for _, row := range result.rows {
			if row.Error == ErrRealityScanProbeBudget.Error() {
				exhausted++
			}
			if row.SNITested && row.SNI == "selected.example" && row.TLSVersion == "1.3" && row.KeyExchange == "" {
				tested++ // both the curve retry and SAN re-probe reached TLS
			}
		}
		if exhausted == 0 || tested == 0 {
			t.Fatalf("request %d did not exercise both exhaustion and retry/SAN handshakes: exhausted=%d tested=%d", result.request, exhausted, tested)
		}
		t.Logf("request=%d dials=512 rows=256 exhausted=%d retry-and-SAN-tested=%d", result.request, exhausted, tested)
	}
	if len(realityScanPermits) != 0 || len(realityDialPermits) != 0 {
		t.Fatalf("budget exhaustion leaked capacity: scans=%d dials=%d", len(realityScanPermits), len(realityDialPermits))
	}
}
