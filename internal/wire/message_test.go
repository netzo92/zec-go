package wire

import (
	"bytes"
	"errors"
	"testing"
)

func TestMessageRoundTrip(t *testing.T) {
	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	var buf bytes.Buffer

	err := WriteMessage(&buf, Message{
		Magic:   magic,
		Command: "version",
		Payload: []byte{1, 2, 3, 4},
	})
	if err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	msg, err := ReadMessage(&buf, magic)
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if msg.Command != "version" {
		t.Fatalf("Command = %q, want version", msg.Command)
	}
	if !bytes.Equal(msg.Payload, []byte{1, 2, 3, 4}) {
		t.Fatalf("Payload = %v", msg.Payload)
	}
}

func TestReadMessageRejectsBadMagic(t *testing.T) {
	var buf bytes.Buffer
	goodMagic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	badMagic := [4]byte{0xfa, 0x1a, 0xf9, 0xbf}

	if err := WriteMessage(&buf, Message{Magic: badMagic, Command: "ping"}); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}
	if _, err := ReadMessage(&buf, goodMagic); !errors.Is(err, ErrBadMagic) {
		t.Fatalf("ReadMessage() error = %v, want ErrBadMagic", err)
	}
}

func TestReadMessageRejectsBadChecksum(t *testing.T) {
	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	var buf bytes.Buffer

	if err := WriteMessage(&buf, Message{Magic: magic, Command: "ping", Payload: []byte{1}}); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}
	raw := buf.Bytes()
	raw[len(raw)-1] = 2

	if _, err := ReadMessage(bytes.NewReader(raw), magic); !errors.Is(err, ErrBadChecksum) {
		t.Fatalf("ReadMessage() error = %v, want ErrBadChecksum", err)
	}
}

func TestWriteMessageRejectsLongCommand(t *testing.T) {
	var buf bytes.Buffer
	err := WriteMessage(&buf, Message{
		Magic:   [4]byte{0x24, 0xe9, 0x27, 0x64},
		Command: "this-command-is-too-long",
	})
	if err == nil {
		t.Fatal("WriteMessage() should reject long command")
	}
}
