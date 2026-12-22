package procmon

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

type InodeCache struct {
	mu       sync.RWMutex
	inodePID map[uint64]int32
	procInfo map[int32]*core.ProcessInfo
	stopCh   chan struct{}
}

func NewInodeCache() *InodeCache {
	c := &InodeCache{
		inodePID: make(map[uint64]int32),
		procInfo: make(map[int32]*core.ProcessInfo),
		stopCh:   make(chan struct{}),
	}
	c.refresh()
	return c
}

func (c *InodeCache) Start(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				c.refresh()
			case <-c.stopCh:
				return
			}
		}
	}()
}

func (c *InodeCache) Stop() {
	close(c.stopCh)
}

func (c *InodeCache) LookupPID(inode uint64) (int32, bool) {
	c.mu.RLock()
	pid, ok := c.inodePID[inode]
	c.mu.RUnlock()
	return pid, ok
}

func (c *InodeCache) LookupProcess(pid int32) *core.ProcessInfo {
	c.mu.RLock()
	info := c.procInfo[pid]
	c.mu.RUnlock()
	return info
}

func (c *InodeCache) refresh() {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}

	newInodes := make(map[uint64]int32, len(c.inodePID))
	newProcs := make(map[int32]*core.ProcessInfo, len(c.procInfo))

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

		if pid < 0 || pid > math.MaxInt32 {
			continue
		}
		pid32 := int32(pid)
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdPath, fd.Name()))
			if err != nil {
				continue
			}
			if len(link) < 9 || link[:8] != "socket:[" {
				continue
			}
			inode, err := strconv.ParseUint(link[8:len(link)-1], 10, 64)
			if err != nil {
				continue
			}
			newInodes[inode] = pid32
		}

		// Cache process info — reuse existing if PID unchanged
		c.mu.RLock()
		existing := c.procInfo[pid32]
		c.mu.RUnlock()
		if existing != nil {
			newProcs[pid32] = existing
		} else {
			if info, err := Lookup(pid32); err == nil {
				newProcs[pid32] = info
			}
		}
	}

	c.mu.Lock()
	c.inodePID = newInodes
	c.procInfo = newProcs
	c.mu.Unlock()
}
