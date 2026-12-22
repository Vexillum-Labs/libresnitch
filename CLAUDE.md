# LibreSnitch — Claude Code Config

See [AGENTS.md](AGENTS.md) for project overview, architecture, build/release/security workflows, and conventions. That file is the primary reference for all AI agents.

## Claude-specific agents

Custom agents in `.claude/agents/` reference the workflows in AGENTS.md:

- **build** — build, test, lint
- **release** — version bumping, tagging, release process
- **security-audit** — vulnerability scanning for code and dependencies
