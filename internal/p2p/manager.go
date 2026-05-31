package p2p

import (
	"log/slog"
	"sort"
	"sync"
	"time"
)

type Source string

const (
	SourceManual Source = "manual"
	SourceDNS    Source = "dns"
	SourceAddr   Source = "addr"
)

type Peer struct {
	Address  string
	Source   Source
	LastSeen time.Time
}

type Manager struct {
	log   *slog.Logger
	mu    sync.RWMutex
	peers map[string]Peer
}

func NewManager(logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		log:   logger,
		peers: make(map[string]Peer),
	}
}

func (m *Manager) Add(peer Peer) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if peer.LastSeen.IsZero() {
		peer.LastSeen = time.Now().UTC()
	}
	m.peers[peer.Address] = peer
	m.log.Debug("peer added", "address", peer.Address, "source", peer.Source)
}

func (m *Manager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.peers)
}

func (m *Manager) Snapshot() []Peer {
	m.mu.RLock()
	defer m.mu.RUnlock()

	peers := make([]Peer, 0, len(m.peers))
	for _, peer := range m.peers {
		peers = append(peers, peer)
	}
	sort.Slice(peers, func(i, j int) bool {
		return peers[i].Address < peers[j].Address
	})
	return peers
}
