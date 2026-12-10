package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/evasion"
	"github.com/armanlife/arman-vpn-client/core/internal/guardian"
	"github.com/armanlife/arman-vpn-client/core/internal/netstate"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/warp"
)

// A direct connection that tries a network that needed WARP gets no head
// start, less of one in Iran, and warpHeadStart elsewhere.
func TestWarpHeadStart(t *testing.T) {
	for _, c := range []struct {
		again   bool
		country string
		want    time.Duration
	}{{true, "", 0}, {true, "IR", 0}, {false, "IR", 2 * time.Second}, {false, "DE", warpHeadStart}, {false, "", warpHeadStart}} {
		if got := warpHeadStartFor(c.again, c.country); got != c.want {
			t.Fatalf("again=%v country=%q: %s, want %s", c.again, c.country, got, c.want)
		}
	}
}

// onNetwork makes d's network the operator key, without asking anyone.
func onNetwork(d *Daemon, key string) {
	d.operatorCache.mu.Lock()
	d.operatorCache.local, d.operatorCache.op = netstate.RouteIdentity(), netOperator{key: key}
	d.operatorCache.mu.Unlock()
}

// A strike is counted only when Mozilla was not reached directly and was
// through WARP at the same moment; then the network's next connection goes
// through WARP from the start. An account's trouble does not try WARP.
func TestWarpStrikeNeedsWarpToGetThrough(t *testing.T) {
	d := startFakeWarp(t, "ready", time.Minute)
	warpActive.Store(false)
	d.cfg.Network.WarpEnabled = true
	onNetwork(d, "AS1")
	memory := evasion.NetworkMemory()
	timeout := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("i/o timeout")}

	// The quota used up: not WARP's to fix, and not counted.
	calls := 0
	_, err := d.connectWithWarp(context.Background(), func() (*proxy.Controller, error) {
		calls++
		return nil, fmt.Errorf("pass: %w", guardian.ErrQuotaExceeded)
	})
	if err == nil || calls != 1 || warpActive.Load() || memory.Strikes(warpDir, "AS1") != 0 {
		t.Fatalf("quota: calls=%d through_warp=%v strikes=%d", calls, warpActive.Load(), memory.Strikes(warpDir, "AS1"))
	}

	// Not directly, nor through WARP (no signal): not counted.
	calls = 0
	_, _ = d.connectWithWarp(context.Background(), func() (*proxy.Controller, error) {
		calls++
		return nil, timeout
	})
	if calls != 2 || memory.Strikes(warpDir, "AS1") != 0 {
		t.Fatalf("no signal: calls=%d strikes=%d", calls, memory.Strikes(warpDir, "AS1"))
	}

	// Not directly, but through WARP: counted.
	warpActive.Store(false)
	calls = 0
	_, err = d.connectWithWarp(context.Background(), func() (*proxy.Controller, error) {
		calls++
		if calls == 1 {
			return nil, timeout
		}
		return nil, nil
	})
	if err != nil || memory.Strikes(warpDir, "AS1") != 1 {
		t.Fatalf("blocked: err=%v strikes=%d", err, memory.Strikes(warpDir, "AS1"))
	}

	// The next one goes through WARP from the start.
	warpActive.Store(false)
	var first bool
	_, _ = d.connectWithWarp(context.Background(), func() (*proxy.Controller, error) {
		first = warpActive.Load()
		return nil, nil
	})
	if !first {
		t.Fatal("a network that needed WARP was tried directly first")
	}
}

// Under WARP, a Mozilla server that answers directly again forgets the
// network's strikes, and the next connection tries directly, with WARP
// started at once.
func TestWarpDirectCheckForgetsStrikes(t *testing.T) {
	d := startFakeWarp(t, "ready", time.Minute)
	d.mu.Lock()
	d.cfg.Network.WarpEnabled = true
	d.engine = &proxyEngine{}
	d.engine.selected = proxy.Candidate{Addr: "server.example:443"}
	d.mu.Unlock()
	memory := evasion.NetworkMemory()
	memory.Note(warpDir, "AS1", false)
	oldEvery, oldReaches := directCheckEvery, directReaches
	t.Cleanup(func() {
		// Stop the watcher before restoring the globals it reads.
		d.stopOnce.Do(func() { close(d.stop) })
		time.Sleep(100 * time.Millisecond)
		directCheckEvery, directReaches = oldEvery, oldReaches
	})
	directCheckEvery = 20 * time.Millisecond
	var reach atomic.Bool
	directReaches = func(string) bool { return reach.Load() }

	d.watchDirect("AS1")
	time.Sleep(100 * time.Millisecond)
	if memory.Strikes(warpDir, "AS1") != 1 {
		t.Fatal("strikes forgotten while Mozilla did not answer directly")
	}
	reach.Store(true)
	deadline := time.Now().Add(3 * time.Second)
	for memory.Strikes(warpDir, "AS1") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("strikes kept after Mozilla answered directly")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if again := d.directAgain.Load(); again == nil || *again != "AS1" {
		t.Fatal("the next connection does not know to try directly at once")
	}
}

// fakeCarries makes WARP's check answer ok.
func fakeCarries(t *testing.T, ok bool) {
	t.Helper()
	old := warpCarries
	t.Cleanup(func() { warpCarries = old })
	warpCarries = func() (bool, string) { return ok, "test" }
}

// Through a WARP that carries nothing, a server's failure is not the
// server's: WARP is stopped, so the next connection chooses the way anew.
func TestWatchStopsWarpThatCarriesNothing(t *testing.T) {
	d := startFakeWarp(t, "ready", time.Minute)
	d.mu.Lock()
	d.cfg.Network.WarpEnabled = true
	d.mu.Unlock()
	fakeCarries(t, false)
	if d.blameServer(errors.New("i/o timeout")) {
		t.Fatal("a server blamed while WARP was not checked")
	}
	if !waitWarp(false, 3*time.Second) {
		t.Fatal("WARP that carries nothing still runs")
	}
	if warpActive.Load() {
		t.Fatal("WARP still carries the connections")
	}
}

// Through a WARP that carries traffic, the failures are the server's.
func TestWatchBlamesServerWhenWarpCarries(t *testing.T) {
	d := startFakeWarp(t, "ready", time.Minute)
	d.mu.Lock()
	d.cfg.Network.WarpEnabled = true
	d.mu.Unlock()
	fakeCarries(t, true)
	if d.blameServer(errors.New("i/o timeout")) {
		t.Fatal("a server blamed before WARP was checked")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !d.blameServer(errors.New("i/o timeout")) {
		if time.Now().After(deadline) {
			t.Fatal("the server is never blamed through a WARP that works")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if warp.Default.Address() == "" || !warpActive.Load() {
		t.Fatal("a WARP that works was stopped")
	}
}

// Directly, the failures stay the server's; without a session nothing is
// changed.
func TestWatchDirectFailures(t *testing.T) {
	d := startFakeWarp(t, "ready", time.Minute)
	warpActive.Store(false)
	d.cfg.Network.WarpEnabled = true
	for range pathStrikes + 1 {
		if !d.blameServer(errors.New("i/o timeout")) {
			t.Fatal("a direct failure not put on the server")
		}
	}
	d.pathWatch.mu.Lock()
	changed := d.pathWatch.changed
	d.pathWatch.mu.Unlock()
	if !changed.IsZero() {
		t.Fatal("the way changed without a session")
	}
}
