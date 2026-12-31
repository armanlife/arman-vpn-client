package service

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"path/filepath"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/tun"
	"github.com/armanlife/arman-vpn-client/core/internal/warp"
)

// The private listener belongs to one Mozilla controller. It never sees
// routing rules or the public proxy, both of which could cause a loop.
type warpExit struct {
	engine warp.Engine
	first  net.Listener
}

func startWarpExit(ctx context.Context, c *proxy.Controller) error {
	exit, err := newWarpExit(ctx, proxy.MozillaHop{Controller: c}, filepath.Join(warpDir, "exit"))
	if err == nil {
		c.Exit = exit
	}
	return err
}

func newWarpExit(ctx context.Context, first interface {
	OpenTunnel(string) (net.Conn, error)
}, dir string) (*warpExit, error) {
	if !warp.Available() {
		return nil, errors.New("this build has no WARP engine")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	exit := &warpExit{first: ln}
	password := rand.Text()
	server := proxy.NewSOCKSServer(first, config.HandshakeTimeout, 0, 64)
	server.Auth = proxy.SOCKSCredentials("warp", password)
	go proxy.ServeSOCKS(ln, server)
	exit.engine.SetOptions(warp.Options{
		Upstream:  "socks5://warp:" + password + "@" + ln.Addr().String(),
		Transport: "h2",
	})
	wait, cancel := context.WithTimeout(ctx, warpReadyWait)
	defer cancel()
	addr, err := exit.engine.Start(dir)
	if err == nil {
		err = exit.engine.WaitReady(wait)
	}
	if err == nil {
		result := traceThrough(wait, socksDial(addr))
		if !result.OK || !result.verified || net.ParseIP(result.IP) == nil {
			err = errors.New("Cloudflare did not confirm the WARP exit")
		}
	}
	if err != nil {
		_ = exit.Close()
		return nil, err
	}
	return exit, nil
}

func (e *warpExit) Close() error {
	err := e.first.Close()
	e.engine.Stop()
	return err
}

func (e *warpExit) OpenTunnel(target string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return socksDial(e.engine.Address())(ctx, "tcp", target)
}

func (e *warpExit) OpenUDP(target, _ string) (proxy.UDPTunnel, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	assoc, err := tun.SOCKS5Associate(ctx, e.engine.Address(), "", "")
	if err != nil {
		return nil, err
	}
	return &warpUDPTunnel{assoc: assoc, target: target}, nil
}
