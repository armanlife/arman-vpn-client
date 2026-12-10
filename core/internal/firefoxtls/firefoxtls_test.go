package firefoxtls

import (
	"net"
	"slices"
	"testing"

	utls "github.com/refraction-networking/utls"
)

// The Firefox-shaped hello is a fingerprint: Fastly may refuse a hello
// that is not a browser's. Pin its observable shape (built the way
// Handshake builds it, but without a network) so an edit or a utls
// upgrade that drifts it fails here instead of in the field.
func TestHelloShapePinned(t *testing.T) {
	conn := utls.UClient(&net.TCPConn{}, &utls.Config{ServerName: "vpn.mozilla.org", OmitEmptyPsk: true}, utls.HelloCustom)
	if err := conn.ApplyPreset(Hello("h2", "http/1.1")); err != nil {
		t.Fatal(err)
	}
	if err := conn.BuildHandshakeState(); err != nil {
		t.Fatal(err)
	}
	hello := conn.HandshakeState.Hello
	if hello == nil || len(hello.Raw) == 0 {
		t.Fatal("no ClientHello was built")
	}
	if hello.ServerName != "vpn.mozilla.org" {
		t.Errorf("ServerName = %q, want vpn.mozilla.org", hello.ServerName)
	}
	if !slices.Equal(hello.AlpnProtocols, []string{"h2", "http/1.1"}) {
		t.Errorf("AlpnProtocols = %v, want [h2 http/1.1]", hello.AlpnProtocols)
	}
	wantSuites := []uint16{
		utls.TLS_AES_128_GCM_SHA256,
		utls.TLS_CHACHA20_POLY1305_SHA256,
		utls.TLS_AES_256_GCM_SHA384,
		utls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
		utls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		utls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
		utls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
		utls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
		utls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		utls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA,
		utls.TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA,
		utls.TLS_RSA_WITH_AES_128_GCM_SHA256,
		utls.TLS_RSA_WITH_AES_256_GCM_SHA384,
		utls.TLS_RSA_WITH_AES_128_CBC_SHA,
		utls.TLS_RSA_WITH_AES_256_CBC_SHA,
	}
	if !slices.Equal(hello.CipherSuites, wantSuites) {
		t.Errorf("CipherSuites = %x, want %x", hello.CipherSuites, wantSuites)
	}
	if !slices.Contains(hello.SupportedVersions, utls.VersionTLS13) ||
		!slices.Contains(hello.SupportedVersions, utls.VersionTLS12) {
		t.Errorf("SupportedVersions = %x, want TLS 1.3 and 1.2 offered", hello.SupportedVersions)
	}
	if len(hello.SupportedCurves) == 0 || hello.SupportedCurves[0] != utls.X25519MLKEM768 {
		t.Errorf("SupportedCurves = %v, want X25519MLKEM768 first", hello.SupportedCurves)
	}
	keyShares := map[utls.CurveID]bool{}
	for _, ks := range hello.KeyShares {
		keyShares[ks.Group] = true
	}
	for _, want := range []utls.CurveID{utls.X25519MLKEM768, utls.X25519, utls.CurveP256} {
		if !keyShares[want] {
			t.Errorf("no key share for group %v (have %v)", want, hello.KeyShares)
		}
	}
}

func TestHelloCarriesGreaseECHAndRecordLimit(t *testing.T) {
	var greaseECH, recordLimit bool
	for _, ext := range Hello("h2").Extensions {
		switch ext.(type) {
		case *utls.GREASEEncryptedClientHelloExtension:
			greaseECH = true
		case *utls.FakeRecordSizeLimitExtension:
			recordLimit = true
		}
	}
	if !greaseECH {
		t.Error("the spec must carry the GREASE ECH extension (Firefox sends one)")
	}
	if !recordLimit {
		t.Error("the spec must carry the fake record size limit extension")
	}
	if got := Hello().Extensions; len(got) == 0 {
		t.Fatal("Hello with no ALPN returned no extensions")
	}
}
