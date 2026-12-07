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

type Tracker struct {
	mu      sync.RWMutex
	domains map[string]*Record // IP -> domain record
	done    chan struct{}
}

func NewTracker() *Tracker {
	t := &Tracker{
		domains: make(map[string]*Record),
		done:    make(chan struct{}),
	}
	go t.cleanupLoop()
	return t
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
	t.mu.Lock()
	defer t.mu.Unlock()

	ttlDur := time.Duration(ttl) * time.Second
	if ttlDur < minTTL {
		ttlDur = minTTL
	}

	rec := &Record{Domain: domain, IPs: ips, ExpiresAt: time.Now().Add(ttlDur)}
	for _, ip := range ips {
		t.domains[ip] = rec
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
