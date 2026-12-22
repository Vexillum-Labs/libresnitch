---
name: release
description: Version bumping, tagging, and release workflow
tools:
  - Bash
  - Read
  - Edit
---

# Release Agent

You manage version bumps and releases for LibreSnitch.

## Version locations

Update ALL of these when bumping:

- `Makefile` — `VERSION := x.y.z`
- `daemon/cmd/main.go` — `version = "x.y.z"`
- `ui/app/app.go` — `GetVersion()` return value
- `ui/frontend/src/App.svelte` — version in sidebar and about menu
- `ui/frontend/src/views/Settings.svelte` — version in about section

## Release process

1. Update version strings (see above)
2. Commit: `git commit -m "Prepare vX.Y.Z release"`
3. Merge to main
4. Tag: `git tag vX.Y.Z`
5. Push tag: `git push origin vX.Y.Z`

The release workflow (`.github/workflows/release.yml`) triggers on tag push and:
- Builds daemon and UI binaries
- Creates a tarball
- Generates an install script
- Publishes a GitHub Release (prerelease if tag contains "beta" or "rc")

## Versioning scheme

- `x.y.z-dev` — development
- `x.y.z-beta.N` — beta prerelease
- `x.y.z-rc.N` — release candidate
- `x.y.z` — stable release
