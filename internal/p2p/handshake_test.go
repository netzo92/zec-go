package p2p

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/metehanozten/zec-go/internal/wire"
)

func TestOutboundHandshake(t *testing.T) {
	client, server := newMemoryConnPair()
	defer client.Close()
	defer server.Close()

	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	errc := make(chan error, 1)
	go func() {
		msg, err := wire.ReadMessage(server, magic)
		if err != nil {
			errc <- err
			return
		}
		if msg.Command != "version" {
			errc <- errUnexpectedCommand(msg.Command)
			return
		}

		payload, err := wire.MarshalVersion(wire.Version{
			Version:   wire.ProtocolVersion,
			Services:  wire.NodeNetwork,
			Nonce:     99,
			UserAgent: "/test-peer:0.0.0/",
			Relay:     true,
		})
		if err != nil {
			errc <- err
			return
		}

		verackc := make(chan error, 1)
		go func() {
			msg, err = wire.ReadMessage(server, magic)
			if err != nil {
				verackc <- err
				return
			}
			if msg.Command != "verack" {
				verackc <- errUnexpectedCommand(msg.Command)
				return
			}
			verackc <- nil
		}()

		if err := wire.WriteMessage(server, wire.Message{Magic: magic, Command: "version", Payload: payload}); err != nil {
			errc <- err
			return
		}
		if err := <-verackc; err != nil {
			errc <- err
			return
		}
		errc <- wire.WriteMessage(server, wire.Message{Magic: magic, Command: "verack"})
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	conn, err := OutboundHandshake(ctx, client, "127.0.0.1:8233", HandshakeConfig{
		Magic: magic,
		Nonce: 42,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("OutboundHandshake() error = %v", err)
	}
	if conn.NegotiatedVersion != wire.ProtocolVersion {
		t.Fatalf("NegotiatedVersion = %d, want %d", conn.NegotiatedVersion, wire.ProtocolVersion)
	}

	if err := <-errc; err != nil {
		t.Fatalf("server error = %v", err)
	}
}

func TestOutboundHandshakeRejectsSelfConnection(t *testing.T) {
	client, server := newMemoryConnPair()
	defer client.Close()
	defer server.Close()

	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	go func() {
		_, _ = wire.ReadMessage(server, magic)
		payload, _ := wire.MarshalVersion(wire.Version{
			Version:   wire.ProtocolVersion,
			Services:  wire.NodeNetwork,
			Nonce:     42,
			UserAgent: "/test-peer:0.0.0/",
			Relay:     true,
		})
		_ = wire.WriteMessage(server, wire.Message{Magic: magic, Command: "version", Payload: payload})
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	_, err := OutboundHandshake(ctx, client, "127.0.0.1:8233", HandshakeConfig{
		Magic: magic,
		Nonce: 42,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("OutboundHandshake() should reject self connection")
	}
}

func errUnexpectedCommand(command string) error {
	return &unexpectedCommandError{command: command}
}

type unexpectedCommandError struct {
	command string
}

func (e *unexpectedCommandError) Error() string {
	return "unexpected command " + e.command
}

func newMemoryConnPair() (*memoryConn, *memoryConn) {
	aToB := make(chan []byte, 16)
	bToA := make(chan []byte, 16)
	return &memoryConn{incoming: bToA, outgoing: aToB}, &memoryConn{incoming: aToB, outgoing: bToA}
}

type memoryConn struct {
	incoming chan []byte
	outgoing chan []byte

	mu     sync.Mutex
	buffer bytes.Buffer
	closed bool
}

func (c *memoryConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	if c.buffer.Len() > 0 {
		n, err := c.buffer.Read(p)
		c.mu.Unlock()
		return n, err
	}
	c.mu.Unlock()

	chunk, ok := <-c.incoming
	if !ok {
		return 0, io.EOF
	}

	c.mu.Lock()
	c.buffer.Write(chunk)
	n, err := c.buffer.Read(p)
	c.mu.Unlock()
	return n, err
}

func (c *memoryConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return 0, net.ErrClosed
	}

	chunk := make([]byte, len(p))
	copy(chunk, p)
	c.outgoing <- chunk
	return len(p), nil
}

func (c *memoryConn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	close(c.outgoing)
	return nil
}

func (c *memoryConn) LocalAddr() net.Addr {
	return memoryAddr("local")
}

func (c *memoryConn) RemoteAddr() net.Addr {
	return memoryAddr("remote")
}

func (c *memoryConn) SetDeadline(time.Time) error {
	return nil
}

func (c *memoryConn) SetReadDeadline(time.Time) error {
	return nil
}

func (c *memoryConn) SetWriteDeadline(time.Time) error {
	return nil
}

type memoryAddr string

func (a memoryAddr) Network() string {
	return "memory"
}

func (a memoryAddr) String() string {
	return string(a)
}
