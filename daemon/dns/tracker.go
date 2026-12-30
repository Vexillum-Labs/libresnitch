package dns

import (
	"sync"
	"time"
)

const minTTL = 60 * time.Second

type Record struct {
	Domain    string
	IPs       []string
	ExpiresAt time.Time
}

type QueryRecord struct {
	Domain    string
	IPs       []string
	QueryType string
	Process   string
	ProcPath  string
	TTL       uint32
	Timestamp time.Time
	LatencyMs float64
}

const maxQueryHistory = 500

type TrackCallback func(domain string, ips []string, queryType string, process, procPath string, ttl uint32, latencyMs float64)

type Tracker struct {
	mu      sync.RWMutex
	domains map[string]*Record // IP -> domain record
	done    chan struct{}

	queryMu      sync.RWMutex
	queryHistory []QueryRecord
	totalQueries uint64

	onTrack TrackCallback
}

func NewTracker() *Tracker {
	t := &Tracker{
		domains: make(map[string]*Record),
		done:    make(chan struct{}),
	}
	go t.cleanupLoop()
	return t
}

func (t *Tracker) SetOnTrack(cb TrackCallback) {
	t.onTrack = cb
}

func (t *Tracker) Stop() {
	close(t.done)
}

func (t *Tracker) Resolve(ip string) string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if r, ok := t.domains[ip]; ok {
		if time.Now().Before(r.ExpiresAt) {
			return r.Domain
		}
	}
	return ""
}

func (t *Tracker) Track(domain string, ips []string, ttl uint32) {
	t.trackWithLatency(domain, ips, ttl, 0)
}

func (t *Tracker) TrackResolved(domain string, ips []string, ttl uint32, rtt time.Duration) {
	ms := float64(rtt) / float64(time.Millisecond)
	t.trackWithLatency(domain, ips, ttl, ms)
}

func (t *Tracker) trackWithLatency(domain string, ips []string, ttl uint32, latencyMs float64) {
	t.mu.Lock()
	ttlDur := time.Duration(ttl) * time.Second
	if ttlDur < minTTL {
		ttlDur = minTTL
	}
	rec := &Record{Domain: domain, IPs: ips, ExpiresAt: time.Now().Add(ttlDur)}
	for _, ip := range ips {
		t.domains[ip] = rec
	}
	t.mu.Unlock()

	t.queryMu.Lock()
	t.totalQueries++
	t.queryHistory = append(t.queryHistory, QueryRecord{
		Domain:    domain,
		IPs:       ips,
		QueryType: "A",
		TTL:       ttl,
		Timestamp: time.Now(),
		LatencyMs: latencyMs,
	})
	if len(t.queryHistory) > maxQueryHistory {
		t.queryHistory = t.queryHistory[len(t.queryHistory)-maxQueryHistory:]
	}
	t.queryMu.Unlock()

	if t.onTrack != nil {
		t.onTrack(domain, ips, "A", "", "", ttl, latencyMs)
	}
}

func (t *Tracker) SetQueryProcess(domain, process, procPath string) {
	t.queryMu.Lock()
	defer t.queryMu.Unlock()
	for i := len(t.queryHistory) - 1; i >= 0; i-- {
		if t.queryHistory[i].Domain == domain && t.queryHistory[i].Process == "" {
			t.queryHistory[i].Process = process
			t.queryHistory[i].ProcPath = procPath
			break
		}
	}
}

func (t *Tracker) GetHistory(limit int) []QueryRecord {
	t.queryMu.RLock()
	defer t.queryMu.RUnlock()
	if limit <= 0 || limit > len(t.queryHistory) {
		limit = len(t.queryHistory)
	}
	start := len(t.queryHistory) - limit
	out := make([]QueryRecord, limit)
	copy(out, t.queryHistory[start:])
	return out
}

func (t *Tracker) TotalQueries() uint64 {
	t.queryMu.RLock()
	defer t.queryMu.RUnlock()
	return t.totalQueries
}

func (t *Tracker) SetQueryType(domain, queryType string) {
	t.queryMu.Lock()
	defer t.queryMu.Unlock()
	for i := len(t.queryHistory) - 1; i >= 0; i-- {
		if t.queryHistory[i].Domain == domain {
			t.queryHistory[i].QueryType = queryType
			return
		}
	}
}

func (t *Tracker) SetLatency(domain string, rtt time.Duration) {
	t.queryMu.Lock()
	defer t.queryMu.Unlock()
	ms := float64(rtt) / float64(time.Millisecond)
	for i := len(t.queryHistory) - 1; i >= 0; i-- {
		if t.queryHistory[i].Domain == domain && t.queryHistory[i].LatencyMs == 0 {
			t.queryHistory[i].LatencyMs = ms
			return
		}
	}
}

func (t *Tracker) cleanupLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-t.done:
			return
		case <-ticker.C:
			t.evictExpired()
		}
	}
}

func (t *Tracker) evictExpired() {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	for ip, rec := range t.domains {
		if now.After(rec.ExpiresAt) {
			delete(t.domains, ip)
		}
	}
}

func (t *Tracker) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.domains)
}
