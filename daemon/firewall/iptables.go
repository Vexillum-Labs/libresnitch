package firewall

import (
	"fmt"
	"strconv"

	"github.com/coreos/go-iptables/iptables"
)

const (
	chainName = "LIBRESNITCH"
	table     = "filter"
)

type IPTables struct {
	ipt      *iptables.IPTables
	queueNum uint16
}

func NewIPTables(queueNum uint16) (*IPTables, error) {
	ipt, err := iptables.New()
	if err != nil {
		return nil, fmt.Errorf("init iptables: %w", err)
	}
	return &IPTables{ipt: ipt, queueNum: queueNum}, nil
}

func (f *IPTables) Enable() error {
	exists, err := f.ipt.ChainExists(table, chainName)
	if err != nil {
		return fmt.Errorf("check chain: %w", err)
	}
	if !exists {
		if err := f.ipt.NewChain(table, chainName); err != nil {
			return fmt.Errorf("create chain: %w", err)
		}
	}

	queueStr := strconv.Itoa(int(f.queueNum))

	if err := f.ipt.AppendUnique(table, chainName, "-m", "conntrack", "--ctstate", "NEW", "-j", "NFQUEUE", "--queue-num", queueStr, "--queue-bypass"); err != nil {
		return fmt.Errorf("add nfqueue rule: %w", err)
	}

	if err := f.ipt.AppendUnique(table, "OUTPUT", "-j", chainName); err != nil {
		return fmt.Errorf("add jump rule: %w", err)
	}

	return nil
}

func (f *IPTables) Disable() error {
	if err := f.ipt.DeleteIfExists(table, "OUTPUT", "-j", chainName); err != nil {
		return fmt.Errorf("remove jump rule: %w", err)
	}
	if err := f.ipt.ClearAndDeleteChain(table, chainName); err != nil {
		return fmt.Errorf("remove chain: %w", err)
	}
	return nil
}

func (f *IPTables) Name() string {
	return "iptables"
}
