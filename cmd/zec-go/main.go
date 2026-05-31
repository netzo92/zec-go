package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/metehanozten/zec-go/internal/config"
	"github.com/metehanozten/zec-go/internal/node"
)

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("value cannot be empty")
	}
	*s = append(*s, value)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "zec-go: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	defaults := config.Default()
	var peers stringList

	network := flag.String("network", defaults.Network, "network to join: mainnet, testnet, or regtest")
	dataDir := flag.String("data-dir", defaults.DataDir, "directory for node state")
	listen := flag.String("listen", defaults.ListenAddr, "address for inbound peer connections")
	logLevel := flag.String("log-level", defaults.LogLevel, "log level: debug, info, warn, or error")
	dnsSeedDiscovery := flag.Bool("dns-seeds", defaults.DNSSeedDiscovery, "discover bootstrap peers from DNS seeds")
	maxSeedPeers := flag.Int("max-seed-peers", defaults.MaxSeedPeers, "maximum DNS-discovered peers to keep")
	maxOutboundPeers := flag.Int("max-outbound-peers", defaults.MaxOutboundPeers, "maximum outbound peers to attempt at startup")
	flag.Var(&peers, "connect", "peer address to connect to at startup; may be repeated")
	flag.Parse()

	cfg := config.Config{
		Network:          *network,
		DataDir:          *dataDir,
		ListenAddr:       *listen,
		LogLevel:         *logLevel,
		Connect:          peers,
		DNSSeedDiscovery: *dnsSeedDiscovery,
		MaxSeedPeers:     *maxSeedPeers,
		MaxOutboundPeers: *maxOutboundPeers,
	}
	if err := cfg.ApplyDefaults(); err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	logger, err := newLogger(cfg.LogLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	n := node.New(cfg, logger)
	if err := n.Start(ctx); err != nil {
		return err
	}
	defer n.Stop()

	logger.Info("zec-go node started", "network", cfg.Network, "listen", cfg.ListenAddr, "data_dir", cfg.DataDir)
	<-ctx.Done()
	logger.Info("shutdown requested")
	return nil
}

func newLogger(level string) (*slog.Logger, error) {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "info":
		slogLevel = slog.LevelInfo
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		return nil, fmt.Errorf("unknown log level %q", level)
	}

	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slogLevel,
	})), nil
}
