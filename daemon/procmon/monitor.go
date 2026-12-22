package procmon

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

func Lookup(pid int32) (*core.ProcessInfo, error) {
	proc := fmt.Sprintf("/proc/%d", pid)

	info := &core.ProcessInfo{PID: pid}

	exe, err := os.Readlink(proc + "/exe")
	if err == nil {
		info.Path = exe
	}

	cmdlineBytes, _ := os.ReadFile(proc + "/cmdline")
	if len(cmdlineBytes) > 0 {
		cmdline := strings.ReplaceAll(string(cmdlineBytes), "\x00", " ")
		info.CmdLine = strings.TrimSpace(cmdline)
	}

	comm, _ := os.ReadFile(proc + "/comm")
	if len(comm) > 0 {
		info.Comm = strings.TrimSpace(string(comm))
	}

	// Fall back to /proc/{pid}/status Name field when comm is empty
	if info.Comm == "" {
		if name := readStatusName(proc + "/status"); name != "" {
			info.Comm = name
		}
	}

	// For Snap apps: resolve the real path through the mount namespace
	if info.Path == "" && info.Comm != "" {
		info.Path = resolveSnapPath(proc, info.Comm)
	}

	if info.Path == "" && info.Comm == "" && info.CmdLine == "" {
		return nil, fmt.Errorf("no process info for pid %d", pid)
	}

	return info, nil
}

func readStatusName(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "Name:\t") {
			return strings.TrimSpace(line[6:])
		}
	}
	return ""
}

// resolveSnapPath tries to find the real binary path for Snap-confined processes.
// Snap apps have /proc/{pid}/exe pointing into /snap/<name>/<rev>/... but readlink
// may fail due to mount namespace restrictions. We check /proc/{pid}/root to find
// the snap mount and reconstruct the path.
func resolveSnapPath(proc, comm string) string {
	root, err := os.Readlink(proc + "/root")
	if err != nil {
		return ""
	}
	if !strings.HasPrefix(root, "/snap/") {
		return ""
	}
	// root is e.g. /snap/firefox/5678 — the comm is the binary name
	return root + "/usr/bin/" + comm
}
