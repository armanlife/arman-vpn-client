package tunservice

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeDNSSetup answers like networksetup for Wi-Fi (the user's own DNS
// server), Ethernet (the network's), and a disabled Bluetooth PAN.
type fakeDNSSetup struct {
	dns   map[string][]string
	calls []string
	// fail makes setting this service's servers fail, the way networksetup
	// does: a message, and no error.
	fail string
}

func newFakeDNSSetup(t *testing.T) (*fakeDNSSetup, macDNS) {
	f := &fakeDNSSetup{dns: map[string][]string{
		"Wi-Fi":         {"1.1.1.1", "2606:4700:4700::1111"},
		"Ethernet":      nil,
		"Bluetooth PAN": nil,
	}}
	return f, macDNS{run: f.run, backup: filepath.Join(t.TempDir(), "dns-backup.json"), server: "198.18.0.2"}
}

func (f *fakeDNSSetup) run(args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	if args[0] == "-listallnetworkservices" {
		return "An asterisk (*) denotes that a network service is disabled.\nWi-Fi\nEthernet\n*Bluetooth PAN", nil
	}
	servers, ok := f.dns[args[1]]
	if !ok {
		return "** Error: " + args[1] + " is not a recognized network service.", nil
	}
	switch args[0] {
	case "-getdnsservers":
		if len(servers) == 0 {
			return "There aren't any DNS Servers set on " + args[1] + ".", nil
		}
		return strings.Join(servers, "\n"), nil
	case "-setdnsservers":
		if args[1] == f.fail {
			return "** Error: The parameters were not valid.", nil
		}
		if args[2] == "Empty" {
			f.dns[args[1]] = nil
		} else {
			f.dns[args[1]] = append([]string(nil), args[2:]...)
		}
		return "", nil
	}
	return "", fmt.Errorf("unexpected %v", args)
}

func TestTheTunsDNSServerIsSetOnEveryServiceAndSetBack(t *testing.T) {
	f, m := newFakeDNSSetup(t)
	if err := m.apply(); err != nil {
		t.Fatal(err)
	}
	for s, servers := range f.dns {
		if !slices.Equal(servers, []string{"198.18.0.2"}) {
			t.Errorf("%s has %v", s, servers)
		}
	}
	if _, err := os.Stat(m.backup); err != nil {
		t.Fatalf("no backup: %v", err)
	}
	// Checked again while the TUN runs: nothing to change.
	f.calls = nil
	if err := m.apply(); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "-setdnsservers") {
			t.Errorf("set again: %s", c)
		}
	}

	if err := m.restore(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.dns["Wi-Fi"], []string{"1.1.1.1", "2606:4700:4700::1111"}) || f.dns["Ethernet"] != nil || f.dns["Bluetooth PAN"] != nil {
		t.Fatalf("set back to %v", f.dns)
	}
	if _, err := os.Stat(m.backup); !os.IsNotExist(err) {
		t.Fatalf("the backup is still there: %v", err)
	}
}

// A crash leaves the TUN's DNS server and the backup: the service sets
// them back when it starts again, with a new macDNS.
func TestTheDNSServersAreSetBackAfterACrash(t *testing.T) {
	f, m := newFakeDNSSetup(t)
	if err := m.apply(); err != nil {
		t.Fatal(err)
	}
	again := macDNS{run: f.run, backup: m.backup, server: m.server}
	if err := again.restore(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.dns["Wi-Fi"], []string{"1.1.1.1", "2606:4700:4700::1111"}) || f.dns["Ethernet"] != nil {
		t.Fatalf("set back to %v", f.dns)
	}
	// Without a backup there is nothing to do.
	f.calls = nil
	if err := again.restore(); err != nil || len(f.calls) != 0 {
		t.Fatalf("restore without a backup: %v, calls %v", err, f.calls)
	}
}

// A setting the user changes while the TUN runs is set back to what they
// chose, not to what it was before; one they change after stays.
func TestADNSSettingChangedMeanwhileIsKept(t *testing.T) {
	f, m := newFakeDNSSetup(t)
	if err := m.apply(); err != nil {
		t.Fatal(err)
	}
	f.dns["Wi-Fi"] = []string{"9.9.9.9"}
	if err := m.apply(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.dns["Wi-Fi"], []string{"198.18.0.2"}) {
		t.Fatalf("Wi-Fi has %v while the TUN runs", f.dns["Wi-Fi"])
	}
	f.dns["Ethernet"] = []string{"8.8.8.8"}
	if err := m.restore(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.dns["Wi-Fi"], []string{"9.9.9.9"}) || !slices.Equal(f.dns["Ethernet"], []string{"8.8.8.8"}) {
		t.Fatalf("set back to %v", f.dns)
	}
}

// networksetup reports some failures only in its output.
func TestAFailedDNSSettingIsAnError(t *testing.T) {
	f, m := newFakeDNSSetup(t)
	f.fail = "Ethernet"
	err := m.apply()
	if err == nil || !strings.Contains(err.Error(), "Ethernet") {
		t.Fatalf("got %v", err)
	}
	// What was changed is still set back.
	f.fail = ""
	if err := m.restore(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.dns["Wi-Fi"], []string{"1.1.1.1", "2606:4700:4700::1111"}) {
		t.Fatalf("Wi-Fi has %v", f.dns["Wi-Fi"])
	}
	if _, err := m.get("Nowhere"); err == nil {
		t.Fatal("reading an unknown service succeeded")
	}
}

func TestDNSRecheckSkipsNetworksetupWhileSystemConfigIsUnchanged(t *testing.T) {
	dir := t.TempDir()
	prefs := filepath.Join(dir, "preferences.plist")
	ifaces := filepath.Join(dir, "NetworkInterfaces.plist")
	for _, p := range []string{prefs, ifaces} {
		if err := os.WriteFile(p, []byte("v1"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	f, m := newFakeDNSSetup(t)
	w := macDNSWatch{dns: m, files: []string{prefs, ifaces}}
	if err := w.apply(); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	for i := 0; i < 3; i++ {
		if err := w.recheck(); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("recheck called networksetup while watched files were unchanged: %v", f.calls)
	}

	// Simulate macOS updating SystemConfiguration and changing Wi-Fi DNS.
	tmp := prefs + ".tmp"
	if err := os.WriteFile(tmp, []byte("v2-updated"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(tmp, future, future); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, prefs); err != nil {
		t.Fatal(err)
	}
	f.dns["Wi-Fi"] = []string{"9.9.9.9"}

	if err := w.recheck(); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) == 0 {
		t.Fatal("recheck skipped networksetup after watched file changed")
	}
	if !slices.Equal(f.dns["Wi-Fi"], []string{"198.18.0.2"}) {
		t.Fatalf("Wi-Fi has %v while TUN runs", f.dns["Wi-Fi"])
	}
	f.calls = nil
	if err := w.recheck(); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("recheck did not skip after clean re-apply: %v", f.calls)
	}
	if err := m.restore(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.dns["Wi-Fi"], []string{"9.9.9.9"}) {
		t.Fatalf("restored Wi-Fi to %v; want [9.9.9.9]", f.dns["Wi-Fi"])
	}

	// A failed apply clears cached stats so the next tick retries even without
	// another file change.
	f2, m2 := newFakeDNSSetup(t)
	w2 := macDNSWatch{dns: m2, files: []string{prefs, ifaces}}
	if err := w2.apply(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefs, []byte("v3-changed-again"), 0o644); err != nil {
		t.Fatal(err)
	}
	future2 := future.Add(2 * time.Second)
	if err := os.Chtimes(prefs, future2, future2); err != nil {
		t.Fatal(err)
	}
	f2.dns["Ethernet"] = nil
	f2.fail = "Ethernet"
	if err := w2.recheck(); err == nil {
		t.Fatal("expected recheck error when Ethernet failed")
	}
	f2.fail = ""
	f2.calls = nil
	if err := w2.recheck(); err != nil {
		t.Fatal(err)
	}
	if len(f2.calls) == 0 {
		t.Fatal("recheck did not retry after previous error")
	}
	f2.calls = nil
	if err := w2.recheck(); err != nil {
		t.Fatal(err)
	}
	if len(f2.calls) != 0 {
		t.Fatalf("recheck did not cache stats after retry succeeded: %v", f2.calls)
	}

	// Missing watched files fall back to running apply.
	wMissing := macDNSWatch{dns: m2, files: []string{filepath.Join(dir, "missing.plist")}}
	if err := wMissing.apply(); err != nil {
		t.Fatal(err)
	}
	f2.calls = nil
	if err := wMissing.recheck(); err != nil {
		t.Fatal(err)
	}
	if len(f2.calls) == 0 {
		t.Fatal("expected fallback to apply when a watched file is missing")
	}
}
