package service

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/warp"
)

type failedExit struct{ err error }

func (e failedExit) OpenTunnel(string) (net.Conn, error)             { return nil, e.err }
func (e failedExit) OpenUDP(string, string) (proxy.UDPTunnel, error) { return nil, e.err }
func (e failedExit) Close() error                                    { return nil }

func TestWarpExitNeverFallsBack(t *testing.T) {
	want := errors.New("exit unavailable")
	c := &proxy.Controller{Exit: failedExit{want}}
	if _, err := c.OpenTunnel("example.org:443"); err != want {
		t.Fatal(err)
	}
	if _, err := c.OpenTunnelForClient("example.org:443", "client"); err != want {
		t.Fatal(err)
	}
	if _, err := c.OpenUDP("example.org:443", "client"); err != want {
		t.Fatal(err)
	}
}

type localFirefox string

func (p localFirefox) OpenTunnel(target string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return socksDial(string(p))(ctx, "tcp", target)
}

// Opt-in: use a running Arman proxy and a disposable WARP identity.
func TestWarpExitLive(t *testing.T) {
	bin, addr := os.Getenv("ARMAN_TEST_AETHER"), os.Getenv("ARMAN_TEST_FIREFOX")
	if bin == "" || addr == "" {
		t.Skip("needs ARMAN_TEST_AETHER and ARMAN_TEST_FIREFOX")
	}
	old, _ := warp.Binary()
	warp.SetBinary(bin)
	defer warp.SetBinary(old)
	first := traceThrough(t.Context(), socksDial(addr))
	if !first.OK || first.verified {
		t.Fatal("expected a working Firefox proxy without WARP exit")
	}
	exit, err := newWarpExit(t.Context(), localFirefox(addr), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer exit.Close()
	controller := &proxy.Controller{Exit: exit}
	last := traceThrough(t.Context(), func(_ context.Context, _, target string) (net.Conn, error) {
		return controller.OpenTunnel(target)
	})
	if !last.OK || !last.verified || last.IP == first.IP {
		t.Fatal("WARP exit not confirmed or address unchanged")
	}
	t.Logf("Firefox %s → WARP %s, IP changed", first.Country, last.Country)
}

func TestWarpExitExcludesOtherModes(t *testing.T) {
	cfg := config.Default()
	cfg.Network.WarpAfterMozilla = true
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if warpWanted(cfg.Network) || warpOnly(cfg.Network) {
		t.Fatal("WARP must never precede or replace Mozilla in exit mode")
	}
	cfg.Network.WarpOnly = true
	if cfg.Validate() == nil {
		t.Fatal("incompatible modes accepted")
	}
}

// With the release engine, the HTTP/2 Mozilla fixture must see Aether's
// requests and its refusal must prevent the chain from becoming usable.
func TestWarpExitFirstHop(t *testing.T) {
	bin := os.Getenv("ARMAN_TEST_AETHER")
	if bin == "" {
		t.Skip("set ARMAN_TEST_AETHER to the pinned engine")
	}
	d, f := runLazyDaemon(t)
	c, release, err := d.useController(d.currentEngine(), wakeForTest)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	old, _ := warp.Binary()
	warp.SetBinary(bin)
	defer warp.SetBinary(old)
	before := f.connects.Load()
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	if err := startWarpExit(ctx, c); err == nil || c.Exit != nil {
		t.Fatal("chain accepted a blocked first hop")
	}
	if f.connects.Load() <= before {
		t.Fatal("Aether did not reach the Mozilla fixture")
	}
}
