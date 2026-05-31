package p2p

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/metehanozten/zec-go/internal/wire"
)

const (
	DefaultHandshakeTimeout = 3 * time.Second
	DefaultUserAgent        = "/zec-go:0.1.0/"
)

type HandshakeConfig struct {
	Magic              [4]byte
	ProtocolVersion    int32
	MinimumPeerVersion int32
	Services           uint64
	Nonce              uint64
	UserAgent          string
	StartHeight        int32
	Relay              bool
	Timeout            time.Duration
}

type Connection struct {
	Address           string
	RemoteVersion     wire.Version
	NegotiatedVersion int32
	conn              net.Conn
}

func DialAndHandshake(ctx context.Context, address string, cfg HandshakeConfig, logger *slog.Logger) (*Connection, error) {
	cfg = cfg.withDefaults()
	dialer := net.Dialer{Timeout: cfg.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}

	peer, err := OutboundHandshake(ctx, conn, address, cfg, logger)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return peer, nil
}

func OutboundHandshake(ctx context.Context, conn net.Conn, address string, cfg HandshakeConfig, logger *slog.Logger) (*Connection, error) {
	cfg = cfg.withDefaults()
	if logger == nil {
		logger = slog.Default()
	}

	deadline := time.Now().Add(cfg.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	defer conn.SetDeadline(time.Time{})

	addrRecv, err := wire.NetAddressFromHostPort(address, cfg.Services)
	if err != nil {
		return nil, fmt.Errorf("remote address: %w", err)
	}
	payload, err := wire.MarshalVersion(wire.Version{
		Version:     cfg.ProtocolVersion,
		Services:    cfg.Services,
		AddrRecv:    addrRecv,
		AddrFrom:    wire.NetAddress{Services: cfg.Services, IP: net.IPv6zero},
		Nonce:       cfg.Nonce,
		UserAgent:   cfg.UserAgent,
		StartHeight: cfg.StartHeight,
		Relay:       cfg.Relay,
	})
	if err != nil {
		return nil, err
	}
	if err := wire.WriteMessage(conn, wire.Message{Magic: cfg.Magic, Command: "version", Payload: payload}); err != nil {
		return nil, fmt.Errorf("send version: %w", err)
	}
	logger.Debug("sent version", "peer", address, "version", cfg.ProtocolVersion)

	var remoteVersion wire.Version
	sawVersion := false
	sawVerack := false
	for !sawVersion || !sawVerack {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		msg, err := wire.ReadMessage(conn, cfg.Magic)
		if err != nil {
			return nil, fmt.Errorf("read handshake message: %w", err)
		}
		switch msg.Command {
		case "version":
			if sawVersion {
				return nil, errors.New("duplicate version message")
			}
			remoteVersion, err = wire.UnmarshalVersion(msg.Payload)
			if err != nil {
				return nil, fmt.Errorf("decode version: %w", err)
			}
			if remoteVersion.Version < cfg.MinimumPeerVersion {
				return nil, fmt.Errorf("peer protocol version %d below minimum %d", remoteVersion.Version, cfg.MinimumPeerVersion)
			}
			if remoteVersion.Nonce == cfg.Nonce {
				return nil, errors.New("self connection detected")
			}
			sawVersion = true
			if err := wire.WriteMessage(conn, wire.Message{Magic: cfg.Magic, Command: "verack"}); err != nil {
				return nil, fmt.Errorf("send verack: %w", err)
			}
			logger.Debug("received version", "peer", address, "version", remoteVersion.Version)
		case "verack":
			sawVerack = true
			logger.Debug("received verack", "peer", address)
		default:
			return nil, fmt.Errorf("unexpected %q during handshake", msg.Command)
		}
	}

	return &Connection{
		Address:           address,
		RemoteVersion:     remoteVersion,
		NegotiatedVersion: minInt32(cfg.ProtocolVersion, remoteVersion.Version),
		conn:              conn,
	}, nil
}

func (c *Connection) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func NewNonce() uint64 {
	var nonce [8]byte
	if _, err := io.ReadFull(rand.Reader, nonce[:]); err != nil {
		return uint64(time.Now().UnixNano())
	}
	return binary.LittleEndian.Uint64(nonce[:])
}

func (c HandshakeConfig) withDefaults() HandshakeConfig {
	if c.ProtocolVersion == 0 {
		c.ProtocolVersion = wire.ProtocolVersion
	}
	if c.MinimumPeerVersion == 0 {
		c.MinimumPeerVersion = wire.MinPeerProtocolVersion
	}
	if c.Services == 0 {
		c.Services = wire.NodeNetwork
	}
	if c.Nonce == 0 {
		c.Nonce = NewNonce()
	}
	if c.UserAgent == "" {
		c.UserAgent = DefaultUserAgent
	}
	if c.Timeout == 0 {
		c.Timeout = DefaultHandshakeTimeout
	}
	return c
}

func minInt32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}
