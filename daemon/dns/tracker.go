package dns

import "sync"

type Record struct {
	Domain string
	IPs    []string
	TTL    uint32
}

type Tracker struct {
	mu      sync.RWMutex
	domains map[string]*Record // IP -> domain record
}

func NewTracker() *Tracker {
	return &Tracker{
		domains: make(map[string]*Record),
	}
}

func (t *Tracker) Resolve(ip string) string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if r, ok := t.domains[ip]; ok {
		return r.Domain
	}
	return ""
}

func (t *Tracker) Track(domain string, ips []string, ttl uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()

	rec := &Record{Domain: domain, IPs: ips, TTL: ttl}
	for _, ip := range ips {
		t.domains[ip] = rec
	}
}
