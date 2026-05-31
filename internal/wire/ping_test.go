package wire

import "testing"

func TestNonceRoundTrip(t *testing.T) {
	const want uint64 = 0x0102030405060708

	payload := MarshalNonce(want)
	got, err := UnmarshalNonce(payload)
	if err != nil {
		t.Fatalf("UnmarshalNonce() error = %v", err)
	}
	if got != want {
		t.Fatalf("nonce = %x, want %x", got, want)
	}
}

func TestUnmarshalNonceRejectsWrongLength(t *testing.T) {
	if _, err := UnmarshalNonce([]byte{1, 2, 3}); err == nil {
		t.Fatal("UnmarshalNonce() should reject wrong payload length")
	}
}
