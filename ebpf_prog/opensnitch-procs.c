// SPDX-License-Identifier: GPL-2.0
//
// eBPF program for tracking which process owns which socket.
// Hooks tcp_v4_connect and udp_sendmsg to map socket cookies to PIDs.

#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_core_read.h>

struct event {
    __u32 pid;
    __u32 uid;
    __u64 sock_cookie;
    __u8  protocol; // 6=TCP, 17=UDP
    __u32 src_ip;
    __u32 dst_ip;
    __u16 src_port;
    __u16 dst_port;
    char  comm[16];
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __uint(max_entries, 65536);
    __type(key, __u64);   // socket cookie
    __type(value, __u32); // pid
} sock_pid_map SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERF_EVENT_ARRAY);
    __uint(key_size, sizeof(__u32));
    __uint(value_size, sizeof(__u32));
} events SEC(".maps");

SEC("kprobe/tcp_v4_connect")
int kprobe_tcp_v4_connect(struct pt_regs *ctx)
{
    struct sock *sk = (struct sock *)PT_REGS_PARM1(ctx);
    __u64 cookie = bpf_get_socket_cookie((void *)ctx);
    __u32 pid = bpf_get_current_pid_tgid() >> 32;

    bpf_map_update_elem(&sock_pid_map, &cookie, &pid, BPF_ANY);

    struct event evt = {};
    evt.pid = pid;
    evt.uid = bpf_get_current_uid_gid() & 0xFFFFFFFF;
    evt.sock_cookie = cookie;
    evt.protocol = 6; // TCP
    bpf_get_current_comm(&evt.comm, sizeof(evt.comm));

    bpf_perf_event_output(ctx, &events, BPF_F_CURRENT_CPU, &evt, sizeof(evt));

    return 0;
}

SEC("kprobe/udp_sendmsg")
int kprobe_udp_sendmsg(struct pt_regs *ctx)
{
    __u64 cookie = bpf_get_socket_cookie((void *)ctx);
    __u32 pid = bpf_get_current_pid_tgid() >> 32;

    bpf_map_update_elem(&sock_pid_map, &cookie, &pid, BPF_ANY);

    struct event evt = {};
    evt.pid = pid;
    evt.uid = bpf_get_current_uid_gid() & 0xFFFFFFFF;
    evt.sock_cookie = cookie;
    evt.protocol = 17; // UDP
    bpf_get_current_comm(&evt.comm, sizeof(evt.comm));

    bpf_perf_event_output(ctx, &events, BPF_F_CURRENT_CPU, &evt, sizeof(evt));

    return 0;
}

char _license[] SEC("license") = "GPL";
