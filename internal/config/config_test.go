package config

import "testing"

func TestDefaultConfigValidates(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config should validate: %v", err)
	}
}

func TestNetworkDefaults(t *testing.T) {
	tests := map[string]string{
		Mainnet: "8233",
		Testnet: "18233",
		Regtest: "18344",
	}

	for network, port := range tests {
		t.Run(network, func(t *testing.T) {
			cfg := Config{Network: network}
			if err := cfg.ApplyDefaults(); err != nil {
				t.Fatalf("ApplyDefaults() error = %v", err)
			}
			params := MustParams(network)
			if params.DefaultPort != port {
				t.Fatalf("DefaultPort = %q, want %q", params.DefaultPort, port)
			}
			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
		})
	}
}

func TestValidateRejectsBadPeer(t *testing.T) {
	cfg := Default()
	cfg.Connect = []string{"127.0.0.1"}

	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() should reject peer without port")
	}
}

func TestValidateRejectsNegativePeerLimits(t *testing.T) {
	cfg := Default()
	cfg.MaxOutboundPeers = -1

	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() should reject negative outbound peer limit")
	}
}
