package procmon

import (
	"fmt"
	"os"
	"strings"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

func Lookup(pid int32) (*core.ProcessInfo, error) {
	proc := fmt.Sprintf("/proc/%d", pid)

	exe, err := os.Readlink(proc + "/exe")
	if err != nil {
		return nil, fmt.Errorf("readlink exe: %w", err)
	}

	cmdlineBytes, err := os.ReadFile(proc + "/cmdline")
	if err != nil {
		return nil, fmt.Errorf("read cmdline: %w", err)
	}

	cmdline := strings.ReplaceAll(string(cmdlineBytes), "\x00", " ")
	cmdline = strings.TrimSpace(cmdline)

	comm, _ := os.ReadFile(proc + "/comm")

	return &core.ProcessInfo{
		PID:     pid,
		Path:    exe,
		Comm:    strings.TrimSpace(string(comm)),
		CmdLine: cmdline,
	}, nil
}
