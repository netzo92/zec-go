# zec-go

An experimental Zcash node implementation in Go.

This repository is starting with a small, runnable node foundation: configuration,
network parameters, lifecycle management, logging, and peer bookkeeping. Full
Zcash compatibility requires substantial follow-on work across the peer-to-peer
protocol, block storage, consensus validation, transaction verification, shielded
pool support, RPC, and wallet/indexer surfaces.

## Quick Start

```sh
go run ./cmd/zec-go
```

Useful flags:

```sh
go run ./cmd/zec-go --network testnet --connect 127.0.0.1:18233
go run ./cmd/zec-go --network regtest --data-dir ./var/regtest --log-level debug
```

## Current Shape

- `cmd/zec-go`: command-line entrypoint
- `internal/config`: defaults and validation for mainnet, testnet, and regtest
- `internal/node`: node lifecycle orchestration
- `internal/p2p`: peer manager primitives
- `internal/wire`: Zcash P2P message header framing and checksum validation

Network constants follow ZIP 204, the Zcash peer-to-peer network protocol
specification: https://zips.z.cash/zip-0204

## Roadmap

1. Implement handshake, peer connection state, and DNS seed discovery.
2. Add persistent block headers and chain state storage.
3. Validate proof-of-work, difficulty adjustment, block headers, and chain
   selection.
4. Add transaction and block validation for transparent transfers.
5. Integrate Sapling, Orchard, and network upgrade rules.
6. Expose node status and control RPCs.

## Development

Run tests:

```sh
go test ./...
```
