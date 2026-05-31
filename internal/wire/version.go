package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

const (
	InitProtocolVersion       int32  = 209
	MinPeerProtocolVersion    int32  = 170002
	MinTestnetProtocolVersion int32  = 170040
	ProtocolVersion           int32  = 170140
	NodeNetwork               uint64 = 1 << 0
	MaxUserAgentBytes                = 256
)

type NetAddress struct {
	Services uint64
	IP       net.IP
	Port     uint16
}

type Version struct {
	Version     int32
	Services    uint64
	Timestamp   time.Time
	AddrRecv    NetAddress
	AddrFrom    NetAddress
	Nonce       uint64
	UserAgent   string
	StartHeight int32
	Relay       bool
}

func MarshalVersion(v Version) ([]byte, error) {
	if v.Version == 0 {
		v.Version = ProtocolVersion
	}
	if v.Timestamp.IsZero() {
		v.Timestamp = time.Now().UTC()
	}
	userAgent := []byte(v.UserAgent)
	if len(userAgent) > MaxUserAgentBytes {
		return nil, fmt.Errorf("user agent exceeds %d bytes", MaxUserAgentBytes)
	}

	var buf bytes.Buffer
	writeLE(&buf, v.Version)
	writeLE(&buf, v.Services)
	writeLE(&buf, v.Timestamp.Unix())
	writeNetAddress(&buf, v.AddrRecv)
	writeNetAddress(&buf, v.AddrFrom)
	writeLE(&buf, v.Nonce)
	writeCompactSize(&buf, uint64(len(userAgent)))
	buf.Write(userAgent)
	writeLE(&buf, v.StartHeight)
	if v.Relay {
		buf.WriteByte(1)
	} else {
		buf.WriteByte(0)
	}
	return buf.Bytes(), nil
}

func UnmarshalVersion(payload []byte) (Version, error) {
	r := bytes.NewReader(payload)
	var v Version

	if err := readLE(r, &v.Version); err != nil {
		return Version{}, err
	}
	if err := readLE(r, &v.Services); err != nil {
		return Version{}, err
	}
	var timestamp int64
	if err := readLE(r, &timestamp); err != nil {
		return Version{}, err
	}
	v.Timestamp = time.Unix(timestamp, 0).UTC()

	addrRecv, err := readNetAddress(r)
	if err != nil {
		return Version{}, err
	}
	v.AddrRecv = addrRecv

	addrFrom, err := readNetAddress(r)
	if err != nil {
		return Version{}, err
	}
	v.AddrFrom = addrFrom

	if err := readLE(r, &v.Nonce); err != nil {
		return Version{}, err
	}
	userAgentLen, err := readCompactSize(r)
	if err != nil {
		return Version{}, err
	}
	if userAgentLen > MaxUserAgentBytes {
		return Version{}, fmt.Errorf("user agent exceeds %d bytes", MaxUserAgentBytes)
	}
	userAgent := make([]byte, userAgentLen)
	if _, err := io.ReadFull(r, userAgent); err != nil {
		return Version{}, err
	}
	v.UserAgent = string(userAgent)

	if err := readLE(r, &v.StartHeight); err != nil {
		return Version{}, err
	}
	if r.Len() == 0 {
		v.Relay = true
		return v, nil
	}
	relay, err := r.ReadByte()
	if err != nil {
		return Version{}, err
	}
	switch relay {
	case 0:
		v.Relay = false
	case 1:
		v.Relay = true
	default:
		return Version{}, fmt.Errorf("invalid relay value %d", relay)
	}
	if r.Len() != 0 {
		return Version{}, errors.New("trailing version payload bytes")
	}
	return v, nil
}

func NetAddressFromHostPort(address string, services uint64) (NetAddress, error) {
	host, portString, err := net.SplitHostPort(address)
	if err != nil {
		return NetAddress{}, err
	}
	port, err := strconv.ParseUint(portString, 10, 16)
	if err != nil {
		return NetAddress{}, err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		ip = net.IPv6zero
	}
	return NetAddress{
		Services: services,
		IP:       ip,
		Port:     uint16(port),
	}, nil
}

func writeNetAddress(w io.Writer, addr NetAddress) {
	writeLE(w, addr.Services)
	ip := addr.IP.To16()
	if ip == nil {
		ip = net.IPv6zero
	}
	w.Write(ip)
	var port [2]byte
	binary.BigEndian.PutUint16(port[:], addr.Port)
	w.Write(port[:])
}

func readNetAddress(r io.Reader) (NetAddress, error) {
	var addr NetAddress
	if err := readLE(r, &addr.Services); err != nil {
		return NetAddress{}, err
	}
	ip := make([]byte, net.IPv6len)
	if _, err := io.ReadFull(r, ip); err != nil {
		return NetAddress{}, err
	}
	var port [2]byte
	if _, err := io.ReadFull(r, port[:]); err != nil {
		return NetAddress{}, err
	}
	addr.IP = net.IP(ip)
	addr.Port = binary.BigEndian.Uint16(port[:])
	return addr, nil
}

func writeCompactSize(w io.Writer, value uint64) {
	switch {
	case value < 253:
		w.Write([]byte{byte(value)})
	case value <= 0xffff:
		w.Write([]byte{0xfd})
		writeLE(w, uint16(value))
	case value <= 0xffffffff:
		w.Write([]byte{0xfe})
		writeLE(w, uint32(value))
	default:
		w.Write([]byte{0xff})
		writeLE(w, value)
	}
}

func readCompactSize(r io.Reader) (uint64, error) {
	var prefix [1]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return 0, err
	}
	switch prefix[0] {
	case 0xfd:
		var value uint16
		if err := readLE(r, &value); err != nil {
			return 0, err
		}
		if value < 253 {
			return 0, errors.New("non-canonical compact size")
		}
		return uint64(value), nil
	case 0xfe:
		var value uint32
		if err := readLE(r, &value); err != nil {
			return 0, err
		}
		if value <= 0xffff {
			return 0, errors.New("non-canonical compact size")
		}
		return uint64(value), nil
	case 0xff:
		var value uint64
		if err := readLE(r, &value); err != nil {
			return 0, err
		}
		if value <= 0xffffffff {
			return 0, errors.New("non-canonical compact size")
		}
		return value, nil
	default:
		return uint64(prefix[0]), nil
	}
}

func writeLE(w io.Writer, value any) {
	_ = binary.Write(w, binary.LittleEndian, value)
}

func readLE(r io.Reader, value any) error {
	return binary.Read(r, binary.LittleEndian, value)
}
