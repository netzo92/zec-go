package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	MaxAddrEntries     = 1000
	MaxAddrV2Bytes     = 512
	AddrV2NetworkIPv4  = 0x01
	AddrV2NetworkIPv6  = 0x02
	AddrV2NetworkTorV3 = 0x04
	AddrV2NetworkI2P   = 0x05
	AddrV2NetworkCJDNS = 0x06
)

type AddressEntry struct {
	Time time.Time
	Addr NetAddress
}

type AddressV2Entry struct {
	Time      time.Time
	Services  uint64
	NetworkID uint8
	Address   []byte
	Port      uint16
}

func MarshalAddr(entries []AddressEntry) ([]byte, error) {
	if len(entries) > MaxAddrEntries {
		return nil, fmt.Errorf("addr entries exceed %d", MaxAddrEntries)
	}

	var buf bytes.Buffer
	writeCompactSize(&buf, uint64(len(entries)))
	for _, entry := range entries {
		seen := entry.Time
		if seen.IsZero() {
			seen = time.Now().UTC()
		}
		writeLE(&buf, uint32(seen.Unix()))
		writeNetAddress(&buf, entry.Addr)
	}
	return buf.Bytes(), nil
}

func UnmarshalAddr(payload []byte) ([]AddressEntry, error) {
	r := bytes.NewReader(payload)
	count, err := readCompactSize(r)
	if err != nil {
		return nil, err
	}
	if count > MaxAddrEntries {
		return nil, fmt.Errorf("addr entries exceed %d", MaxAddrEntries)
	}

	entries := make([]AddressEntry, 0, count)
	for i := uint64(0); i < count; i++ {
		var unixTime uint32
		if err := readLE(r, &unixTime); err != nil {
			return nil, err
		}
		addr, err := readNetAddress(r)
		if err != nil {
			return nil, err
		}
		entries = append(entries, AddressEntry{
			Time: time.Unix(int64(unixTime), 0).UTC(),
			Addr: addr,
		})
	}
	if r.Len() != 0 {
		return nil, errors.New("trailing addr payload bytes")
	}
	return entries, nil
}

func MarshalGetAddr() []byte {
	return nil
}

func MarshalAddrV2(entries []AddressV2Entry) ([]byte, error) {
	if len(entries) > MaxAddrEntries {
		return nil, fmt.Errorf("addrv2 entries exceed %d", MaxAddrEntries)
	}

	var buf bytes.Buffer
	writeCompactSize(&buf, uint64(len(entries)))
	for _, entry := range entries {
		if len(entry.Address) > MaxAddrV2Bytes {
			return nil, fmt.Errorf("addrv2 address exceeds %d bytes", MaxAddrV2Bytes)
		}
		if err := validateAddrV2Address(entry.NetworkID, entry.Address); err != nil {
			return nil, err
		}

		seen := entry.Time
		if seen.IsZero() {
			seen = time.Now().UTC()
		}
		writeLE(&buf, uint32(seen.Unix()))
		writeCompactSize(&buf, entry.Services)
		buf.WriteByte(entry.NetworkID)
		writeCompactSize(&buf, uint64(len(entry.Address)))
		buf.Write(entry.Address)
		writeBEUint16(&buf, entry.Port)
	}
	return buf.Bytes(), nil
}

func UnmarshalAddrV2(payload []byte) ([]AddressV2Entry, error) {
	r := bytes.NewReader(payload)
	count, err := readCompactSize(r)
	if err != nil {
		return nil, err
	}
	if count > MaxAddrEntries {
		return nil, fmt.Errorf("addrv2 entries exceed %d", MaxAddrEntries)
	}

	entries := make([]AddressV2Entry, 0, count)
	for i := uint64(0); i < count; i++ {
		var unixTime uint32
		if err := readLE(r, &unixTime); err != nil {
			return nil, err
		}
		services, err := readCompactSize(r)
		if err != nil {
			return nil, err
		}
		networkID, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		addressSize, err := readCompactSize(r)
		if err != nil {
			return nil, err
		}
		if addressSize > MaxAddrV2Bytes {
			return nil, fmt.Errorf("addrv2 address exceeds %d bytes", MaxAddrV2Bytes)
		}
		address := make([]byte, addressSize)
		if _, err := io.ReadFull(r, address); err != nil {
			return nil, err
		}
		if err := validateAddrV2Address(networkID, address); err != nil {
			return nil, err
		}
		var port [2]byte
		if _, err := io.ReadFull(r, port[:]); err != nil {
			return nil, err
		}

		entries = append(entries, AddressV2Entry{
			Time:      time.Unix(int64(unixTime), 0).UTC(),
			Services:  services,
			NetworkID: networkID,
			Address:   address,
			Port:      binary.BigEndian.Uint16(port[:]),
		})
	}
	if r.Len() != 0 {
		return nil, errors.New("trailing addrv2 payload bytes")
	}
	return entries, nil
}

func AddrV2FromNetAddress(seen time.Time, addr NetAddress) (AddressV2Entry, error) {
	ip4 := addr.IP.To4()
	if ip4 != nil {
		return AddressV2Entry{
			Time:      seen,
			Services:  addr.Services,
			NetworkID: AddrV2NetworkIPv4,
			Address:   append([]byte(nil), ip4...),
			Port:      addr.Port,
		}, nil
	}

	ip16 := addr.IP.To16()
	if ip16 == nil {
		return AddressV2Entry{}, errors.New("address is not an IP address")
	}
	return AddressV2Entry{
		Time:      seen,
		Services:  addr.Services,
		NetworkID: AddrV2NetworkIPv6,
		Address:   append([]byte(nil), ip16...),
		Port:      addr.Port,
	}, nil
}

func NetAddressFromAddrV2(entry AddressV2Entry) (NetAddress, bool) {
	switch entry.NetworkID {
	case AddrV2NetworkIPv4:
		if len(entry.Address) != net.IPv4len {
			return NetAddress{}, false
		}
		return NetAddress{
			Services: entry.Services,
			IP:       net.IPv4(entry.Address[0], entry.Address[1], entry.Address[2], entry.Address[3]),
			Port:     entry.Port,
		}, true
	case AddrV2NetworkIPv6:
		if len(entry.Address) != net.IPv6len {
			return NetAddress{}, false
		}
		return NetAddress{
			Services: entry.Services,
			IP:       net.IP(append([]byte(nil), entry.Address...)),
			Port:     entry.Port,
		}, true
	default:
		return NetAddress{}, false
	}
}

func validateAddrV2Address(networkID uint8, address []byte) error {
	switch networkID {
	case AddrV2NetworkIPv4:
		if len(address) != net.IPv4len {
			return fmt.Errorf("addrv2 ipv4 address must be %d bytes", net.IPv4len)
		}
	case AddrV2NetworkIPv6, AddrV2NetworkCJDNS:
		if len(address) != net.IPv6len {
			return fmt.Errorf("addrv2 network %d address must be %d bytes", networkID, net.IPv6len)
		}
	case AddrV2NetworkTorV3, AddrV2NetworkI2P:
		if len(address) != 32 {
			return fmt.Errorf("addrv2 network %d address must be 32 bytes", networkID)
		}
	case 0x03:
		return errors.New("addrv2 tor v2 network id is reserved")
	default:
		return fmt.Errorf("addrv2 network id %d is not recognized", networkID)
	}
	return nil
}

func writeBEUint16(w io.Writer, value uint16) {
	var raw [2]byte
	binary.BigEndian.PutUint16(raw[:], value)
	w.Write(raw[:])
}
