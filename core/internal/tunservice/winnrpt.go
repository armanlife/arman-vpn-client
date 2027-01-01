package tunservice

import (
	"errors"
	"fmt"
	"io"
	"net/netip"
	"sync"

	"github.com/armanlife/arman-vpn-client/core/internal/logx"
)

// The Windows Name Resolution Policy Table (NRPT) rule that pins the root
// namespace (".") to the TUN adapter's FakeDNS server while the TUN runs
// (filters_windows.go). Without it, Windows Dnscache falls through to every
// other connected adapter whenever FakeDNS returns an empty NOERROR response
// (such as AAAA, HTTPS, TXT, or SRV), stalling dual-stack lookups for ~11s
// because the WFP filters drop port-53 traffic outside the tunnel.
//
// Only Arman VPN's own dedicated subkey is created (with REG_OPTION_VOLATILE,
// so Windows removes it automatically on reboot if the service crashes or
// loses power) and deleted; sibling NRPT rules are left untouched.
// Plain code without a build tag, so its tests run everywhere.
const (
	nrptBaseKey       = `SYSTEM\CurrentControlSet\Services\Dnscache\Parameters\DnsPolicyConfig`
	nrptRuleName      = `ArmanVPN-TUN`
	nrptRuleKey       = nrptBaseKey + `\` + nrptRuleName
	nrptVersion       = uint32(2)
	nrptConfigGeneric = uint32(0x8)
	nrptRootNamespace = "."
	regOptionVolatile = uint32(0x00000001)
)

// nrptStore wraps the registry operations used by winNRPT; tests fake it.
type nrptStore interface {
	ensureBase(path string) error
	createVolatile(path string) (nrptKey, error)
	deleteKey(path string) error
}

// nrptKey is an open NRPT rule registry key.
type nrptKey interface {
	SetDWordValue(name string, value uint32) error
	SetStringValue(name, value string) error
	SetStringsValue(name string, value []string) error
	Close() error
}

// errNRPTNotExist indicates the dedicated NRPT subkey (or its parent) is absent.
var errNRPTNotExist = errors.New("NRPT rule does not exist")

// winNRPT manages the volatile catch-all NRPT rule for the TUN DNS server.
type winNRPT struct {
	store  nrptStore
	flush  func() error
	server string
}

// apply installs the volatile NRPT rule pointing "." to n.server and flushes
// the Windows DNS resolver cache. Values are written with Name last so
// Dnscache does not log Event 1023 by reading a half-written rule.
func (n winNRPT) apply() error {
	addr, err := netip.ParseAddr(n.server)
	if err != nil || !addr.Is4() || addr.IsUnspecified() {
		return fmt.Errorf("invalid TUN DNS server %q for NRPT rule", n.server)
	}
	if err := n.store.ensureBase(nrptBaseKey); err != nil {
		return fmt.Errorf("ensuring NRPT base key %s: %w", nrptBaseKey, err)
	}
	// Delete any stale copy of our own dedicated subkey so RegCreateKeyExW
	// cannot silently reopen an existing non-volatile key. Sibling rules
	// under nrptBaseKey are never touched.
	if err := n.store.deleteKey(nrptRuleKey); err != nil && !errors.Is(err, errNRPTNotExist) {
		return fmt.Errorf("removing stale NRPT rule %s: %w", nrptRuleKey, err)
	}
	k, err := n.store.createVolatile(nrptRuleKey)
	if err != nil {
		return fmt.Errorf("creating volatile NRPT rule %s: %w", nrptRuleKey, err)
	}
	writeErr := writeNRPTValues(k, addr.String())
	if writeErr != nil {
		_ = n.remove()
		return fmt.Errorf("writing NRPT rule %s: %w", nrptRuleKey, writeErr)
	}
	if n.flush != nil {
		if err := n.flush(); err != nil {
			logx.Warn("flushing the Windows DNS cache after adding the NRPT rule failed err=%s", logx.Err(err))
		}
	}
	return nil
}

func writeNRPTValues(k nrptKey, server string) error {
	defer k.Close()
	if err := k.SetDWordValue("Version", nrptVersion); err != nil {
		return err
	}
	if err := k.SetDWordValue("ConfigOptions", nrptConfigGeneric); err != nil {
		return err
	}
	if err := k.SetStringValue("GenericDNSServers", server); err != nil {
		return err
	}
	// Write Name last so Dnscache does not see a partial rule while it is being populated.
	return k.SetStringsValue("Name", []string{nrptRootNamespace})
}

// remove deletes Arman VPN's dedicated NRPT subkey (leaving sibling rules
// untouched) and flushes the Windows DNS resolver cache if a rule was removed.
func (n winNRPT) remove() error {
	err := n.store.deleteKey(nrptRuleKey)
	if errors.Is(err, errNRPTNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("removing NRPT rule %s: %w", nrptRuleKey, err)
	}
	if n.flush != nil {
		if ferr := n.flush(); ferr != nil {
			logx.Warn("flushing the Windows DNS cache after removing the NRPT rule failed err=%s", logx.Err(ferr))
		}
	}
	return nil
}

// windowsFilterSession holds both the WFP filter session and the volatile NRPT
// rule. Close removes NRPT first (flushing the DNS cache) and then closes WFP,
// so DNS queries never leak outside the tunnel during teardown.
type windowsFilterSession struct {
	wfp  io.Closer
	nrpt winNRPT
	once sync.Once
	err  error
}

func startWindowsFilters(startWFP func() (io.Closer, error), nrpt winNRPT) (io.Closer, error) {
	wf, err := startWFP()
	if err != nil {
		return nil, err
	}
	if err := nrpt.apply(); err != nil {
		return nil, errors.Join(fmt.Errorf("installing NRPT rule: %w", err), wf.Close())
	}
	return &windowsFilterSession{wfp: wf, nrpt: nrpt}, nil
}

func (f *windowsFilterSession) Close() error {
	f.once.Do(func() {
		nrptErr := f.nrpt.remove()
		var wfpErr error
		if f.wfp != nil {
			wfpErr = f.wfp.Close()
		}
		f.err = errors.Join(nrptErr, wfpErr)
	})
	return f.err
}
