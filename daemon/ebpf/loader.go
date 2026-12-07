package ebpf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/perf"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type Event struct {
	PID        uint32
	UID        uint32
	SockCookie uint64
	Protocol   uint8
	SrcIP      uint32
	DstIP      uint32
	SrcPort    uint16
	DstPort    uint16
	Comm       [16]byte
}

type connKey struct {
	SrcIP   uint32
	SrcPort uint16
	DstIP   uint32
	DstPort uint16
}

type Tracker struct {
	log        *logger.Logger
	collection *ebpf.Collection
	links      []link.Link
	reader     *perf.Reader
	done       chan struct{}
	wg         sync.WaitGroup

	mu        sync.RWMutex
	pidCache  map[uint64]uint32  // socket cookie -> PID
	connCache map[connKey]uint32 // connection tuple -> PID
}

func NewTracker(log *logger.Logger) *Tracker {
	return &Tracker{
		log:       log,
		done:      make(chan struct{}),
		pidCache:  make(map[uint64]uint32),
		connCache: make(map[connKey]uint32),
	}
}

func (t *Tracker) Start(bpfObjPath string) error {
	if _, err := os.Stat(bpfObjPath); err != nil {
		return fmt.Errorf("BPF object not found at %s: %w", bpfObjPath, err)
	}

	spec, err := ebpf.LoadCollectionSpec(bpfObjPath)
	if err != nil {
		return fmt.Errorf("load BPF spec: %w", err)
	}

	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("create BPF collection: %w", err)
	}
	t.collection = coll

	if prog, ok := coll.Programs["kprobe_tcp_v4_connect"]; ok {
		l, err := link.Kprobe("tcp_v4_connect", prog, nil)
		if err != nil {
			t.log.Warn("attach tcp_v4_connect kprobe: %v", err)
		} else {
			t.links = append(t.links, l)
			t.log.Info("eBPF: attached kprobe/tcp_v4_connect")
		}
	}

	if prog, ok := coll.Programs["kprobe_udp_sendmsg"]; ok {
		l, err := link.Kprobe("udp_sendmsg", prog, nil)
		if err != nil {
			t.log.Warn("attach udp_sendmsg kprobe: %v", err)
		} else {
			t.links = append(t.links, l)
			t.log.Info("eBPF: attached kprobe/udp_sendmsg")
		}
	}

	eventsMap, ok := coll.Maps["events"]
	if !ok {
		return errors.New("events perf map not found in BPF object")
	}

	reader, err := perf.NewReader(eventsMap, os.Getpagesize()*256)
	if err != nil {
		return fmt.Errorf("create perf reader: %w", err)
	}
	t.reader = reader

	t.wg.Add(1)
	go t.readEvents()

	t.log.Info("eBPF process tracker active")
	return nil
}

func (t *Tracker) Stop() {
	close(t.done)
	if t.reader != nil {
		t.reader.Close()
	}
	for _, l := range t.links {
		l.Close()
	}
	if t.collection != nil {
		t.collection.Close()
	}
	t.wg.Wait()
}

func (t *Tracker) LookupPID(sockCookie uint64) (uint32, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	pid, ok := t.pidCache[sockCookie]
	return pid, ok
}

func (t *Tracker) LookupByConn(srcIP, dstIP uint32, srcPort, dstPort uint16) (uint32, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	pid, ok := t.connCache[connKey{SrcIP: srcIP, SrcPort: srcPort, DstIP: dstIP, DstPort: dstPort}]
	return pid, ok
}

func (t *Tracker) readEvents() {
	defer t.wg.Done()

	for {
		select {
		case <-t.done:
			return
		default:
		}

		record, err := t.reader.Read()
		if err != nil {
			select {
			case <-t.done:
				return
			default:
				continue
			}
		}

		if record.LostSamples > 0 {
			t.log.Warn("eBPF: lost %d samples", record.LostSamples)
			continue
		}

		var evt Event
		if err := binary.Read(bytes.NewReader(record.RawSample), binary.LittleEndian, &evt); err != nil {
			continue
		}

		t.mu.Lock()
		t.pidCache[evt.SockCookie] = evt.PID
		key := connKey{SrcIP: evt.SrcIP, SrcPort: evt.SrcPort, DstIP: evt.DstIP, DstPort: evt.DstPort}
		t.connCache[key] = evt.PID
		if len(t.pidCache) > 100000 {
			for k := range t.pidCache {
				delete(t.pidCache, k)
				if len(t.pidCache) <= 80000 {
					break
				}
			}
		}
		if len(t.connCache) > 100000 {
			for k := range t.connCache {
				delete(t.connCache, k)
				if len(t.connCache) <= 80000 {
					break
				}
			}
		}
		t.mu.Unlock()

		t.log.Debug("eBPF: pid=%d comm=%s proto=%d cookie=%d",
			evt.PID, commToString(evt.Comm), evt.Protocol, evt.SockCookie)
	}
}

func commToString(comm [16]byte) string {
	n := bytes.IndexByte(comm[:], 0)
	if n < 0 {
		n = 16
	}
	return string(comm[:n])
}

var _ = unsafe.Sizeof(Event{})
