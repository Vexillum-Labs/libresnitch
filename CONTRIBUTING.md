# Contributing to LibreSnitch

Thanks for your interest in contributing! LibreSnitch is an application-level firewall for Linux, and we welcome contributions of all kinds.

## Getting Started

### Prerequisites

- **Go 1.26+**
- **Node.js 22+**
- **Wails v2** — `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`
- **System libraries** — `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev` (Debian/Ubuntu)
- **protoc** + Go plugins (only if editing `.proto` files)

### Building

```bash
git clone https://github.com/Vexillum-Labs/libresnitch.git
cd libresnitch
make all        # builds daemon + UI
```

Individual targets:

```bash
make daemon     # Go daemon binary
make ui         # Wails desktop app (npm install + build + Go)
make proto      # regenerate protobuf (after editing proto/daemon.proto)
make dev        # Wails dev mode with hot reload
```

### Running

The daemon requires root (NFQueue + iptables):

```bash
make run        # starts daemon (sudo) + UI together
```

Or separately:

```bash
sudo ./build/libresnitch-daemon
./build/libresnitch-ui
```

### Testing

```bash
make test       # go test ./daemon/... ./internal/...
make lint       # go vet + gofmt check
```

## How to Contribute

### Reporting Bugs

- Check [existing issues](https://github.com/Vexillum-Labs/libresnitch/issues) first
- Include your distro, kernel version, and desktop environment
- Attach relevant logs from the UI's Logs tab or journal (`journalctl -u libresnitch-daemon`)
- If a connection prompt misbehaved, note what process/destination was shown

### Suggesting Features

- Open an issue with the **enhancement** label
- Describe the use case, not just the solution

### Submitting Code

1. Fork the repository
2. Create a feature branch from `main`: `git checkout -b feature/my-change`
3. Make your changes
4. Run `make lint` and `make test`
5. Commit with a clear message describing *what* and *why*
6. Open a pull request against `main`

### Pull Request Guidelines

- Keep PRs focused — one logical change per PR
- Update or add tests for behavioral changes
- If you change the gRPC API, regenerate proto with `make proto` and commit the generated code
- UI changes should be tested in the actual app (`make dev`), not just type-checked

## Code Style

- **Go**: Follow standard Go conventions. Run `gofmt` before committing.
- **Svelte**: Svelte 5 with runes (`$state`, `$props`, `$effect`). TypeScript for all script blocks.
- **Proto**: Regenerated code is committed — always run `make proto` after editing `proto/daemon.proto`.

## Architecture Overview

| Component | Location | Language | Description |
|-----------|----------|----------|-------------|
| Daemon | `daemon/` | Go | NFQueue interceptor, eBPF process tracker, DNS sniffer, gRPC server, rules engine |
| UI | `ui/` | Go + Svelte 5 | Wails v2 desktop app with gRPC client |
| Proto | `proto/` | Protobuf | gRPC service definition between daemon and UI |
| eBPF | `ebpf_prog/` | C | Optional kernel-level PID resolution |

The daemon runs as root and intercepts outbound connections via NFQueue. The UI is a regular user process that talks to the daemon over gRPC (localhost:50051). Rules are stored as individual JSON files in `/etc/libresnitch/rules/`.

## License

By contributing, you agree that your contributions will be licensed under the [GNU General Public License v3.0](LICENSE).
