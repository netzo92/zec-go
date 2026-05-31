package wire

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestVersionRoundTrip(t *testing.T) {
	want := Version{
		Version:   ProtocolVersion,
		Services:  NodeNetwork,
		Timestamp: time.Unix(1234, 0).UTC(),
		AddrRecv: NetAddress{
			Services: NodeNetwork,
			IP:       net.ParseIP("127.0.0.1"),
			Port:     8233,
		},
		AddrFrom: NetAddress{
			Services: NodeNetwork,
			IP:       net.ParseIP("::1"),
			Port:     8233,
		},
		Nonce:       42,
		UserAgent:   "/zec-go:0.1.0/",
		StartHeight: 100,
		Relay:       true,
	}

	payload, err := MarshalVersion(want)
	if err != nil {
		t.Fatalf("MarshalVersion() error = %v", err)
	}
	got, err := UnmarshalVersion(payload)
	if err != nil {
		t.Fatalf("UnmarshalVersion() error = %v", err)
	}

	if got.Version != want.Version || got.Services != want.Services || got.Nonce != want.Nonce {
		t.Fatalf("version fields = %+v, want %+v", got, want)
	}
	if got.UserAgent != want.UserAgent {
		t.Fatalf("UserAgent = %q, want %q", got.UserAgent, want.UserAgent)
	}
	if got.AddrRecv.Port != want.AddrRecv.Port || !got.AddrRecv.IP.Equal(want.AddrRecv.IP) {
		t.Fatalf("AddrRecv = %+v, want %+v", got.AddrRecv, want.AddrRecv)
	}
	if !got.Relay {
		t.Fatal("Relay = false, want true")
	}
}

func TestVersionDefaultsRelayToTrueWhenMissing(t *testing.T) {
	payload, err := MarshalVersion(Version{UserAgent: "/zec-go:test/"})
	if err != nil {
		t.Fatalf("MarshalVersion() error = %v", err)
	}
	payload = payload[:len(payload)-1]

	got, err := UnmarshalVersion(payload)
	if err != nil {
		t.Fatalf("UnmarshalVersion() error = %v", err)
	}
	if !got.Relay {
		t.Fatal("Relay = false, want true")
	}
}

func TestCompactSizeRejectsNonCanonicalEncoding(t *testing.T) {
	_, err := readCompactSize(bytes.NewReader([]byte{0xfd, 1, 0}))
	if err == nil {
		t.Fatal("readCompactSize() should reject non-canonical encoding")
	}
}

func TestNetAddressFromHostPort(t *testing.T) {
	addr, err := NetAddressFromHostPort("127.0.0.1:8233", NodeNetwork)
	if err != nil {
		t.Fatalf("NetAddressFromHostPort() error = %v", err)
	}
	if addr.Port != 8233 || !addr.IP.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("addr = %+v", addr)
	}
}
