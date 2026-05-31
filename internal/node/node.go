package node

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"github.com/metehanozten/zec-go/internal/config"
	"github.com/metehanozten/zec-go/internal/p2p"
	"github.com/metehanozten/zec-go/internal/wire"
)

type Node struct {
	cfg    config.Config
	log    *slog.Logger
	peers  *p2p.Manager
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(cfg config.Config, logger *slog.Logger) *Node {
	if logger == nil {
		logger = slog.Default()
	}
	return &Node{
		cfg:   cfg,
		log:   logger,
		peers: p2p.NewManager(logger.With("component", "p2p")),
	}
}

func (n *Node) Start(ctx context.Context) error {
	if n.cancel != nil {
		return errors.New("node already started")
	}
	if err := os.MkdirAll(n.cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	n.cancel = cancel

	for _, peer := range n.cfg.Connect {
		n.peers.Add(p2p.Peer{Address: peer, Source: p2p.SourceManual})
	}
	n.discoverDNSPeers(runCtx)

	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		n.run(runCtx)
	}()
	outboundPeers := p2p.SelectOutbound(n.peers.Snapshot(), n.cfg.MaxOutboundPeers)
	for _, peer := range outboundPeers {
		n.wg.Add(1)
		go func(address string) {
			defer n.wg.Done()
			n.connectOutbound(runCtx, address)
		}(peer.Address)
	}

	return nil
}

func (n *Node) Stop() {
	if n.cancel == nil {
		return
	}
	n.cancel()
	n.wg.Wait()
	n.cancel = nil
}

func (n *Node) PeerCount() int {
	return n.peers.Count()
}

func (n *Node) run(ctx context.Context) {
	params := config.MustParams(n.cfg.Network)
	n.log.Info("network parameters loaded", "network", params.Name, "dns_seeds", len(params.DNSSeeds))
	n.log.Info("peer manager online", "peers", n.peers.Count())

	<-ctx.Done()
	n.log.Debug("node run loop stopped")
}

func (n *Node) discoverDNSPeers(ctx context.Context) {
	if !n.cfg.DNSSeedDiscovery {
		return
	}

	params := config.MustParams(n.cfg.Network)
	peers, err := p2p.DiscoverDNSPeers(ctx, p2p.DefaultResolver(), p2p.DiscoveryConfig{
		Seeds: params.DNSSeeds,
		Port:  params.DefaultPort,
		Limit: n.cfg.MaxSeedPeers,
	})
	if err != nil {
		n.log.Warn("dns seed discovery failed", "network", params.Name, "error", err)
		return
	}
	for _, peer := range peers {
		n.peers.Add(peer)
	}
	if len(peers) > 0 {
		n.log.Info("dns seed discovery completed", "network", params.Name, "peers", len(peers))
	}
}

func (n *Node) connectOutbound(ctx context.Context, address string) {
	params := config.MustParams(n.cfg.Network)
	conn, err := p2p.DialAndHandshake(ctx, address, p2p.HandshakeConfig{
		Magic:              params.Magic,
		MinimumPeerVersion: params.MinimumPeerVersion,
		ProtocolVersion:    wire.ProtocolVersion,
		Services:           wire.NodeNetwork,
		UserAgent:          p2p.DefaultUserAgent,
		Relay:              true,
	}, n.log.With("component", "p2p"))
	if err != nil {
		n.log.Warn("outbound peer handshake failed", "peer", address, "error", err)
		return
	}
	defer conn.Close()

	n.log.Info(
		"outbound peer connected",
		"peer", address,
		"remote_version", conn.RemoteVersion.Version,
		"negotiated_version", conn.NegotiatedVersion,
		"user_agent", conn.RemoteVersion.UserAgent,
	)
	if err := conn.Run(ctx, p2p.SessionConfig{
		Magic:            params.Magic,
		RequestAddresses: true,
		OnAddr:           n.addAddrPeers,
	}, n.log.With("component", "p2p")); err != nil && !errors.Is(err, context.Canceled) {
		n.log.Warn("outbound peer session stopped", "peer", address, "error", err)
	}
}

func (n *Node) addAddrPeers(peers []p2p.Peer) {
	for _, peer := range peers {
		n.peers.Add(peer)
	}
	if len(peers) > 0 {
		n.log.Debug("learned peers from addr message", "peers", len(peers))
	}
}
