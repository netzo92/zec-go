package node

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/metehanozten/zec-go/internal/config"
)

func TestStartSeedsManualPeers(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = filepath.Join(t.TempDir(), "node")
	cfg.Connect = []string{"127.0.0.1:8233", "127.0.0.2:8233"}
	cfg.DNSSeedDiscovery = false

	n := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := n.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer n.Stop()

	if got := n.PeerCount(); got != 2 {
		t.Fatalf("PeerCount() = %d, want 2", got)
	}
}
