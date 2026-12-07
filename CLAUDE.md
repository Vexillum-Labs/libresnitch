# LibreSnitch

Application-level firewall for Linux. Intercepts outbound connections via NFQueue and lets users allow/deny through a desktop UI.

## Architecture

- **Daemon** (`daemon/`): Go binary, runs as root. NFQueue interceptor, eBPF process tracker, DNS sniffer, gRPC server, rules engine.
- **UI** (`ui/`): Wails v2 desktop app. Go backend talks gRPC to daemon, Svelte 5 frontend.
- **Proto** (`proto/`): gRPC service definition. Generated Go code is committed.
- **eBPF** (`ebpf_prog/`): Optional C program for fast PID resolution at kernel level.

## Build

```bash
make all          # proto + daemon + ui
make daemon       # daemon only
make ui           # frontend npm install + build, then Go binary
make proto        # regenerate protobuf (requires protoc + go plugins)
make dev          # wails dev mode with hot reload
```

## Test

```bash
go test ./daemon/...     # all daemon tests
go test ./internal/...   # config, logger tests
```

## Lint

```bash
go vet ./daemon/... ./internal/... ./proto/...
gofmt -l .
```

## Key conventions

- Go 1.26+, Svelte 5 with runes (`$state`, `$props`, `$effect`), TypeScript
- Protobuf generated code is committed — regenerate with `make proto` after editing `proto/daemon.proto`
- Rules are JSON files in `/etc/libresnitch/rules/`, one per rule
- Session rules (duration "session") are in-memory only, not persisted to disk
- Rules have a priority field — higher priority rules match first
- DNS tracker entries expire based on TTL (minimum 60s)
- The daemon requires root (NFQueue + iptables)
- UI connects to daemon via gRPC on localhost:50051 by default
