package wire

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestAddrRoundTrip(t *testing.T) {
	want := []AddressEntry{
		{
			Time: time.Unix(1234, 0).UTC(),
			Addr: NetAddress{
				Services: NodeNetwork,
				IP:       net.ParseIP("127.0.0.1"),
				Port:     8233,
			},
		},
		{
			Time: time.Unix(5678, 0).UTC(),
			Addr: NetAddress{
				Services: NodeNetwork,
				IP:       net.ParseIP("2001:db8::1"),
				Port:     18233,
			},
		},
	}

	payload, err := MarshalAddr(want)
	if err != nil {
		t.Fatalf("MarshalAddr() error = %v", err)
	}
	got, err := UnmarshalAddr(payload)
	if err != nil {
		t.Fatalf("UnmarshalAddr() error = %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("len(got) = %d, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i].Time != want[i].Time {
			t.Fatalf("entry %d time = %v, want %v", i, got[i].Time, want[i].Time)
		}
		if got[i].Addr.Port != want[i].Addr.Port || !got[i].Addr.IP.Equal(want[i].Addr.IP) {
			t.Fatalf("entry %d addr = %+v, want %+v", i, got[i].Addr, want[i].Addr)
		}
	}
}

func TestMarshalAddrRejectsTooManyEntries(t *testing.T) {
	entries := make([]AddressEntry, MaxAddrEntries+1)
	if _, err := MarshalAddr(entries); err == nil {
		t.Fatal("MarshalAddr() should reject too many entries")
	}
}

func TestUnmarshalAddrRejectsTooManyEntries(t *testing.T) {
	var payload bytes.Buffer
	writeCompactSize(&payload, MaxAddrEntries+1)

	if _, err := UnmarshalAddr(payload.Bytes()); err == nil {
		t.Fatal("UnmarshalAddr() should reject too many entries")
	}
}

func TestUnmarshalAddrRejectsTrailingBytes(t *testing.T) {
	payload, err := MarshalAddr(nil)
	if err != nil {
		t.Fatalf("MarshalAddr() error = %v", err)
	}
	payload = append(payload, 1)

	if _, err := UnmarshalAddr(payload); err == nil {
		t.Fatal("UnmarshalAddr() should reject trailing bytes")
	}
}

func TestAddrV2RoundTrip(t *testing.T) {
	ipv4, err := AddrV2FromNetAddress(time.Unix(1234, 0).UTC(), NetAddress{
		Services: NodeNetwork,
		IP:       net.ParseIP("127.0.0.1"),
		Port:     8233,
	})
	if err != nil {
		t.Fatalf("AddrV2FromNetAddress() error = %v", err)
	}
	ipv6, err := AddrV2FromNetAddress(time.Unix(5678, 0).UTC(), NetAddress{
		Services: NodeNetwork,
		IP:       net.ParseIP("2001:db8::1"),
		Port:     18233,
	})
	if err != nil {
		t.Fatalf("AddrV2FromNetAddress() error = %v", err)
	}

	payload, err := MarshalAddrV2([]AddressV2Entry{ipv4, ipv6})
	if err != nil {
		t.Fatalf("MarshalAddrV2() error = %v", err)
	}
	got, err := UnmarshalAddrV2(payload)
	if err != nil {
		t.Fatalf("UnmarshalAddrV2() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}

	addr, ok := NetAddressFromAddrV2(got[0])
	if !ok {
		t.Fatal("NetAddressFromAddrV2() ok = false for IPv4")
	}
	if !addr.IP.Equal(net.ParseIP("127.0.0.1")) || addr.Port != 8233 {
		t.Fatalf("addr = %+v", addr)
	}

	addr, ok = NetAddressFromAddrV2(got[1])
	if !ok {
		t.Fatal("NetAddressFromAddrV2() ok = false for IPv6")
	}
	if !addr.IP.Equal(net.ParseIP("2001:db8::1")) || addr.Port != 18233 {
		t.Fatalf("addr = %+v", addr)
	}
}

func TestAddrV2AllowsUnsupportedButValidOverlayAddress(t *testing.T) {
	entry := AddressV2Entry{
		Time:      time.Unix(1234, 0).UTC(),
		Services:  NodeNetwork,
		NetworkID: AddrV2NetworkTorV3,
		Address:   make([]byte, 32),
		Port:      0,
	}

	payload, err := MarshalAddrV2([]AddressV2Entry{entry})
	if err != nil {
		t.Fatalf("MarshalAddrV2() error = %v", err)
	}
	got, err := UnmarshalAddrV2(payload)
	if err != nil {
		t.Fatalf("UnmarshalAddrV2() error = %v", err)
	}
	if _, ok := NetAddressFromAddrV2(got[0]); ok {
		t.Fatal("NetAddressFromAddrV2() should not convert Tor v3 yet")
	}
}

func TestUnmarshalAddrV2RejectsTooManyEntries(t *testing.T) {
	var payload bytes.Buffer
	writeCompactSize(&payload, MaxAddrEntries+1)

	if _, err := UnmarshalAddrV2(payload.Bytes()); err == nil {
		t.Fatal("UnmarshalAddrV2() should reject too many entries")
	}
}

func TestUnmarshalAddrV2RejectsOversizedAddress(t *testing.T) {
	var payload bytes.Buffer
	writeCompactSize(&payload, 1)
	writeLE(&payload, uint32(1234))
	writeCompactSize(&payload, NodeNetwork)
	payload.WriteByte(AddrV2NetworkTorV3)
	writeCompactSize(&payload, MaxAddrV2Bytes+1)

	if _, err := UnmarshalAddrV2(payload.Bytes()); err == nil {
		t.Fatal("UnmarshalAddrV2() should reject oversized address")
	}
}

func TestUnmarshalAddrV2RejectsWrongNetworkLength(t *testing.T) {
	entry := AddressV2Entry{
		Time:      time.Unix(1234, 0).UTC(),
		Services:  NodeNetwork,
		NetworkID: AddrV2NetworkIPv4,
		Address:   []byte{127, 0, 0},
		Port:      8233,
	}
	if _, err := MarshalAddrV2([]AddressV2Entry{entry}); err == nil {
		t.Fatal("MarshalAddrV2() should reject malformed IPv4")
	}
}
