# LibreSnitch

Application-level firewall for Linux. Intercepts outbound connections via NFQueue and lets users allow/deny through a desktop UI.

## Architecture

- **Daemon** (`daemon/`): Go binary, runs as root. NFQueue interceptor (IPv4 + IPv6), eBPF process tracker, DNS sniffer, gRPC server, rules engine.
- **UI** (`ui/`): Wails v2 desktop app. Go backend talks gRPC to daemon, Svelte 5 frontend.
- **Proto** (`proto/`): gRPC service definition. Generated Go code is committed.
- **eBPF** (`ebpf_prog/`): Optional C program for fast PID resolution at kernel level.

## Quick reference

```bash
make all          # build daemon + ui
make daemon       # daemon only
make ui           # frontend + Go binary
make dev          # wails dev mode with hot reload
make proto        # regenerate protobuf
make test         # go test ./daemon/... ./internal/...
make lint         # go vet + gofmt check
make run          # start daemon (sudo) + UI together
make stop         # kill daemon + UI + clean iptables
make install      # install system-wide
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
- NFQueue uses queue N for IPv4 and queue N+1 for IPv6

## CI/CD security

- All GitHub Actions are pinned to commit SHAs, not version tags
- Go tool installs use exact versions, never `@latest`
- Dependabot monitors go modules, npm packages, and GitHub Actions

## Agents

Custom agents are defined in `.claude/agents/`:

- **build** — build, test, lint workflows and requirements
- **release** — version bumping, tagging, release process
- **security-audit** — vulnerability scanning for code and dependencies
