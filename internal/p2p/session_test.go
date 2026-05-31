package p2p

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/metehanozten/zec-go/internal/wire"
)

func TestSessionRepliesToPing(t *testing.T) {
	client, server := newMemoryConnPair()
	defer server.Close()

	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	conn := &Connection{
		Address:           "127.0.0.1:8233",
		RemoteVersion:     wire.Version{Version: wire.ProtocolVersion},
		NegotiatedVersion: wire.ProtocolVersion,
		conn:              client,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errc := make(chan error, 1)
	go func() {
		errc <- conn.Run(ctx, SessionConfig{
			Magic:        magic,
			PingInterval: -1,
		}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()

	const nonce uint64 = 12345
	if err := wire.WriteMessage(server, wire.Message{
		Magic:   magic,
		Command: "ping",
		Payload: wire.MarshalNonce(nonce),
	}); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	msg, err := wire.ReadMessage(server, magic)
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if msg.Command != "pong" {
		t.Fatalf("Command = %q, want pong", msg.Command)
	}
	got, err := wire.UnmarshalNonce(msg.Payload)
	if err != nil {
		t.Fatalf("UnmarshalNonce() error = %v", err)
	}
	if got != nonce {
		t.Fatalf("nonce = %d, want %d", got, nonce)
	}

	cancel()
	server.Close()
	if err := <-errc; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestSessionRejectsVersionAfterHandshake(t *testing.T) {
	client, server := newMemoryConnPair()
	defer server.Close()

	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	conn := &Connection{
		Address:           "127.0.0.1:8233",
		RemoteVersion:     wire.Version{Version: wire.ProtocolVersion},
		NegotiatedVersion: wire.ProtocolVersion,
		conn:              client,
	}

	errc := make(chan error, 1)
	go func() {
		errc <- conn.Run(context.Background(), SessionConfig{
			Magic:        magic,
			PingInterval: -1,
		}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()

	if err := wire.WriteMessage(server, wire.Message{Magic: magic, Command: "version"}); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("Run() should reject version after handshake")
		}
	case <-time.After(time.Second):
		t.Fatal("Run() did not stop after unexpected version")
	}
}

func TestSessionSendsGetAddrWhenRequested(t *testing.T) {
	client, server := newMemoryConnPair()
	defer server.Close()

	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	conn := &Connection{
		Address:           "127.0.0.1:8233",
		RemoteVersion:     wire.Version{Version: wire.ProtocolVersion},
		NegotiatedVersion: wire.ProtocolVersion,
		conn:              client,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errc := make(chan error, 1)
	go func() {
		errc <- conn.Run(ctx, SessionConfig{
			Magic:            magic,
			PingInterval:     -1,
			RequestAddresses: true,
		}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()

	msg, err := wire.ReadMessage(server, magic)
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if msg.Command != "getaddr" {
		t.Fatalf("Command = %q, want getaddr", msg.Command)
	}
	if len(msg.Payload) != 0 {
		t.Fatalf("len(Payload) = %d, want 0", len(msg.Payload))
	}

	cancel()
	server.Close()
	if err := <-errc; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestSessionHandlesAddr(t *testing.T) {
	client, server := newMemoryConnPair()
	defer server.Close()

	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	conn := &Connection{
		Address:           "127.0.0.1:8233",
		RemoteVersion:     wire.Version{Version: wire.ProtocolVersion},
		NegotiatedVersion: wire.ProtocolVersion,
		conn:              client,
	}

	learned := make(chan []Peer, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errc := make(chan error, 1)
	go func() {
		errc <- conn.Run(ctx, SessionConfig{
			Magic:        magic,
			PingInterval: -1,
			OnAddr: func(peers []Peer) {
				learned <- peers
			},
		}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()

	payload, err := wire.MarshalAddr([]wire.AddressEntry{
		{
			Time: time.Unix(1234, 0).UTC(),
			Addr: wire.NetAddress{
				Services: wire.NodeNetwork,
				IP:       net.ParseIP("127.0.0.2"),
				Port:     8233,
			},
		},
	})
	if err != nil {
		t.Fatalf("MarshalAddr() error = %v", err)
	}
	if err := wire.WriteMessage(server, wire.Message{Magic: magic, Command: "addr", Payload: payload}); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	select {
	case peers := <-learned:
		if len(peers) != 1 {
			t.Fatalf("len(peers) = %d, want 1", len(peers))
		}
		if peers[0].Address != "127.0.0.2:8233" {
			t.Fatalf("Address = %q, want 127.0.0.2:8233", peers[0].Address)
		}
		if peers[0].Source != SourceAddr {
			t.Fatalf("Source = %q, want %q", peers[0].Source, SourceAddr)
		}
	case <-time.After(time.Second):
		t.Fatal("session did not report addr peers")
	}

	cancel()
	server.Close()
	if err := <-errc; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestSessionHandlesAddrV2(t *testing.T) {
	client, server := newMemoryConnPair()
	defer server.Close()

	magic := [4]byte{0x24, 0xe9, 0x27, 0x64}
	conn := &Connection{
		Address:           "127.0.0.1:8233",
		RemoteVersion:     wire.Version{Version: wire.ProtocolVersion},
		NegotiatedVersion: wire.ProtocolVersion,
		conn:              client,
	}

	learned := make(chan []Peer, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errc := make(chan error, 1)
	go func() {
		errc <- conn.Run(ctx, SessionConfig{
			Magic:        magic,
			PingInterval: -1,
			OnAddr: func(peers []Peer) {
				learned <- peers
			},
		}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()

	entry, err := wire.AddrV2FromNetAddress(time.Unix(1234, 0).UTC(), wire.NetAddress{
		Services: wire.NodeNetwork,
		IP:       net.ParseIP("127.0.0.3"),
		Port:     8233,
	})
	if err != nil {
		t.Fatalf("AddrV2FromNetAddress() error = %v", err)
	}
	payload, err := wire.MarshalAddrV2([]wire.AddressV2Entry{
		entry,
		{
			Time:      time.Unix(1234, 0).UTC(),
			Services:  wire.NodeNetwork,
			NetworkID: wire.AddrV2NetworkTorV3,
			Address:   make([]byte, 32),
		},
	})
	if err != nil {
		t.Fatalf("MarshalAddrV2() error = %v", err)
	}
	if err := wire.WriteMessage(server, wire.Message{Magic: magic, Command: "addrv2", Payload: payload}); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	select {
	case peers := <-learned:
		if len(peers) != 1 {
			t.Fatalf("len(peers) = %d, want 1", len(peers))
		}
		if peers[0].Address != "127.0.0.3:8233" {
			t.Fatalf("Address = %q, want 127.0.0.3:8233", peers[0].Address)
		}
	case <-time.After(time.Second):
		t.Fatal("session did not report addrv2 peers")
	}

	cancel()
	server.Close()
	if err := <-errc; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}
