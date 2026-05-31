package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

const (
	Mainnet = "mainnet"
	Testnet = "testnet"
	Regtest = "regtest"
)

type Config struct {
	Network    string
	DataDir    string
	ListenAddr string
	LogLevel   string
	Connect    []string
}

type NetworkParams struct {
	Name       string
	DefaultPort string
	Magic      [4]byte
	DNSSeeds    []string
}

func Default() Config {
	return Config{
		Network:    Mainnet,
		DataDir:    defaultDataDir(Mainnet),
		ListenAddr: net.JoinHostPort("0.0.0.0", MustParams(Mainnet).DefaultPort),
		LogLevel:   "info",
	}
}

func (c *Config) ApplyDefaults() error {
	if c.Network == "" {
		c.Network = Mainnet
	}
	params, err := Params(c.Network)
	if err != nil {
		return err
	}
	if c.DataDir == "" {
		c.DataDir = defaultDataDir(c.Network)
	}
	if c.ListenAddr == "" {
		c.ListenAddr = net.JoinHostPort("0.0.0.0", params.DefaultPort)
	}
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}
	return nil
}

func (c Config) Validate() error {
	if _, err := Params(c.Network); err != nil {
		return err
	}
	if c.DataDir == "" {
		return errors.New("data directory is required")
	}
	if _, _, err := net.SplitHostPort(c.ListenAddr); err != nil {
		return fmt.Errorf("listen address must be host:port: %w", err)
	}
	switch strings.ToLower(c.LogLevel) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unknown log level %q", c.LogLevel)
	}
	for _, peer := range c.Connect {
		if _, _, err := net.SplitHostPort(peer); err != nil {
			return fmt.Errorf("connect peer %q must be host:port: %w", peer, err)
		}
	}
	return nil
}

func Params(network string) (NetworkParams, error) {
	switch strings.ToLower(network) {
	case Mainnet:
		return NetworkParams{
			Name:       Mainnet,
			DefaultPort: "8233",
			Magic:      [4]byte{0x24, 0xe9, 0x27, 0x64},
			DNSSeeds: []string{
				"dnsseed.z.cash",
				"dnsseed.str4d.xyz",
				"mainnet.seeder.zfnd.org",
				"mainnet.is.yolo.money",
			},
		}, nil
	case Testnet:
		return NetworkParams{
			Name:       Testnet,
			DefaultPort: "18233",
			Magic:      [4]byte{0xfa, 0x1a, 0xf9, 0xbf},
			DNSSeeds: []string{
				"dnsseed.testnet.z.cash",
				"testnet.seeder.zfnd.org",
				"testnet.is.yolo.money",
			},
		}, nil
	case Regtest:
		return NetworkParams{
			Name:        Regtest,
			DefaultPort: "18344",
			Magic:       [4]byte{0xaa, 0xe8, 0x3f, 0x5f},
		}, nil
	default:
		return NetworkParams{}, fmt.Errorf("unknown network %q", network)
	}
}

func MustParams(network string) NetworkParams {
	params, err := Params(network)
	if err != nil {
		panic(err)
	}
	return params
}

func defaultDataDir(network string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".zec-go", network)
	}
	return filepath.Join(home, ".zec-go", network)
}
