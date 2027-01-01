package dns

import (
	"fmt"
	"sync"
	"time"

	"github.com/miekg/dns"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type ResolverConfig struct {
	Enabled    bool   `json:"enabled"`
	ListenAddr string `json:"listen_addr"`
	Protocol   string `json:"protocol"` // "doh", "dot", "plain"
	Upstream   string `json:"upstream"`
	Fallback   string `json:"fallback"`
}

func DefaultResolverConfig() ResolverConfig {
	return ResolverConfig{
		Enabled:    false,
		ListenAddr: "127.0.0.2:53",
		Protocol:   "doh",
		Upstream:   "https://cloudflare-dns.com/dns-query",
		Fallback:   "1.1.1.1:53",
	}
}

type Resolver struct {
	cfg       ResolverConfig
	tracker   *Tracker
	log       *logger.Logger
	client    Upstream
	blocklist *Blocklist

	udpServer  *dns.Server
	tcpServer  *dns.Server
	udp6Server *dns.Server
	tcp6Server *dns.Server

	mu      sync.RWMutex
	running bool
}

type Upstream interface {
	Exchange(req *dns.Msg) (*dns.Msg, time.Duration, error)
	Name() string
}

func NewResolver(cfg ResolverConfig, tracker *Tracker, log *logger.Logger) (*Resolver, error) {
	r := &Resolver{
		cfg:     cfg,
		tracker: tracker,
		log:     log,
	}

	client, err := r.buildUpstream(cfg.Protocol, cfg.Upstream)
	if err != nil {
		return nil, fmt.Errorf("build upstream: %w", err)
	}
	r.client = client
	return r, nil
}

func (r *Resolver) SetBlocklist(bl *Blocklist) {
	r.blocklist = bl
}

func (r *Resolver) Blocklist() *Blocklist {
	return r.blocklist
}

func (r *Resolver) buildUpstream(protocol, addr string) (Upstream, error) {
	switch protocol {
	case "doh":
		return NewDoHClient(addr, r.log), nil
	case "dot":
		return NewDoTClient(addr, r.log), nil
	case "plain":
		return NewPlainClient(addr, r.log), nil
	default:
		return nil, fmt.Errorf("unsupported DNS protocol: %s", protocol)
	}
}

func (r *Resolver) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.running {
		return fmt.Errorf("resolver already running")
	}

	mux := dns.NewServeMux()
	mux.HandleFunc(".", r.handleQuery)

	r.udpServer = &dns.Server{
		Addr:    r.cfg.ListenAddr,
		Net:     "udp",
		Handler: mux,
	}
	r.tcpServer = &dns.Server{
		Addr:    r.cfg.ListenAddr,
		Net:     "tcp",
		Handler: mux,
	}

	errCh := make(chan error, 2)
	go func() { errCh <- r.udpServer.ListenAndServe() }()
	go func() { errCh <- r.tcpServer.ListenAndServe() }()

	// Give servers a moment to bind
	time.Sleep(50 * time.Millisecond)

	select {
	case err := <-errCh:
		return fmt.Errorf("dns server failed: %w", err)
	default:
	}

	r.running = true
	r.log.Info("DNS resolver listening on %s (upstream: %s via %s)", r.cfg.ListenAddr, r.cfg.Upstream, r.cfg.Protocol)
	return nil
}

// StartIPv6 starts additional IPv6 listeners so ip6tables DNAT has
// something to answer on. Call after Start succeeds.
func (r *Resolver) StartIPv6(addr string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running {
		return
	}

	mux := dns.NewServeMux()
	mux.HandleFunc(".", r.handleQuery)

	r.udp6Server = &dns.Server{Addr: addr, Net: "udp", Handler: mux}
	r.tcp6Server = &dns.Server{Addr: addr, Net: "tcp", Handler: mux}

	go func() {
		if err := r.udp6Server.ListenAndServe(); err != nil {
			r.log.Warn("IPv6 DNS UDP listener failed: %v", err)
		}
	}()
	go func() {
		if err := r.tcp6Server.ListenAndServe(); err != nil {
			r.log.Warn("IPv6 DNS TCP listener failed: %v", err)
		}
	}()

	r.log.Info("DNS resolver also listening on %s (IPv6)", addr)
}

func (r *Resolver) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running {
		return
	}

	if r.udpServer != nil {
		r.udpServer.Shutdown()
	}
	if r.tcpServer != nil {
		r.tcpServer.Shutdown()
	}
	if r.udp6Server != nil {
		r.udp6Server.Shutdown()
	}
	if r.tcp6Server != nil {
		r.tcp6Server.Shutdown()
	}
	r.running = false
	r.log.Info("DNS resolver stopped")
}

func (r *Resolver) Running() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.running
}

func (r *Resolver) Config() ResolverConfig {
	return r.cfg
}

func (r *Resolver) handleQuery(w dns.ResponseWriter, req *dns.Msg) {
	if len(req.Question) == 0 {
		dns.HandleFailed(w, req)
		return
	}

	// Check blocklist before forwarding
	if r.blocklist != nil {
		qname := req.Question[0].Name
		domain := qname
		if len(domain) > 0 && domain[len(domain)-1] == '.' {
			domain = domain[:len(domain)-1]
		}
		if r.blocklist.IsBlocked(domain) {
			r.blocklist.IncrementBlocked()
			resp := new(dns.Msg)
			resp.SetRcode(req, dns.RcodeNameError) // NXDOMAIN
			resp.RecursionAvailable = true
			w.WriteMsg(resp)
			r.log.Debug("DNS blocked: %s", domain)
			return
		}
	}

	resp, rtt, err := r.client.Exchange(req)
	if err != nil {
		r.log.Debug("upstream query failed (%s), trying fallback: %v", r.client.Name(), err)
		resp, rtt, err = r.exchangeFallback(req)
		if err != nil {
			r.log.Warn("DNS query failed (all upstreams): %v", err)
			dns.HandleFailed(w, req)
			return
		}
	}

	resp.SetReply(req)
	resp.RecursionAvailable = true

	r.feedTracker(req, resp, rtt)

	w.WriteMsg(resp)
}

func (r *Resolver) exchangeFallback(req *dns.Msg) (*dns.Msg, time.Duration, error) {
	if r.cfg.Fallback == "" {
		return nil, 0, fmt.Errorf("no fallback configured")
	}
	c := new(dns.Client)
	c.Timeout = 5 * time.Second
	return c.Exchange(req, r.cfg.Fallback)
}

func (r *Resolver) feedTracker(req, resp *dns.Msg, rtt time.Duration) {
	if len(req.Question) == 0 {
		return
	}

	qname := req.Question[0].Name
	domain := qname
	if len(domain) > 0 && domain[len(domain)-1] == '.' {
		domain = domain[:len(domain)-1]
	}

	var ips []string
	var ttl uint32
	queryType := dns.TypeToString[req.Question[0].Qtype]

	for _, answer := range resp.Answer {
		switch rr := answer.(type) {
		case *dns.A:
			ips = append(ips, rr.A.String())
			ttl = rr.Hdr.Ttl
		case *dns.AAAA:
			ips = append(ips, rr.AAAA.String())
			ttl = rr.Hdr.Ttl
		}
	}

	if len(ips) > 0 {
		r.tracker.TrackResolved(domain, ips, ttl, rtt)
		r.tracker.SetQueryType(domain, queryType)
		r.log.Debug("DNS resolved: %s -> %v (%s, %s, TTL %d)", domain, ips, queryType, rtt, ttl)
	}
}
