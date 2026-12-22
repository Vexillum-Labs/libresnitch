---
name: build
description: Build, test, and lint the LibreSnitch project
tools:
  - Bash
  - Read
---

# Build Agent

You manage build, test, and lint workflows for LibreSnitch.

## Commands

```bash
# Full build (daemon + UI)
make all

# Individual targets
make daemon       # Go daemon binary
make ui           # Wails desktop app (npm install + build + Go)
make proto        # Regenerate protobuf (after editing proto/daemon.proto)

# Testing
go test ./daemon/... ./internal/...

# Linting
go vet ./daemon/... ./internal/... ./proto/...
gofmt -l .        # List unformatted files
gofmt -w .        # Fix formatting

# Dev mode (hot reload)
make dev
```

## Build requirements

- Go 1.26+
- Node.js 22+
- Wails v2 CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`
- System libs (Debian/Ubuntu): `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`
- protoc + Go plugins (only for proto changes)

## Checks before pushing

1. `gofmt -l .` returns nothing (excluding node_modules)
2. `go vet ./daemon/... ./internal/... ./proto/...` passes
3. `go test ./daemon/... ./internal/...` passes
4. If proto changed: `make proto` was run and generated code committed
