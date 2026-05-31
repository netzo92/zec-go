package p2p

import (
	"context"
	"errors"
	"net"
	"testing"
)

type fakeResolver struct {
	results map[string][]net.IPAddr
	errs    map[string]error
}

func (r fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if err := r.errs[host]; err != nil {
		return nil, err
	}
	return r.results[host], nil
}

func TestDiscoverDNSPeersDeduplicatesAndAddsPort(t *testing.T) {
	resolver := fakeResolver{
		results: map[string][]net.IPAddr{
			"seed-a": {
				{IP: net.ParseIP("127.0.0.1")},
				{IP: net.ParseIP("127.0.0.1")},
				{IP: net.ParseIP("2001:db8::1")},
			},
		},
	}

	peers, err := DiscoverDNSPeers(context.Background(), resolver, DiscoveryConfig{
		Seeds: []string{"seed-a"},
		Port:  "8233",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("DiscoverDNSPeers() error = %v", err)
	}
	if len(peers) != 2 {
		t.Fatalf("len(peers) = %d, want 2", len(peers))
	}
	for _, peer := range peers {
		if peer.Source != SourceDNS {
			t.Fatalf("Source = %q, want %q", peer.Source, SourceDNS)
		}
		if _, _, err := net.SplitHostPort(peer.Address); err != nil {
			t.Fatalf("Address %q is not host:port: %v", peer.Address, err)
		}
	}
}

func TestDiscoverDNSPeersContinuesAfterSeedFailure(t *testing.T) {
	resolver := fakeResolver{
		results: map[string][]net.IPAddr{
			"seed-b": {{IP: net.ParseIP("127.0.0.2")}},
		},
		errs: map[string]error{
			"seed-a": errors.New("lookup failed"),
		},
	}

	peers, err := DiscoverDNSPeers(context.Background(), resolver, DiscoveryConfig{
		Seeds: []string{"seed-a", "seed-b"},
		Port:  "8233",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("DiscoverDNSPeers() error = %v", err)
	}
	if len(peers) != 1 {
		t.Fatalf("len(peers) = %d, want 1", len(peers))
	}
}

func TestDiscoverDNSPeersReturnsErrorWhenAllSeedsFail(t *testing.T) {
	resolver := fakeResolver{
		errs: map[string]error{
			"seed-a": errors.New("lookup failed"),
		},
	}

	peers, err := DiscoverDNSPeers(context.Background(), resolver, DiscoveryConfig{
		Seeds: []string{"seed-a"},
		Port:  "8233",
		Limit: 10,
	})
	if err == nil {
		t.Fatal("DiscoverDNSPeers() should return first lookup error")
	}
	if len(peers) != 0 {
		t.Fatalf("len(peers) = %d, want 0", len(peers))
	}
}

func TestSelectOutboundCapsPeers(t *testing.T) {
	peers := []Peer{
		{Address: "127.0.0.1:8233"},
		{Address: "127.0.0.2:8233"},
		{Address: "127.0.0.3:8233"},
	}

	selected := SelectOutbound(peers, 2)
	if len(selected) != 2 {
		t.Fatalf("len(selected) = %d, want 2", len(selected))
	}
}
