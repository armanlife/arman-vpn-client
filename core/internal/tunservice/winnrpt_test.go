package tunservice

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

type fakeNRPTValue struct {
	typ     string
	dword   uint32
	str     string
	strings []string
}

type fakeNRPTStore struct {
	keys        map[string]map[string]fakeNRPTValue
	volatile    map[string]bool
	baseEnsured []string
	deleted     []string
	created     []string
	writeOrder  []string
	flushCount  int
	ops         []string

	failEnsureBase error
	failCreate     error
	failDelete     error
	failWrite      map[string]error
	failFlush      error
}

func newFakeNRPTStore() *fakeNRPTStore {
	return &fakeNRPTStore{
		keys:      map[string]map[string]fakeNRPTValue{},
		volatile:  map[string]bool{},
		failWrite: map[string]error{},
	}
}

func (s *fakeNRPTStore) ensureBase(path string) error {
	s.ops = append(s.ops, "ensureBase:"+path)
	if s.failEnsureBase != nil {
		return s.failEnsureBase
	}
	s.baseEnsured = append(s.baseEnsured, path)
	return nil
}

func (s *fakeNRPTStore) createVolatile(path string) (nrptKey, error) {
	s.ops = append(s.ops, "createVolatile:"+path)
	if s.failCreate != nil {
		return nil, s.failCreate
	}
	s.created = append(s.created, path)
	s.keys[path] = map[string]fakeNRPTValue{}
	s.volatile[path] = true
	return &fakeNRPTKey{store: s, path: path}, nil
}

func (s *fakeNRPTStore) deleteKey(path string) error {
	s.ops = append(s.ops, "deleteKey:"+path)
	if s.failDelete != nil {
		return s.failDelete
	}
	s.deleted = append(s.deleted, path)
	if _, ok := s.keys[path]; !ok {
		return errNRPTNotExist
	}
	delete(s.keys, path)
	delete(s.volatile, path)
	return nil
}

func (s *fakeNRPTStore) flush() error {
	s.flushCount++
	s.ops = append(s.ops, "flush")
	return s.failFlush
}

type fakeNRPTKey struct {
	store  *fakeNRPTStore
	path   string
	closed bool
}

func (k *fakeNRPTKey) SetDWordValue(name string, value uint32) error {
	k.store.writeOrder = append(k.store.writeOrder, name)
	if err := k.store.failWrite[name]; err != nil {
		return err
	}
	k.store.keys[k.path][name] = fakeNRPTValue{typ: "REG_DWORD", dword: value}
	return nil
}

func (k *fakeNRPTKey) SetStringValue(name, value string) error {
	k.store.writeOrder = append(k.store.writeOrder, name)
	if err := k.store.failWrite[name]; err != nil {
		return err
	}
	k.store.keys[k.path][name] = fakeNRPTValue{typ: "REG_SZ", str: value}
	return nil
}

func (k *fakeNRPTKey) SetStringsValue(name string, value []string) error {
	k.store.writeOrder = append(k.store.writeOrder, name)
	if err := k.store.failWrite[name]; err != nil {
		return err
	}
	k.store.keys[k.path][name] = fakeNRPTValue{typ: "REG_MULTI_SZ", strings: slices.Clone(value)}
	return nil
}

func (k *fakeNRPTKey) Close() error {
	k.closed = true
	k.store.ops = append(k.store.ops, "close:"+k.path)
	return nil
}

type fakeWFPCloser struct {
	ops    *[]string
	closed int
	err    error
}

func (f *fakeWFPCloser) Close() error {
	f.closed++
	*f.ops = append(*f.ops, "wfp.Close")
	return f.err
}

func TestWinNRPTApplyWritesExpectedValuesAndFlushes(t *testing.T) {
	store := newFakeNRPTStore()
	n := winNRPT{store: store, flush: store.flush, server: adapterV4.Addr().Next().String()}

	if err := n.apply(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(store.baseEnsured, []string{nrptBaseKey}) {
		t.Fatalf("baseEnsured = %v, want [%s]", store.baseEnsured, nrptBaseKey)
	}
	if !store.volatile[nrptRuleKey] {
		t.Fatalf("key %s was not created volatile", nrptRuleKey)
	}
	if !strings.HasPrefix(nrptRuleKey, nrptBaseKey+`\`) {
		t.Fatalf("rule key %q is not a child of %q", nrptRuleKey, nrptBaseKey)
	}
	got := store.keys[nrptRuleKey]
	if v := got["Version"]; v.typ != "REG_DWORD" || v.dword != 2 {
		t.Fatalf("Version = %+v, want REG_DWORD 2", v)
	}
	if v := got["ConfigOptions"]; v.typ != "REG_DWORD" || v.dword != 0x8 {
		t.Fatalf("ConfigOptions = %+v, want REG_DWORD 0x8", v)
	}
	if v := got["GenericDNSServers"]; v.typ != "REG_SZ" || v.str != "198.18.0.2" {
		t.Fatalf("GenericDNSServers = %+v, want REG_SZ 198.18.0.2", v)
	}
	if v := got["Name"]; v.typ != "REG_MULTI_SZ" || !slices.Equal(v.strings, []string{"."}) {
		t.Fatalf("Name = %+v, want REG_MULTI_SZ [.]", v)
	}
	// Name must be written last so Windows Dnscache does not log Event 1023.
	if want := []string{"Version", "ConfigOptions", "GenericDNSServers", "Name"}; !slices.Equal(store.writeOrder, want) {
		t.Fatalf("writeOrder = %v, want %v", store.writeOrder, want)
	}
	if store.flushCount != 1 {
		t.Fatalf("flushCount = %d, want 1", store.flushCount)
	}
}

func TestWinNRPTPreservesSiblingRulesAndReplacesStaleKey(t *testing.T) {
	store := newFakeNRPTStore()
	siblingKey := nrptBaseKey + `\fe3cr.delivery.mp.microsoft.com`
	siblingVals := map[string]fakeNRPTValue{
		"Version": {typ: "REG_DWORD", dword: 2},
		"Name":    {typ: "REG_MULTI_SZ", strings: []string{"fe3cr.delivery.mp.microsoft.com"}},
	}
	store.keys[siblingKey] = siblingVals
	// Pre-existing non-volatile stale copy of our own subkey must be deleted
	// before creating the volatile key.
	store.keys[nrptRuleKey] = map[string]fakeNRPTValue{"Version": {typ: "REG_DWORD", dword: 1}}
	store.volatile[nrptRuleKey] = false

	n := winNRPT{store: store, flush: store.flush, server: "198.18.0.2"}
	if err := n.apply(); err != nil {
		t.Fatal(err)
	}
	if !store.volatile[nrptRuleKey] {
		t.Fatal("stale non-volatile rule was not replaced with a volatile key")
	}
	if _, ok := store.keys[siblingKey]; !ok {
		t.Fatal("apply deleted sibling NRPT rule")
	}

	if err := n.remove(); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.keys[nrptRuleKey]; ok {
		t.Fatal("dedicated NRPT rule still exists after remove")
	}
	gotSibling, ok := store.keys[siblingKey]
	if !ok || !slices.Equal(gotSibling["Name"].strings, []string{"fe3cr.delivery.mp.microsoft.com"}) {
		t.Fatalf("sibling NRPT rule modified or removed: %+v", gotSibling)
	}
	if store.flushCount != 2 {
		t.Fatalf("flushCount = %d, want 2 (apply + remove)", store.flushCount)
	}
	// Calling remove again when absent is a clean no-op with no extra flush.
	if err := n.remove(); err != nil {
		t.Fatal(err)
	}
	if store.flushCount != 2 {
		t.Fatalf("flushCount = %d, want 2 after idempotent remove", store.flushCount)
	}
}

func TestWinNRPTApplyRollsBackPartialWrite(t *testing.T) {
	for _, field := range []string{"Version", "ConfigOptions", "GenericDNSServers", "Name"} {
		t.Run(field, func(t *testing.T) {
			store := newFakeNRPTStore()
			store.failWrite[field] = errors.New("access denied")
			n := winNRPT{store: store, flush: store.flush, server: "198.18.0.2"}

			err := n.apply()
			if err == nil {
				t.Fatalf("apply succeeded despite %s write failure", field)
			}
			if _, ok := store.keys[nrptRuleKey]; ok {
				t.Fatalf("partial NRPT rule left behind after %s write failure", field)
			}
			// Key close must precede deleteKey during rollback.
			closeIdx := slices.Index(store.ops, "close:"+nrptRuleKey)
			lastDeleteIdx := -1
			for i, op := range store.ops {
				if op == "deleteKey:"+nrptRuleKey {
					lastDeleteIdx = i
				}
			}
			if closeIdx < 0 || lastDeleteIdx < closeIdx {
				t.Fatalf("expected key close before rollback delete; ops=%v", store.ops)
			}
		})
	}
}

func TestWinNRPTRejectsInvalidServer(t *testing.T) {
	for _, server := range []string{"", "not-an-ip", "0.0.0.0", "fdfe:dcba:9876::2", "::ffff:198.18.0.2"} {
		store := newFakeNRPTStore()
		n := winNRPT{store: store, flush: store.flush, server: server}
		if err := n.apply(); err == nil {
			t.Fatalf("expected error for invalid server %q", server)
		}
		if len(store.ops) != 0 {
			t.Fatalf("registry touched for invalid server %q: %v", server, store.ops)
		}
	}
}

func TestWinNRPTFlushFailureDoesNotAbortApplyOrRemove(t *testing.T) {
	store := newFakeNRPTStore()
	store.failFlush = errors.New("dnsapi error")
	n := winNRPT{store: store, flush: store.flush, server: "198.18.0.2"}

	if err := n.apply(); err != nil {
		t.Fatalf("apply failed on flush error: %v", err)
	}
	if _, ok := store.keys[nrptRuleKey]; !ok {
		t.Fatal("NRPT rule missing after apply")
	}
	if err := n.remove(); err != nil {
		t.Fatalf("remove failed on flush error: %v", err)
	}
	if _, ok := store.keys[nrptRuleKey]; ok {
		t.Fatal("NRPT rule still present after remove")
	}
}

func TestWindowsFilterSessionLifecycle(t *testing.T) {
	t.Run("starts WFP then NRPT and closes NRPT then WFP idempotently", func(t *testing.T) {
		store := newFakeNRPTStore()
		wfp := &fakeWFPCloser{ops: &store.ops}
		n := winNRPT{store: store, flush: store.flush, server: "198.18.0.2"}

		f, err := startWindowsFilters(func() (io.Closer, error) {
			store.ops = append(store.ops, "wfp.Start")
			return wfp, nil
		}, n)
		if err != nil {
			t.Fatal(err)
		}
		startIdx := slices.Index(store.ops, "wfp.Start")
		createIdx := slices.Index(store.ops, "createVolatile:"+nrptRuleKey)
		if startIdx < 0 || createIdx < startIdx {
			t.Fatalf("expected WFP start before NRPT create; ops=%v", store.ops)
		}

		store.ops = nil
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		wantClose := []string{"deleteKey:" + nrptRuleKey, "flush", "wfp.Close"}
		if !slices.Equal(store.ops, wantClose) {
			t.Fatalf("close ops = %v, want %v", store.ops, wantClose)
		}
		// Second Close is a no-op.
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if wfp.closed != 1 || len(store.ops) != len(wantClose) {
			t.Fatalf("Close was not idempotent: wfp.closed=%d ops=%v", wfp.closed, store.ops)
		}
	})

	t.Run("closes WFP if NRPT fails", func(t *testing.T) {
		store := newFakeNRPTStore()
		store.failCreate = errors.New("registry error")
		wfp := &fakeWFPCloser{ops: &store.ops}
		n := winNRPT{store: store, flush: store.flush, server: "198.18.0.2"}

		f, err := startWindowsFilters(func() (io.Closer, error) {
			return wfp, nil
		}, n)
		if err == nil || f != nil {
			t.Fatalf("got (%v, %v), want (nil, error)", f, err)
		}
		if wfp.closed != 1 {
			t.Fatalf("WFP was not closed after NRPT failure: closed=%d", wfp.closed)
		}
	})

	t.Run("does not install NRPT if WFP fails", func(t *testing.T) {
		store := newFakeNRPTStore()
		n := winNRPT{store: store, flush: store.flush, server: "198.18.0.2"}

		f, err := startWindowsFilters(func() (io.Closer, error) {
			return nil, errors.New("wfp error")
		}, n)
		if err == nil || f != nil {
			t.Fatalf("got (%v, %v), want (nil, error)", f, err)
		}
		if len(store.ops) != 0 {
			t.Fatalf("NRPT touched after WFP failure: %v", store.ops)
		}
	})
}
