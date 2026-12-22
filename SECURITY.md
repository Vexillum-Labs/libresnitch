# Security Policy

## Reporting a Vulnerability

LibreSnitch is a security tool that runs with elevated privileges (root for the daemon, iptables/NFQueue access). We take security seriously.

**Please do not report security vulnerabilities through public GitHub issues.**

Instead, report them privately via one of these channels:

- **GitHub Security Advisories**: [Report a vulnerability](https://github.com/Vexillum-Labs/libresnitch/security/advisories/new)
- **Email**: security@vexillumlabs.org

### What to include

- Description of the vulnerability
- Steps to reproduce
- Impact assessment (what an attacker could achieve)
- Suggested fix, if you have one

### Response timeline

- **Acknowledgment**: within 48 hours
- **Initial assessment**: within 1 week
- **Fix or mitigation**: depends on severity, but we aim for:
  - Critical: 48 hours
  - High: 1 week
  - Medium/Low: next release

## Supported Versions

| Version | Supported |
|---------|-----------|
| 0.1.x (beta) | Yes |

## Security Model

### Daemon (runs as root)

- Intercepts outbound network connections via NFQueue
- Manages iptables rules
- Reads process information from `/proc`
- Optionally uses eBPF for fast PID resolution
- Listens on localhost:50051 (gRPC, no TLS by default)

### UI (runs as regular user)

- Connects to daemon via gRPC on localhost
- No elevated privileges
- Displays connection prompts and manages rules

### Known Security Considerations

- The gRPC connection between daemon and UI is unencrypted and unauthenticated on localhost. Any local process can connect to the daemon's gRPC port. This is a known limitation of the beta.
- Rules files in `/etc/libresnitch/rules/` are writable by root only.
- The daemon trusts process information from `/proc`, which could be manipulated by a process with sufficient privileges.

## Scope

The following are in scope for security reports:

- Privilege escalation via the daemon
- Bypassing firewall rules (connections escaping interception)
- gRPC API abuse allowing unauthorized rule changes
- UI vulnerabilities (XSS in WebKit context, etc.)
- Denial of service against the firewall itself

Out of scope:

- Attacks requiring existing root access (the daemon already runs as root)
- Social engineering
- Vulnerabilities in upstream dependencies (report those upstream, but let us know)
