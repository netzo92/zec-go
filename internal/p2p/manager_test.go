package p2p

import "testing"

func TestManagerDeduplicatesPeers(t *testing.T) {
	manager := NewManager(nil)
	manager.Add(Peer{Address: "127.0.0.1:8233", Source: SourceManual})
	manager.Add(Peer{Address: "127.0.0.1:8233", Source: SourceManual})

	if got := manager.Count(); got != 1 {
		t.Fatalf("Count() = %d, want 1", got)
	}
}

func TestSnapshotSorted(t *testing.T) {
	manager := NewManager(nil)
	manager.Add(Peer{Address: "b.example:8233", Source: SourceDNS})
	manager.Add(Peer{Address: "a.example:8233", Source: SourceDNS})

	peers := manager.Snapshot()
	if peers[0].Address != "a.example:8233" {
		t.Fatalf("first peer = %q, want sorted snapshot", peers[0].Address)
	}
}
