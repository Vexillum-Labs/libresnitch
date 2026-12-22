# AI Agent Guide

This document describes workflows and conventions for AI agents working on LibreSnitch. It is agent-agnostic — any AI coding assistant (Claude, Gemini, ChatGPT, Copilot, etc.) should read this file for project context.

## Project Overview

LibreSnitch is an application-level firewall for Linux. It intercepts outbound connections via NFQueue and lets users allow/deny through a desktop UI.

### Architecture

| Component | Location | Language | Description |
|-----------|----------|----------|-------------|
| Daemon | `daemon/` | Go | NFQueue interceptor (IPv4 + IPv6), eBPF process tracker, DNS sniffer, gRPC server, rules engine |
| UI | `ui/` | Go + Svelte 5 | Wails v2 desktop app, Go backend talks gRPC to daemon |
| Proto | `proto/` | Protobuf | gRPC service definition, generated Go code is committed |
| eBPF | `ebpf_prog/` | C | Optional kernel-level PID resolution |

### Key Conventions

- Go 1.26+, Svelte 5 with runes (`$state`, `$props`, `$effect`), TypeScript
- Protobuf generated code is committed — regenerate with `make proto` after editing `proto/daemon.proto`
- Rules are JSON files in `/etc/libresnitch/rules/`, one per rule
- Session rules (duration "session") are in-memory only, not persisted to disk
- Rules have a priority field — higher priority rules match first
- DNS tracker entries expire based on TTL (minimum 60s)
- The daemon requires root (NFQueue + iptables)
- UI connects to daemon via gRPC on localhost:50051 by default
- NFQueue uses queue N for IPv4 and queue N+1 for IPv6

---

## Build Workflow

### Prerequisites

- Go 1.26+
- Node.js 22+
- Wails v2 CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`
- System libs (Debian/Ubuntu): `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`
- protoc + Go plugins (only for proto changes)

### Commands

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

### Checks Before Pushing

1. `gofmt -l .` returns nothing (excluding node_modules)
2. `go vet ./daemon/... ./internal/... ./proto/...` passes
3. `go test ./daemon/... ./internal/...` passes
4. If proto changed: `make proto` was run and generated code committed

---

## Release Workflow

### Version Locations

Update ALL of these when bumping a version:

- `Makefile` — `VERSION := x.y.z`
- `daemon/cmd/main.go` — `version = "x.y.z"`
- `ui/app/app.go` — `GetVersion()` return value
- `ui/frontend/src/App.svelte` — version in sidebar
- `ui/frontend/src/views/Settings.svelte` — version in about section

### Release Process

1. Update version strings in all locations above
2. Commit: `git commit -m "Prepare vX.Y.Z release"`
3. Merge to main
4. Tag: `git tag vX.Y.Z`
5. Push tag: `git push origin vX.Y.Z`

The release workflow (`.github/workflows/release.yml`) triggers on tag push and:
- Builds daemon and UI binaries
- Creates a tarball
- Generates an install script
- Publishes a GitHub Release (prerelease if tag contains "beta" or "rc")

### Versioning Scheme

- `x.y.z-dev` — development
- `x.y.z-beta.N` — beta prerelease
- `x.y.z-rc.N` — release candidate
- `x.y.z` — stable release

---

## Security Audit Workflow

This is a security-sensitive project — the daemon runs as root with NFQueue and iptables access.

### Dependency Audit

```bash
# Go module vulnerabilities
go install golang.org/x/vuln/cmd/govulncheck@v1.1.4
govulncheck ./...

# npm audit
cd ui/frontend && npm audit
```

### Code Patterns to Check

- Unsanitized input in iptables/nfqueue operations
- gRPC endpoint authorization (localhost:50051 is unauthenticated)
- Process info from /proc (can be manipulated by privileged processes)
- Rule file handling in /etc/libresnitch/rules/ (path traversal, symlinks)
- SQL injection in the SQLite query endpoint
- XSS in the WebKit-based UI
- Integer overflow in type conversions (e.g., int to int32)

### CI/CD Security

- All GitHub Actions are pinned to commit SHAs, not version tags
- Go tool installs use exact versions, never `@latest`
- Dependabot monitors go modules, npm packages, and GitHub Actions

### Reporting Vulnerabilities

- GitHub Security Advisories: https://github.com/Vexillum-Labs/libresnitch/security/advisories/new
- Email: security@vexillumlabs.org
