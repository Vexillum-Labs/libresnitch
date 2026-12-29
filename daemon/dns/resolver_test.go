package dns

import (
	"testing"
	"time"

	"github.com/miekg/dns"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type mockUpstream struct {
	resp *dns.Msg
	rtt  time.Duration
	err  error
}

func (m *mockUpstream) Exchange(req *dns.Msg) (*dns.Msg, time.Duration, error) {
	if m.err != nil {
		return nil, 0, m.err
	}
	resp := m.resp.Copy()
	resp.SetReply(req)
	return resp, m.rtt, nil
}

func (m *mockUpstream) Name() string {
	return "mock"
}

func TestResolverConfig(t *testing.T) {
	cfg := DefaultResolverConfig()
	if cfg.Protocol != "doh" {
		t.Errorf("expected default protocol 'doh', got %q", cfg.Protocol)
	}
	if cfg.ListenAddr != "127.0.0.53:53" {
		t.Errorf("expected default listen addr '127.0.0.53:53', got %q", cfg.ListenAddr)
	}
	if cfg.Enabled {
		t.Error("expected resolver disabled by default")
	}
}

func TestResolverFeedsTracker(t *testing.T) {
	tracker := NewTracker()
	defer tracker.Stop()
	log := logger.New("error")

	cfg := ResolverConfig{
		Enabled:    true,
		ListenAddr: "127.0.0.1:15353",
		Protocol:   "plain",
		Upstream:   "127.0.0.1:15353",
	}

	resolver, err := NewResolver(cfg, tracker, log)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}

	// Build a mock DNS response
	resp := new(dns.Msg)
	resp.Answer = append(resp.Answer, &dns.A{
		Hdr: dns.RR_Header{Name: "example.com.", Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 300},
		A:   []byte{93, 184, 216, 34},
	})

	req := new(dns.Msg)
	req.SetQuestion("example.com.", dns.TypeA)

	resolver.feedTracker(req, resp, 42*time.Millisecond)

	resolved := tracker.Resolve("93.184.216.34")
	if resolved != "example.com" {
		t.Errorf("expected tracker to resolve 93.184.216.34 to 'example.com', got %q", resolved)
	}

	history := tracker.GetHistory(1)
	if len(history) == 0 {
		t.Fatal("expected tracker history entry")
	}
	if history[0].LatencyMs < 40 || history[0].LatencyMs > 50 {
		t.Errorf("expected latency ~42ms, got %.2fms", history[0].LatencyMs)
	}
}

func TestDoHClientName(t *testing.T) {
	c := NewDoHClient("https://dns.example.com/dns-query", logger.New("error"))
	if c.Name() != "DoH(https://dns.example.com/dns-query)" {
		t.Errorf("unexpected name: %s", c.Name())
	}
}

func TestDoTClientName(t *testing.T) {
	c := NewDoTClient("1.1.1.1:853", logger.New("error"))
	if c.Name() != "DoT(1.1.1.1:853)" {
		t.Errorf("unexpected name: %s", c.Name())
	}
}

func TestPlainClientName(t *testing.T) {
	c := NewPlainClient("1.1.1.1:53", logger.New("error"))
	if c.Name() != "Plain(1.1.1.1:53)" {
		t.Errorf("unexpected name: %s", c.Name())
	}
}
