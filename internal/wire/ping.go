package wire

import (
	"encoding/binary"
	"errors"
)

const NoncePayloadSize = 8

func MarshalNonce(nonce uint64) []byte {
	var payload [NoncePayloadSize]byte
	binary.LittleEndian.PutUint64(payload[:], nonce)
	return payload[:]
}

func UnmarshalNonce(payload []byte) (uint64, error) {
	if len(payload) != NoncePayloadSize {
		return 0, errors.New("nonce payload must be 8 bytes")
	}
	return binary.LittleEndian.Uint64(payload), nil
}
