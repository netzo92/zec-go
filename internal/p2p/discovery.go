package p2p

import (
	"context"
	"math/rand"
	"net"
	"sort"
	"time"
)

const (
	DefaultSeedTimeout   = 5 * time.Second
	DefaultMaxSeedPeers  = 64
	DefaultMaxOutbound   = 8
	defaultShuffleSource = 1
)

type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

type DiscoveryConfig struct {
	Seeds   []string
	Port    string
	Timeout time.Duration
	Limit   int
}

type netResolver struct {
	resolver *net.Resolver
}

func DefaultResolver() Resolver {
	return netResolver{resolver: net.DefaultResolver}
}

func (r netResolver) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	return r.resolver.LookupIPAddr(ctx, host)
}

func DiscoverDNSPeers(ctx context.Context, resolver Resolver, cfg DiscoveryConfig) ([]Peer, error) {
	if resolver == nil {
		resolver = DefaultResolver()
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultSeedTimeout
	}
	if cfg.Limit == 0 {
		cfg.Limit = DefaultMaxSeedPeers
	}
	if len(cfg.Seeds) == 0 || cfg.Port == "" || cfg.Limit < 0 {
		return nil, nil
	}

	seen := make(map[string]Peer)
	var firstErr error
	for _, seed := range cfg.Seeds {
		lookupCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
		addrs, err := resolver.LookupIPAddr(lookupCtx, seed)
		cancel()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		for _, addr := range addrs {
			ip := addr.IP
			if ip == nil || ip.IsUnspecified() {
				continue
			}
			address := net.JoinHostPort(ip.String(), cfg.Port)
			seen[address] = Peer{
				Address:  address,
				Source:   SourceDNS,
				LastSeen: time.Now().UTC(),
			}
		}
	}

	peers := make([]Peer, 0, len(seen))
	for _, peer := range seen {
		peers = append(peers, peer)
	}
	shufflePeers(peers)
	if len(peers) > cfg.Limit {
		peers = peers[:cfg.Limit]
	}
	if len(peers) == 0 {
		return nil, firstErr
	}
	return peers, nil
}

func SelectOutbound(peers []Peer, limit int) []Peer {
	if limit <= 0 || len(peers) == 0 {
		return nil
	}
	selected := append([]Peer(nil), peers...)
	shufflePeers(selected)
	if len(selected) > limit {
		selected = selected[:limit]
	}
	sort.Slice(selected, func(i, j int) bool {
		return selected[i].Address < selected[j].Address
	})
	return selected
}

func shufflePeers(peers []Peer) {
	random := rand.New(rand.NewSource(time.Now().UnixNano() + defaultShuffleSource))
	random.Shuffle(len(peers), func(i, j int) {
		peers[i], peers[j] = peers[j], peers[i]
	})
}
