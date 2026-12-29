package dns

import (
	"strings"
	"testing"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

func TestBlocklistExactMatch(t *testing.T) {
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	bl.mu.Lock()
	bl.domains["ads.example.com"] = true
	bl.domains["tracker.net"] = true
	bl.mu.Unlock()

	if !bl.IsBlocked("ads.example.com") {
		t.Error("expected ads.example.com to be blocked")
	}
	if !bl.IsBlocked("tracker.net") {
		t.Error("expected tracker.net to be blocked")
	}
	if bl.IsBlocked("safe.example.com") {
		t.Error("expected safe.example.com to not be blocked")
	}
}

func TestBlocklistWildcard(t *testing.T) {
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	bl.mu.Lock()
	bl.domains["doubleclick.net"] = true
	bl.mu.Unlock()

	if !bl.IsBlocked("ads.doubleclick.net") {
		t.Error("expected subdomain to be blocked by parent")
	}
	if !bl.IsBlocked("sub.ads.doubleclick.net") {
		t.Error("expected deep subdomain to be blocked by parent")
	}
}

func TestBlocklistAllowlist(t *testing.T) {
	bl := NewBlocklist(BlocklistConfig{
		Enabled:   true,
		Allowlist: []string{"safe.ads.example.com"},
	}, logger.New("error"))
	bl.mu.Lock()
	bl.domains["ads.example.com"] = true
	bl.mu.Unlock()

	if bl.IsBlocked("safe.ads.example.com") {
		t.Error("expected allowlisted domain to not be blocked")
	}
	if !bl.IsBlocked("other.ads.example.com") {
		t.Error("expected non-allowlisted subdomain to be blocked")
	}
}

func TestBlocklistTrailingDot(t *testing.T) {
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	bl.mu.Lock()
	bl.domains["ads.example.com"] = true
	bl.mu.Unlock()

	if !bl.IsBlocked("ads.example.com.") {
		t.Error("expected trailing dot domain to be blocked")
	}
}

func TestParseHostsFormat(t *testing.T) {
	input := `# Comment
0.0.0.0 ads.example.com
127.0.0.1 tracker.net
# Another comment
0.0.0.0 malware.site.org
`
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	count := bl.parseList(strings.NewReader(input), "hosts")
	if count != 3 {
		t.Errorf("expected 3 domains parsed, got %d", count)
	}
	if !bl.IsBlocked("ads.example.com") {
		t.Error("expected ads.example.com blocked after hosts parse")
	}
}

func TestParseDomainFormat(t *testing.T) {
	input := `# domains list
ads.example.com
tracker.net
malware.org
`
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	count := bl.parseList(strings.NewReader(input), "domains")
	if count != 3 {
		t.Errorf("expected 3 domains parsed, got %d", count)
	}
}

func TestParseAdblockFormat(t *testing.T) {
	input := `! Adblock filter list
||ads.example.com^
||tracker.net^$third-party
||malware.org^
! Comment
@@||safe.example.com^
`
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	count := bl.parseList(strings.NewReader(input), "adblock")
	if count != 3 {
		t.Errorf("expected 3 domains parsed (excluding exceptions), got %d", count)
	}
}

func TestBlocklistStats(t *testing.T) {
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	bl.mu.Lock()
	bl.domains["a.com"] = true
	bl.domains["b.com"] = true
	bl.mu.Unlock()

	bl.IncrementBlocked()
	bl.IncrementBlocked()

	stats := bl.Stats()
	if stats.TotalBlocked != 2 {
		t.Errorf("expected 2 blocked, got %d", stats.TotalBlocked)
	}
	if bl.DomainCount() != 2 {
		t.Errorf("expected 2 domain count, got %d", bl.DomainCount())
	}
}

func TestBlocklistSearch(t *testing.T) {
	bl := NewBlocklist(BlocklistConfig{Enabled: true}, logger.New("error"))
	bl.mu.Lock()
	bl.domains["ads.example.com"] = true
	bl.domains["ads.other.com"] = true
	bl.domains["safe.example.com"] = true
	bl.mu.Unlock()

	results := bl.SearchDomain("ads")
	if len(results) != 2 {
		t.Errorf("expected 2 search results for 'ads', got %d", len(results))
	}
}
