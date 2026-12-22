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
	ipt4     *iptables.IPTables
	ipt6     *iptables.IPTables
	queueNum uint16
}

func NewIPTables(queueNum uint16) (*IPTables, error) {
	ipt4, err := iptables.New()
	if err != nil {
		return nil, fmt.Errorf("init iptables: %w", err)
	}
	ipt6, err := iptables.New(iptables.IPFamily(iptables.ProtocolIPv6))
	if err != nil {
		return nil, fmt.Errorf("init ip6tables: %w", err)
	}
	return &IPTables{ipt4: ipt4, ipt6: ipt6, queueNum: queueNum}, nil
}

func (f *IPTables) Enable() error {
	if err := f.enableFamily(f.ipt4, f.queueNum); err != nil {
		return fmt.Errorf("iptables: %w", err)
	}
	if err := f.enableFamily(f.ipt6, f.queueNum+1); err != nil {
		return fmt.Errorf("ip6tables: %w", err)
	}
	return nil
}

func (f *IPTables) enableFamily(ipt *iptables.IPTables, queueNum uint16) error {
	exists, err := ipt.ChainExists(table, chainName)
	if err != nil {
		return fmt.Errorf("check chain: %w", err)
	}
	if !exists {
		if err := ipt.NewChain(table, chainName); err != nil {
			return fmt.Errorf("create chain: %w", err)
		}
	}

	queueStr := strconv.Itoa(int(queueNum))

	if err := ipt.AppendUnique(table, chainName, "-m", "conntrack", "--ctstate", "NEW", "-j", "NFQUEUE", "--queue-num", queueStr, "--queue-bypass"); err != nil {
		return fmt.Errorf("add nfqueue rule: %w", err)
	}

	if err := ipt.Insert(table, "OUTPUT", 1, "-j", chainName); err != nil {
		return fmt.Errorf("add jump rule: %w", err)
	}

	return nil
}

func (f *IPTables) Disable() error {
	var errs []error
	if err := f.disableFamily(f.ipt4); err != nil {
		errs = append(errs, fmt.Errorf("iptables: %w", err))
	}
	if err := f.disableFamily(f.ipt6); err != nil {
		errs = append(errs, fmt.Errorf("ip6tables: %w", err))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%v", errs)
	}
	return nil
}

func (f *IPTables) disableFamily(ipt *iptables.IPTables) error {
	if err := ipt.DeleteIfExists(table, "OUTPUT", "-j", chainName); err != nil {
		return fmt.Errorf("remove jump rule: %w", err)
	}
	if err := ipt.ClearAndDeleteChain(table, chainName); err != nil {
		return fmt.Errorf("remove chain: %w", err)
	}
	return nil
}

func (f *IPTables) Name() string {
	return "iptables"
}
