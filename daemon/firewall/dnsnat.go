package firewall

import (
	"fmt"
	"strings"

	"github.com/coreos/go-iptables/iptables"
)

const dnsChainName = "LIBRESNITCH_DNS"

type DNSNAT struct {
	ipt4        *iptables.IPTables
	ipt6        *iptables.IPTables
	listenAddr4 string
	listenAddr6 string
	listenPort  string
}

func NewDNSNAT(listenAddr string) (*DNSNAT, error) {
	ipt4, err := iptables.New()
	if err != nil {
		return nil, fmt.Errorf("init iptables for dns nat: %w", err)
	}
	ipt6, err := iptables.New(iptables.IPFamily(iptables.ProtocolIPv6))
	if err != nil {
		return nil, fmt.Errorf("init ip6tables for dns nat: %w", err)
	}

	host, port := splitHostPort(listenAddr)
	if host == "" {
		host = "127.0.0.2"
	}
	if port == "" {
		port = "53"
	}

	return &DNSNAT{
		ipt4:        ipt4,
		ipt6:        ipt6,
		listenAddr4: host,
		listenAddr6: "::1",
		listenPort:  port,
	}, nil
}

// IPv6ListenAddr returns the address the resolver should also bind on for IPv6.
func (d *DNSNAT) IPv6ListenAddr() string {
	return "[" + d.listenAddr6 + "]:" + d.listenPort
}

func (d *DNSNAT) Enable() error {
	if err := d.enableFamily(d.ipt4, d.listenAddr4); err != nil {
		return fmt.Errorf("iptables dns nat: %w", err)
	}
	if err := d.enableFamily(d.ipt6, d.listenAddr6); err != nil {
		return fmt.Errorf("ip6tables dns nat: %w", err)
	}
	return nil
}

func (d *DNSNAT) enableFamily(ipt *iptables.IPTables, listenAddr string) error {
	exists, err := ipt.ChainExists("nat", dnsChainName)
	if err != nil {
		return fmt.Errorf("check dns nat chain: %w", err)
	}
	if !exists {
		if err := ipt.NewChain("nat", dnsChainName); err != nil {
			return fmt.Errorf("create dns nat chain: %w", err)
		}
	}

	// Don't redirect DNS from root (the daemon runs as root).
	// Without this, the resolver's own upstream queries get DNAT'd back
	// to itself, causing a loop that hangs all DNS.
	if err := ipt.AppendUnique("nat", dnsChainName,
		"-m", "owner", "--uid-owner", "0",
		"-p", "udp", "--dport", "53",
		"-j", "RETURN"); err != nil {
		return fmt.Errorf("add dns loop-prevention udp rule: %w", err)
	}
	if err := ipt.AppendUnique("nat", dnsChainName,
		"-m", "owner", "--uid-owner", "0",
		"-p", "tcp", "--dport", "53",
		"-j", "RETURN"); err != nil {
		return fmt.Errorf("add dns loop-prevention tcp rule: %w", err)
	}

	// Don't redirect traffic already destined for our resolver
	if err := ipt.AppendUnique("nat", dnsChainName,
		"-d", listenAddr, "-p", "udp", "--dport", d.listenPort,
		"-j", "RETURN"); err != nil {
		return fmt.Errorf("add dns return rule: %w", err)
	}

	// Don't redirect DNS going out through VPN tunnel interfaces.
	// When a VPN is active, DNS should travel through the tunnel to the
	// VPN provider's DNS servers, preserving DNS leak protection.
	for _, ifPrefix := range []string{"tun+", "wg+", "ls-+"} {
		if err := ipt.AppendUnique("nat", dnsChainName,
			"-o", ifPrefix, "-p", "udp", "--dport", "53",
			"-j", "RETURN"); err != nil {
			return fmt.Errorf("add vpn dns bypass rule (%s udp): %w", ifPrefix, err)
		}
		if err := ipt.AppendUnique("nat", dnsChainName,
			"-o", ifPrefix, "-p", "tcp", "--dport", "53",
			"-j", "RETURN"); err != nil {
			return fmt.Errorf("add vpn dns bypass rule (%s tcp): %w", ifPrefix, err)
		}
	}

	// ip6tables DNAT uses bracket notation for IPv6
	dest := listenAddr + ":" + d.listenPort
	if strings.Contains(listenAddr, ":") {
		dest = "[" + listenAddr + "]:" + d.listenPort
	}

	// Redirect UDP port 53 to our resolver
	if err := ipt.AppendUnique("nat", dnsChainName,
		"-p", "udp", "--dport", "53",
		"-j", "DNAT", "--to-destination", dest); err != nil {
		return fmt.Errorf("add dns udp redirect: %w", err)
	}

	// Redirect TCP port 53 to our resolver
	if err := ipt.AppendUnique("nat", dnsChainName,
		"-p", "tcp", "--dport", "53",
		"-j", "DNAT", "--to-destination", dest); err != nil {
		return fmt.Errorf("add dns tcp redirect: %w", err)
	}

	// Jump from OUTPUT to our chain
	if err := ipt.Insert("nat", "OUTPUT", 1, "-j", dnsChainName); err != nil {
		return fmt.Errorf("add dns nat jump: %w", err)
	}

	return nil
}

func (d *DNSNAT) Disable() error {
	var errs []error
	if err := d.disableFamily(d.ipt4); err != nil {
		errs = append(errs, fmt.Errorf("iptables: %w", err))
	}
	if err := d.disableFamily(d.ipt6); err != nil {
		errs = append(errs, fmt.Errorf("ip6tables: %w", err))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%v", errs)
	}
	return nil
}

func (d *DNSNAT) disableFamily(ipt *iptables.IPTables) error {
	if err := ipt.DeleteIfExists("nat", "OUTPUT", "-j", dnsChainName); err != nil {
		return fmt.Errorf("remove dns nat jump: %w", err)
	}
	if err := ipt.ClearAndDeleteChain("nat", dnsChainName); err != nil {
		return fmt.Errorf("remove dns nat chain: %w", err)
	}
	return nil
}

func splitHostPort(addr string) (string, string) {
	idx := strings.LastIndex(addr, ":")
	if idx < 0 {
		return addr, ""
	}
	return addr[:idx], addr[idx+1:]
}
