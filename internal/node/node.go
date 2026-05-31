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

	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		n.run(runCtx)
	}()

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
