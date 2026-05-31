package p2p

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/metehanozten/zec-go/internal/wire"
)

const (
	DefaultPingInterval = 2 * time.Minute
	writeQueueSize      = 16
)

var ErrSessionClosed = errors.New("peer session closed")

type SessionConfig struct {
	Magic            [4]byte
	PingInterval     time.Duration
	RequestAddresses bool
	OnAddr           func([]Peer)
}

type outboundMessage struct {
	command string
	payload []byte
}

func (c *Connection) Run(ctx context.Context, cfg SessionConfig, logger *slog.Logger) error {
	if c == nil || c.conn == nil {
		return ErrSessionClosed
	}
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.PingInterval == 0 {
		cfg.PingInterval = DefaultPingInterval
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer c.Close()

	outgoing := make(chan outboundMessage, writeQueueSize)
	errc := make(chan error, 2)

	go func() {
		errc <- c.writeLoop(ctx, cfg.Magic, outgoing)
	}()
	go func() {
		errc <- c.readLoop(ctx, cfg, outgoing, logger)
	}()
	if cfg.PingInterval > 0 {
		go c.pingLoop(ctx, outgoing, cfg.PingInterval, logger)
	}
	if cfg.RequestAddresses {
		if err := queueMessage(ctx, outgoing, "getaddr", wire.MarshalGetAddr()); err != nil {
			return err
		}
	}

	select {
	case <-ctx.Done():
		c.Close()
		return ctx.Err()
	case err := <-errc:
		c.Close()
		if errors.Is(err, io.EOF) || strings.Contains(err.Error(), "use of closed network connection") {
			return nil
		}
		return err
	}
}

func (c *Connection) readLoop(ctx context.Context, cfg SessionConfig, outgoing chan<- outboundMessage, logger *slog.Logger) error {
	for {
		msg, err := wire.ReadMessage(c.conn, cfg.Magic)
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return err
			}
		}

		switch msg.Command {
		case "ping":
			nonce, err := wire.UnmarshalNonce(msg.Payload)
			if err != nil {
				return fmt.Errorf("decode ping: %w", err)
			}
			if err := queueMessage(ctx, outgoing, "pong", wire.MarshalNonce(nonce)); err != nil {
				return err
			}
			logger.Debug("received ping", "peer", c.Address, "nonce", nonce)
		case "pong":
			nonce, err := wire.UnmarshalNonce(msg.Payload)
			if err != nil {
				return fmt.Errorf("decode pong: %w", err)
			}
			logger.Debug("received pong", "peer", c.Address, "nonce", nonce)
		case "addr":
			entries, err := wire.UnmarshalAddr(msg.Payload)
			if err != nil {
				return fmt.Errorf("decode addr: %w", err)
			}
			peers := peersFromAddr(entries)
			if len(peers) > 0 && cfg.OnAddr != nil {
				cfg.OnAddr(peers)
			}
			logger.Debug("received addr", "peer", c.Address, "entries", len(entries), "accepted", len(peers))
		case "addrv2":
			entries, err := wire.UnmarshalAddrV2(msg.Payload)
			if err != nil {
				return fmt.Errorf("decode addrv2: %w", err)
			}
			peers := peersFromAddrV2(entries)
			if len(peers) > 0 && cfg.OnAddr != nil {
				cfg.OnAddr(peers)
			}
			logger.Debug("received addrv2", "peer", c.Address, "entries", len(entries), "accepted", len(peers))
		case "version", "verack":
			return fmt.Errorf("unexpected %q after handshake", msg.Command)
		default:
			logger.Debug("received peer message", "peer", c.Address, "command", msg.Command, "payload_bytes", len(msg.Payload))
		}
	}
}

func (c *Connection) writeLoop(ctx context.Context, magic [4]byte, outgoing <-chan outboundMessage) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg := <-outgoing:
			if err := wire.WriteMessage(c.conn, wire.Message{
				Magic:   magic,
				Command: msg.command,
				Payload: msg.payload,
			}); err != nil {
				return err
			}
		}
	}
}

func (c *Connection) pingLoop(ctx context.Context, outgoing chan<- outboundMessage, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			nonce := NewNonce()
			if err := queueMessage(ctx, outgoing, "ping", wire.MarshalNonce(nonce)); err != nil {
				logger.Debug("send ping failed", "peer", c.Address, "error", err)
				return
			}
			logger.Debug("sent ping", "peer", c.Address, "nonce", nonce)
		}
	}
}

func queueMessage(ctx context.Context, outgoing chan<- outboundMessage, command string, payload []byte) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case outgoing <- outboundMessage{command: command, payload: payload}:
		return nil
	}
}

func peersFromAddr(entries []wire.AddressEntry) []Peer {
	peers := make([]Peer, 0, len(entries))
	for _, entry := range entries {
		ip := entry.Addr.IP
		if ip == nil || ip.IsUnspecified() || entry.Addr.Port == 0 {
			continue
		}
		peers = append(peers, Peer{
			Address:  net.JoinHostPort(ip.String(), fmt.Sprintf("%d", entry.Addr.Port)),
			Source:   SourceAddr,
			LastSeen: entry.Time,
		})
	}
	return peers
}

func peersFromAddrV2(entries []wire.AddressV2Entry) []Peer {
	peers := make([]Peer, 0, len(entries))
	for _, entry := range entries {
		addr, ok := wire.NetAddressFromAddrV2(entry)
		if !ok || addr.IP == nil || addr.IP.IsUnspecified() || addr.Port == 0 {
			continue
		}
		peers = append(peers, Peer{
			Address:  net.JoinHostPort(addr.IP.String(), fmt.Sprintf("%d", addr.Port)),
			Source:   SourceAddr,
			LastSeen: entry.Time,
		})
	}
	return peers
}
