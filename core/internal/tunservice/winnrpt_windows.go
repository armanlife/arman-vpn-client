package tunservice

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	modAdvapi32               = windows.NewLazySystemDLL("advapi32.dll")
	procRegCreateKeyExW       = modAdvapi32.NewProc("RegCreateKeyExW")
	modDNSAPI                 = windows.NewLazySystemDLL("dnsapi.dll")
	procDnsFlushResolverCache = modDNSAPI.NewProc("DnsFlushResolverCache")
)

func systemWinNRPT() winNRPT {
	return winNRPT{
		store:  winNRPTStore{},
		flush:  flushWindowsDNS,
		server: adapterV4.Addr().Next().String(),
	}
}

type winNRPTStore struct{}

// ensureBase guarantees DnsPolicyConfig exists as a non-volatile container key
// so creating our child subkey with REG_OPTION_VOLATILE never turns a missing
// parent volatile.
func (winNRPTStore) ensureBase(path string) error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, path, registry.CREATE_SUB_KEY)
	if err != nil {
		return err
	}
	return k.Close()
}

func (winNRPTStore) createVolatile(path string) (nrptKey, error) {
	sub, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	if err := procRegCreateKeyExW.Find(); err != nil {
		return nil, err
	}
	var handle windows.Handle
	var disposition uint32
	r, _, _ := procRegCreateKeyExW.Call(
		uintptr(registry.LOCAL_MACHINE),
		uintptr(unsafe.Pointer(sub)),
		0,
		0,
		uintptr(regOptionVolatile),
		uintptr(registry.SET_VALUE|registry.QUERY_VALUE),
		0,
		uintptr(unsafe.Pointer(&handle)),
		uintptr(unsafe.Pointer(&disposition)),
	)
	if r != 0 {
		return nil, windows.Errno(r)
	}
	return winNRPTKey{k: registry.Key(handle)}, nil
}

func (winNRPTStore) deleteKey(path string) error {
	err := registry.DeleteKey(registry.LOCAL_MACHINE, path)
	if errors.Is(err, registry.ErrNotExist) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return errNRPTNotExist
	}
	return err
}

type winNRPTKey struct {
	k registry.Key
}

func (w winNRPTKey) SetDWordValue(name string, value uint32) error {
	return w.k.SetDWordValue(name, value)
}

func (w winNRPTKey) SetStringValue(name, value string) error {
	return w.k.SetStringValue(name, value)
}

func (w winNRPTKey) SetStringsValue(name string, value []string) error {
	return w.k.SetStringsValue(name, value)
}

func (w winNRPTKey) Close() error {
	return w.k.Close()
}

// flushWindowsDNS calls DnsFlushResolverCache in dnsapi.dll so Windows
// Dnscache picks up NRPT additions and removals immediately without relying on
// "sc control Dnscache paramchange" (which fails with error 1052 on Windows 10/11).
func flushWindowsDNS() error {
	if err := procDnsFlushResolverCache.Find(); err != nil {
		return err
	}
	r, _, err := procDnsFlushResolverCache.Call()
	if r == 0 {
		if err != nil && err != windows.ERROR_SUCCESS {
			return err
		}
		return fmt.Errorf("DnsFlushResolverCache failed")
	}
	return nil
}
