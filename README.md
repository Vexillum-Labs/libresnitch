<p align="center">
  <img src="assets/logo.svg" width="160" alt="LibreSnitch logo"/>
</p>

<h1 align="center">LibreSnitch</h1>

<p align="center">
  A modern application-level firewall for Linux.<br/>
  Monitors outbound connections and lets you allow or deny them through an intuitive desktop UI.
</p>

<p align="center">
  <a href="https://github.com/Vexillum-Labs/libresnitch/actions/workflows/ci.yml"><img src="https://github.com/Vexillum-Labs/libresnitch/actions/workflows/ci.yml/badge.svg" alt="CI"/></a>
  <a href="https://github.com/Vexillum-Labs/libresnitch/releases"><img src="https://img.shields.io/github/v/release/Vexillum-Labs/libresnitch?include_prereleases&label=release&color=blue" alt="Release"/></a>
  <a href="https://github.com/Vexillum-Labs/libresnitch/blob/main/LICENSE"><img src="https://img.shields.io/github/license/Vexillum-Labs/libresnitch?color=green" alt="License"/></a>
  <a href="https://github.com/Vexillum-Labs/libresnitch"><img src="https://img.shields.io/github/go-mod/go-version/Vexillum-Labs/libresnitch" alt="Go Version"/></a>
  <a href="https://github.com/Vexillum-Labs/libresnitch/issues"><img src="https://img.shields.io/github/issues/Vexillum-Labs/libresnitch" alt="Issues"/></a>
</p>

<p align="center">
  <a href="#building"><strong>Build</strong></a> &middot;
  <a href="#running"><strong>Run</strong></a> &middot;
  <a href="#architecture"><strong>Architecture</strong></a> &middot;
  <a href="#project-structure"><strong>Structure</strong></a> &middot;
  <a href="#license"><strong>License</strong></a>
</p>

---

Inspired by [OpenSnitch](https://github.com/evilsocket/opensnitch), rebuilt from scratch with a modern Go + Wails architecture — no Python, no PyQt.

## Features

- **Real-time connection monitoring** — see every outbound connection as it happens
- **Interactive allow/deny prompts** — with configurable countdown timer and default action
- **Process identification** — maps connections to processes via /proc and optionally eBPF
- **DNS hostname resolution** — passive sniffing via AF_PACKET (no libpcap dependency)
- **Persistent & session rules** — JSON rule engine with regexp, port, host, and path matching
- **System tray integration** — runs quietly in the background
- **Desktop UI** — Svelte 5 frontend with dashboard, connection log, process tree, and rule manager

## Architecture

```
┌─────────────────────────────────────────────────┐
│                   LibreSnitch                   │
│                                                 │
│  ┌───────────────┐            ┌───────────────┐ │
│  │    Daemon     │<-- gRPC -->│   UI (Wails)  │ │
│  │     (Go)      │            │  Go + Web UI  │ │
│  │               │            │               │ │
│  │  ┌──────────┐ │            │  ┌──────────┐ │ │
│  │  │  eBPF/   │ │            │  │  Svelte  │ │ │
│  │  │ Netfilter│ │            │  │ Frontend │ │ │
│  │  └──────────┘ │            │  └──────────┘ │ │
│  └───────────────┘            └───────────────┘ │
└─────────────────────────────────────────────────┘
```

| Component | Technology | Why |
|-----------|-----------|-----|
| Daemon | Go | Fast, single binary, great concurrency |
| UI backend | Go + Wails v2 | Native webview, ~20 MB RAM |
| UI frontend | Svelte 5 + TypeScript | Small bundle, reactive runes |
| Kernel probes | C (eBPF) | Fast PID resolution at kernel level |
| IPC | gRPC + Protobuf | Type-safe, streaming, language-agnostic |

## Building

### Prerequisites

- Go 1.22+
- Wails v2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- Node.js 20+ and npm
- libnetfilter-queue-dev
- clang and llvm (for eBPF, optional)
- protoc (only if regenerating .proto — generated code is committed)

### Build

```bash
# Build everything
make all

# Build daemon only
make daemon

# Build UI only
make ui

# Development mode (hot reload)
make dev
```

### Install / Uninstall

```bash
sudo make install    # binaries, systemd unit, desktop entry, icon
sudo make uninstall
```

### Debian package

```bash
dpkg-buildpackage -us -uc
```

## Running

```bash
# Start the daemon (requires root)
sudo libresnitch-daemon

# Start the UI (auto-connects to daemon via gRPC)
libresnitch-ui
```

The daemon manages iptables rules automatically — it creates a `LIBRESNITCH` chain on start and removes it on exit.

## Project Structure

```
libresnitch/
├── daemon/           # Daemon process (Go)
│   ├── cmd/          # Entrypoint
│   ├── core/         # Connection types and verdicts
│   ├── firewall/     # NFQueue + iptables integration
│   ├── procmon/      # /proc-based PID resolution
│   ├── dns/          # Passive DNS sniffer + cache
│   ├── ebpf/         # eBPF loader (cilium/ebpf)
│   ├── rules/        # Rule engine + JSON persistence
│   ├── server/       # gRPC server (daemon side)
│   └── statistics/   # Atomic connection counters
├── ui/               # Desktop UI (Wails v2)
│   ├── app/          # Wails backend + tray
│   └── frontend/     # Svelte 5 + TypeScript
├── proto/            # Protobuf definitions + generated Go
├── ebpf_prog/        # eBPF C source
├── internal/         # Shared packages (config, logger)
├── assets/           # Logo and icons
├── scripts/          # systemd unit, .desktop file
├── debian/           # Debian packaging
└── .github/          # CI workflows
```

## License

[GPLv3](LICENSE) — LibreSnitch is free software.

## Acknowledgements

Inspired by [OpenSnitch](https://github.com/evilsocket/opensnitch) by evilsocket. This is a ground-up reimplementation with a modernized architecture.

<p align="center">
  <a href="https://github.com/Vexillum-Labs"><img src="assets/vexillum-labs-icon.png" width="20" alt="Vexillum Labs"/></a><br/>
  <sub>Developed by <a href="https://github.com/Vexillum-Labs">Vexillum Labs</a></sub>
</p>
