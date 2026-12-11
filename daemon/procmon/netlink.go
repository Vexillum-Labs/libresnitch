package procmon

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

var globalCache *InodeCache

func SetCache(c *InodeCache) {
	globalCache = c
}

func FindPID(conn *core.Connection) (int32, error) {
	pid, err := findPIDOnce(conn)
	if err == nil {
		return pid, nil
	}

	// Graduated retries — the socket may not be visible in /proc/net
	// yet when NFQueue delivers the packet.
	for _, delay := range []time.Duration{3 * time.Millisecond, 10 * time.Millisecond, 25 * time.Millisecond} {
		time.Sleep(delay)
		pid, err = findPIDOnce(conn)
		if err == nil {
			return pid, nil
		}
	}
	return 0, err
}

func findPIDOnce(conn *core.Connection) (int32, error) {
	proto := "tcp"
	if conn.Protocol == core.UDP {
		proto = "udp"
	}

	isV6 := conn.SrcIP.To4() == nil

	var inode uint64
	var err error

	if isV6 {
		inode, err = findSocketInode6(proto+"6", conn.SrcIP, conn.SrcPort)
	} else {
		// Try IPv4 first
		inode, err = findSocketInode(proto, conn.SrcIP, conn.SrcPort)

		// Fall back to IPv6 (dual-stack sockets show IPv4-mapped addresses
		// in /proc/net/tcp6 as ::ffff:x.x.x.x)
		if inode == 0 {
			mapped := net.IP(append([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff}, conn.SrcIP.To4()...))
			inode, err = findSocketInode6(proto+"6", mapped, conn.SrcPort)
		}

		// Also try wildcard bind (0.0.0.0) — servers listening on all
		// interfaces appear with 00000000 as local address
		if inode == 0 {
			inode, _ = findSocketInode(proto, net.IPv4zero, conn.SrcPort)
		}
		if inode == 0 {
			wildcard := net.IPv6zero
			inode, _ = findSocketInode6(proto+"6", wildcard, conn.SrcPort)
		}
	}
	if err != nil && inode == 0 {
		return 0, err
	}
	if inode == 0 {
		return 0, fmt.Errorf("no inode found for %s %s:%d", proto, conn.SrcIP, conn.SrcPort)
	}

	pid, err := findPIDByInode(inode)
	if err != nil {
		return 0, err
	}
	if pid < 0 || pid > math.MaxInt32 {
		return 0, fmt.Errorf("pid %d out of int32 range", pid)
	}

	return int32(pid), nil
}

func findSocketInode(proto string, ip net.IP, port uint16) (uint64, error) {
	path := fmt.Sprintf("/proc/net/%s", proto)
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	targetIP := ipToHex(ip.To4())
	targetPort := fmt.Sprintf("%04X", port)
	target := targetIP + ":" + targetPort

	scanner := bufio.NewScanner(f)
	scanner.Scan() // skip header
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			continue
		}
		localAddr := strings.ToUpper(fields[1])
		if localAddr == target {
			inode, err := strconv.ParseUint(fields[9], 10, 64)
			if err != nil {
				continue
			}
			return inode, nil
		}
	}

	return 0, nil
}

func findPIDByInode(inode uint64) (int, error) {
	// Fast path: use the background inode cache
	if globalCache != nil {
		if pid, ok := globalCache.LookupPID(inode); ok {
			return int(pid), nil
		}
	}

	// Slow path: scan /proc/*/fd directly
	target := fmt.Sprintf("socket:[%d]", inode)

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		fdPath := filepath.Join("/proc", entry.Name(), "fd")
		fds, err := os.ReadDir(fdPath)
		if err != nil {
			continue
		}

		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdPath, fd.Name()))
			if err != nil {
				continue
			}
			if link == target {
				return pid, nil
			}
		}
	}

	return 0, fmt.Errorf("no process found for inode %d", inode)
}

func findSocketInode6(proto string, ip net.IP, port uint16) (uint64, error) {
	path := fmt.Sprintf("/proc/net/%s", proto)
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	targetIP := ipToHex6(ip.To16())
	targetPort := fmt.Sprintf("%04X", port)
	target := targetIP + ":" + targetPort

	scanner := bufio.NewScanner(f)
	scanner.Scan() // skip header
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			continue
		}
		localAddr := strings.ToUpper(fields[1])
		if localAddr == target {
			inode, err := strconv.ParseUint(fields[9], 10, 64)
			if err != nil {
				continue
			}
			return inode, nil
		}
	}

	return 0, nil
}

func ipToHex(ip net.IP) string {
	if ip == nil || len(ip) != 4 {
		return "00000000"
	}
	n := binary.LittleEndian.Uint32(ip)
	return fmt.Sprintf("%08X", n)
}

func ipToHex6(ip net.IP) string {
	if ip == nil || len(ip) != 16 {
		return "00000000000000000000000000000000"
	}
	// /proc/net/tcp6 format: four 32-bit words in little-endian hex
	var s string
	for i := 0; i < 16; i += 4 {
		n := binary.LittleEndian.Uint32(ip[i : i+4])
		s += fmt.Sprintf("%08X", n)
	}
	return s
}
