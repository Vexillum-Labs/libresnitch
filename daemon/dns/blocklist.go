package dns

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type BlocklistConfig struct {
	Enabled     bool             `json:"enabled"`
	ListsDir    string           `json:"lists_dir"`
	Lists       []BlocklistEntry `json:"lists"`
	Allowlist   []string         `json:"allowlist"`
	UpdateHours int              `json:"update_hours"`
}

type BlocklistEntry struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
	Format  string `json:"format"` // "hosts", "domains", "adblock"
}

func DefaultBlocklistConfig() BlocklistConfig {
	return BlocklistConfig{
		Enabled:     false,
		ListsDir:    "/var/lib/libresnitch/blocklists",
		UpdateHours: 24,
		Lists: []BlocklistEntry{
			{Name: "Steven Black Unified", URL: "https://raw.githubusercontent.com/StevenBlack/hosts/master/hosts", Enabled: false, Format: "hosts"},
			{Name: "Energized Basic", URL: "https://energized.pro/basic/formats/hosts.txt", Enabled: false, Format: "hosts"},
			{Name: "OISD Small", URL: "https://small.oisd.nl/domainswild", Enabled: false, Format: "domains"},
			{Name: "OISD Big", URL: "https://big.oisd.nl/domainswild", Enabled: false, Format: "domains"},
			{Name: "AdGuard DNS Filter", URL: "https://adguardteam.github.io/AdGuardSDNSFilter/Filters/filter.txt", Enabled: false, Format: "adblock"},
			{Name: "Malware Domain List", URL: "https://raw.githubusercontent.com/RPiList/specials/master/Blocklisten/malware", Enabled: false, Format: "domains"},
			{Name: "Phishing Army", URL: "https://phishing.army/download/phishing_army_blocklist.txt", Enabled: false, Format: "domains"},
		},
	}
}

type Blocklist struct {
	mu        sync.RWMutex
	domains   map[string]bool
	allowlist map[string]bool
	cfg       BlocklistConfig
	log       *logger.Logger
	stats     BlocklistStats
	done      chan struct{}
}

type BlocklistStats struct {
	TotalDomains int
	TotalBlocked uint64
	ActiveLists  int
	LastUpdate   time.Time
}

func NewBlocklist(cfg BlocklistConfig, log *logger.Logger) *Blocklist {
	b := &Blocklist{
		domains:   make(map[string]bool),
		allowlist: make(map[string]bool),
		cfg:       cfg,
		log:       log,
		done:      make(chan struct{}),
	}
	for _, d := range cfg.Allowlist {
		b.allowlist[strings.ToLower(strings.TrimSpace(d))] = true
	}
	return b
}

func (b *Blocklist) Load() error {
	if !b.cfg.Enabled {
		return nil
	}

	if err := os.MkdirAll(b.cfg.ListsDir, 0755); err != nil {
		return fmt.Errorf("create blocklist dir: %w", err)
	}

	var totalDomains int
	var activeLists int

	for _, entry := range b.cfg.Lists {
		if !entry.Enabled {
			continue
		}

		localPath := filepath.Join(b.cfg.ListsDir, sanitizeFilename(entry.Name)+".txt")

		// Try loading from local cache first
		f, err := os.Open(localPath)
		if err != nil {
			b.log.Info("Blocklist %q not cached, downloading...", entry.Name)
			if err := b.downloadList(entry, localPath); err != nil {
				b.log.Warn("Failed to download blocklist %q: %v", entry.Name, err)
				continue
			}
			f, err = os.Open(localPath)
			if err != nil {
				continue
			}
		}

		count := b.parseList(f, entry.Format)
		f.Close()
		totalDomains += count
		activeLists++
		b.log.Info("Loaded blocklist %q: %d domains", entry.Name, count)
	}

	b.mu.Lock()
	b.stats.TotalDomains = len(b.domains)
	b.stats.ActiveLists = activeLists
	b.stats.LastUpdate = time.Now()
	b.mu.Unlock()

	b.log.Info("Blocklists loaded: %d unique domains from %d lists", len(b.domains), activeLists)
	return nil
}

func (b *Blocklist) StartUpdateLoop() {
	if b.cfg.UpdateHours <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Duration(b.cfg.UpdateHours) * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-b.done:
				return
			case <-ticker.C:
				b.log.Info("Updating blocklists...")
				b.updateAll()
			}
		}
	}()
}

func (b *Blocklist) Stop() {
	close(b.done)
}

func (b *Blocklist) IsBlocked(domain string) bool {
	domain = strings.ToLower(domain)
	if domain == "" {
		return false
	}
	// Strip trailing dot
	if domain[len(domain)-1] == '.' {
		domain = domain[:len(domain)-1]
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	// Check allowlist first
	if b.allowlist[domain] {
		return false
	}

	// Check exact match
	if b.domains[domain] {
		return true
	}

	// Check parent domains for wildcard matching
	parts := strings.Split(domain, ".")
	for i := 1; i < len(parts); i++ {
		parent := strings.Join(parts[i:], ".")
		if b.domains[parent] {
			// Check if parent is in allowlist
			if b.allowlist[parent] {
				return false
			}
			return true
		}
	}

	return false
}

func (b *Blocklist) IncrementBlocked() {
	b.mu.Lock()
	b.stats.TotalBlocked++
	b.mu.Unlock()
}

func (b *Blocklist) Stats() BlocklistStats {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.stats
}

func (b *Blocklist) DomainCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.domains)
}

func (b *Blocklist) SearchDomain(query string) []string {
	query = strings.ToLower(query)
	b.mu.RLock()
	defer b.mu.RUnlock()

	var results []string
	for d := range b.domains {
		if strings.Contains(d, query) {
			results = append(results, d)
			if len(results) >= 50 {
				break
			}
		}
	}
	return results
}

func (b *Blocklist) parseList(r io.Reader, format string) int {
	scanner := bufio.NewScanner(r)
	count := 0

	b.mu.Lock()
	defer b.mu.Unlock()

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}

		var domain string
		switch format {
		case "hosts":
			domain = parseHostsLine(line)
		case "domains":
			domain = line
		case "adblock":
			domain = parseAdblockLine(line)
		default:
			domain = parseHostsLine(line)
			if domain == "" {
				domain = line
			}
		}

		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain != "" && domain != "localhost" && strings.Contains(domain, ".") {
			b.domains[domain] = true
			count++
		}
	}
	return count
}

func parseHostsLine(line string) string {
	// Format: 0.0.0.0 domain.com or 127.0.0.1 domain.com
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return ""
	}
	if fields[0] == "0.0.0.0" || fields[0] == "127.0.0.1" {
		return fields[1]
	}
	return ""
}

func parseAdblockLine(line string) string {
	// Format: ||domain.com^
	if !strings.HasPrefix(line, "||") {
		return ""
	}
	line = strings.TrimPrefix(line, "||")
	if idx := strings.IndexByte(line, '^'); idx >= 0 {
		line = line[:idx]
	}
	if idx := strings.IndexByte(line, '$'); idx >= 0 {
		line = line[:idx]
	}
	return line
}

func (b *Blocklist) downloadList(entry BlocklistEntry, destPath string) error {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(entry.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(f, io.LimitReader(resp.Body, 100*1024*1024))
	return err
}

func (b *Blocklist) updateAll() {
	for _, entry := range b.cfg.Lists {
		if !entry.Enabled {
			continue
		}
		localPath := filepath.Join(b.cfg.ListsDir, sanitizeFilename(entry.Name)+".txt")
		if err := b.downloadList(entry, localPath); err != nil {
			b.log.Warn("Failed to update blocklist %q: %v", entry.Name, err)
			continue
		}
		f, err := os.Open(localPath)
		if err != nil {
			continue
		}
		b.parseList(f, entry.Format)
		f.Close()
	}

	b.mu.Lock()
	b.stats.TotalDomains = len(b.domains)
	b.stats.LastUpdate = time.Now()
	b.mu.Unlock()

	b.log.Info("Blocklists updated: %d unique domains", len(b.domains))
}

func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer(
		" ", "_", "/", "_", "\\", "_",
		":", "_", "*", "_", "?", "_",
		"\"", "_", "<", "_", ">", "_",
		"|", "_",
	)
	return replacer.Replace(name)
}
