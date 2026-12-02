# eBPF Programs

Kernel-level probes for connection interception and process tracking.

These are compiled with clang/llvm and loaded by the daemon at runtime.

## Programs

- `opensnitch.c` — Main connection tracking probe (kprobe on tcp_v4_connect, udp_sendmsg, etc.)
- `opensnitch-dns.c` — DNS request/response tracking
- `opensnitch-procs.c` — Process exec tracking

## Build

```bash
make -C ebpf_prog
```

Requires: clang, llvm, linux-headers
