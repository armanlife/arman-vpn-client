package tunservice

import (
	"io"

	"github.com/armanlife/arman-vpn-client/core/internal/wfp"
)

// startFilters keeps DNS (and, for an adapter without IPv6, IPv6) inside
// the adapter, for every program but these, and installs a volatile catch-all
// NRPT rule pointing "." to the TUN FakeDNS server so Windows Dnscache does
// not fall through to other adapters on empty NOERROR responses.
func startFilters(index uint32, programs []string, blockIPv6 bool) (io.Closer, error) {
	return startWindowsFilters(func() (io.Closer, error) {
		return wfp.Start(wfp.Rules{Interface: index, Programs: programs, BlockIPv6: blockIPv6})
	}, systemWinNRPT())
}

// restoreFilters removes Arman VPN's dedicated volatile NRPT subkey if left
// behind by an abrupt stop or crash.
func restoreFilters() error {
	return systemWinNRPT().remove()
}
