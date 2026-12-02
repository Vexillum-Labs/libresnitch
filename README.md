<p align="center">
  <img src="assets/logo.svg" width="128" alt="LibreSnitch logo"/>
</p>

<h1 align="center">LibreSnitch</h1>

<p align="center">
  A modern application-level firewall for Linux.<br/>
  Monitors outbound connections and lets you allow or deny them through an intuitive desktop UI.
</p>

<p align="center">
  <a href="#building"><strong>Build</strong></a> &middot;
  <a href="#running"><strong>Run</strong></a> &middot;
  <a href="#project-structure"><strong>Structure</strong></a> &middot;
  <a href="#license"><strong>License</strong></a>
</p>

---

Inspired by [OpenSnitch](https://github.com/evilsocket/opensnitch), rebuilt from scratch with a modern architecture.

## Architecture

```
┌─────────────────────────────────────────────────┐
│                   LibreSnitch                    │
│                                                  │
│  ┌──────────────┐    gRPC     ┌───────────────┐ │
│  │    Daemon     │◄──────────►│   UI (Wails)  │ │
│  │     (Go)      │            │  Go + Web UI  │ │
│  │               │            │               │ │
│  │  ┌──────────┐ │            │  ┌──────────┐ │ │
│  │  │  eBPF/   │ │            │  │  Svelte  │ │ │
│  │  │ Netfilter│ │            │  │ Frontend │ │ │
│  │  └──────────┘ │            │  └──────────┘ │ │
│  └──────────────┘            └───────────────┘ │
└─────────────────────────────────────────────────┘
```

- **Daemon** (Go) — Runs as root, intercepts network connections via eBPF/Netfilter, resolves processes, enforces rules
- **UI** (Go + Wails + Svelte) — Desktop application with system tray, connection prompts, rule management, and analytics dashboard
- **eBPF probes** (C) — Kernel-level packet and process tracking
- **gRPC** (Protobuf) — Communication between daemon and UI

## Tech Stack

| Component | Technology | Why |
|-----------|-----------|-----|
| Daemon | Go | Fast, single binary, great concurrency, proven in OpenSnitch |
| UI backend | Go + Wails v2 | Same language as daemon, native webview (~20MB RAM) |
| UI frontend | Svelte + TypeScript | Fast, small bundle, reactive, great DX |
| Kernel probes | C (eBPF) | Required by kernel |
| IPC | gRPC + Protobuf | Type-safe, language-agnostic, streaming support |

## Building

### Prerequisites

- Go 1.23+
- Wails v2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- Node.js 20+ and npm
- libnetfilter-queue-dev
- clang and llvm (for eBPF compilation)
- protoc (Protocol Buffers compiler)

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

## Running

```bash
# Start the daemon (requires root)
sudo libresnitch-daemon

# Start the UI
libresnitch-ui
```

## Project Structure

```
libresnitch/
├── daemon/           # Daemon process (Go)
│   ├── cmd/          # Daemon entrypoint
│   ├── core/         # Connection interception and processing
│   ├── firewall/     # Netfilter/iptables/nftables integration
│   ├── procmon/      # Process monitoring and resolution
│   ├── dns/          # DNS request tracking
│   ├── ebpf/         # eBPF program loading and management
│   ├── netlink/      # Netlink socket communication
│   ├── rules/        # Rule storage and matching
│   └── statistics/   # Connection statistics and logging
├── ui/               # Desktop UI (Wails)
│   ├── app/          # Wails application backend (Go)
│   └── frontend/     # Svelte + TypeScript frontend
├── proto/            # Protobuf service definitions
├── ebpf_prog/        # eBPF C programs (compiled at build time)
├── internal/         # Shared internal packages
│   ├── config/       # Configuration management
│   └── logger/       # Structured logging
├── scripts/          # Build and packaging scripts
└── docs/             # Documentation
```

## License

[GPLv3](LICENSE)

## Acknowledgements

LibreSnitch is inspired by [OpenSnitch](https://github.com/evilsocket/opensnitch) by evilsocket.
This project is a ground-up reimplementation with a modernized architecture.
