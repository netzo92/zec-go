package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	CommandSize       = 12
	HeaderSize        = 24
	MaxPayloadSize    = 2 * 1024 * 1024
	ChecksumSize      = 4
	minPrintableASCII = 0x20
	maxPrintableASCII = 0x7e
)

var (
	ErrBadMagic      = errors.New("bad network magic")
	ErrBadChecksum   = errors.New("bad payload checksum")
	ErrPayloadTooBig = errors.New("payload too large")
)

type Message struct {
	Magic   [4]byte
	Command string
	Payload []byte
}

func WriteMessage(w io.Writer, msg Message) error {
	if err := validateCommand(msg.Command); err != nil {
		return err
	}
	if len(msg.Payload) > MaxPayloadSize {
		return ErrPayloadTooBig
	}

	var header [HeaderSize]byte
	copy(header[0:4], msg.Magic[:])
	copy(header[4:16], msg.Command)
	binary.LittleEndian.PutUint32(header[16:20], uint32(len(msg.Payload)))
	sum := checksum(msg.Payload)
	copy(header[20:24], sum[:])

	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	_, err := w.Write(msg.Payload)
	return err
}

func ReadMessage(r io.Reader, expectedMagic [4]byte) (Message, error) {
	var header [HeaderSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return Message{}, err
	}

	var magic [4]byte
	copy(magic[:], header[0:4])
	if magic != expectedMagic {
		return Message{}, ErrBadMagic
	}

	command, err := parseCommand(header[4:16])
	if err != nil {
		return Message{}, err
	}

	length := binary.LittleEndian.Uint32(header[16:20])
	if length > MaxPayloadSize {
		return Message{}, ErrPayloadTooBig
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return Message{}, err
	}
	var want [ChecksumSize]byte
	copy(want[:], header[20:24])
	if got := checksum(payload); got != want {
		return Message{}, ErrBadChecksum
	}

	return Message{
		Magic:   magic,
		Command: command,
		Payload: payload,
	}, nil
}

func validateCommand(command string) error {
	if command == "" {
		return errors.New("command cannot be empty")
	}
	if len(command) > CommandSize {
		return fmt.Errorf("command %q exceeds %d bytes", command, CommandSize)
	}
	for i := 0; i < len(command); i++ {
		if command[i] < minPrintableASCII || command[i] > maxPrintableASCII {
			return fmt.Errorf("command %q contains non-printable byte", command)
		}
	}
	return nil
}

func parseCommand(raw []byte) (string, error) {
	end := len(raw)
	for i, b := range raw {
		if b == 0x00 {
			end = i
			break
		}
		if b < minPrintableASCII || b > maxPrintableASCII {
			return "", fmt.Errorf("command contains non-printable byte 0x%x", b)
		}
	}
	for _, b := range raw[end:] {
		if b != 0x00 {
			return "", errors.New("command has non-null byte after terminator")
		}
	}
	if end == 0 {
		return "", errors.New("command cannot be empty")
	}
	return string(raw[:end]), nil
}

func checksum(payload []byte) [ChecksumSize]byte {
	first := sha256.Sum256(payload)
	second := sha256.Sum256(first[:])
	var result [ChecksumSize]byte
	copy(result[:], second[:ChecksumSize])
	return result
}
