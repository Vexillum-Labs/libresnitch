package tunnel

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

type PeerConfig struct {
	PublicKey           string   `json:"public_key"`
	PresharedKey        string   `json:"preshared_key,omitempty"`
	Endpoint            string   `json:"endpoint"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive int      `json:"persistent_keepalive,omitempty"`
}

type WireGuardConfig struct {
	Name       string       `json:"name"`
	PrivateKey string       `json:"private_key"`
	Address    []string     `json:"address"`
	DNS        []string     `json:"dns,omitempty"`
	MTU        int          `json:"mtu,omitempty"`
	Table      string       `json:"table,omitempty"`
	PreUp      string       `json:"pre_up,omitempty"`
	PostUp     string       `json:"post_up,omitempty"`
	PreDown    string       `json:"pre_down,omitempty"`
	PostDown   string       `json:"post_down,omitempty"`
	Peers      []PeerConfig `json:"peers"`
}

func ParseConfigFile(path string) (*WireGuardConfig, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()

	cfg, err := ParseConfig(f)
	if err != nil {
		return nil, err
	}

	base := strings.TrimSuffix(path, ".conf")
	parts := strings.Split(base, "/")
	cfg.Name = parts[len(parts)-1]
	return cfg, nil
}

func ParseConfig(r io.Reader) (*WireGuardConfig, error) {
	cfg := &WireGuardConfig{}
	var currentPeer *PeerConfig
	section := ""

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.EqualFold(line, "[Interface]") {
			section = "interface"
			currentPeer = nil
			continue
		}
		if strings.EqualFold(line, "[Peer]") {
			section = "peer"
			currentPeer = &PeerConfig{}
			cfg.Peers = append(cfg.Peers, *currentPeer)
			continue
		}

		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])

		switch section {
		case "interface":
			parseInterfaceField(cfg, key, val)
		case "peer":
			if len(cfg.Peers) > 0 {
				parsePeerField(&cfg.Peers[len(cfg.Peers)-1], key, val)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan config: %w", err)
	}

	if cfg.PrivateKey == "" {
		return nil, fmt.Errorf("missing PrivateKey in [Interface]")
	}
	if len(cfg.Peers) == 0 {
		return nil, fmt.Errorf("no [Peer] section found")
	}

	return cfg, nil
}

func parseInterfaceField(cfg *WireGuardConfig, key, val string) {
	switch strings.ToLower(key) {
	case "privatekey":
		cfg.PrivateKey = val
	case "address":
		for _, a := range strings.Split(val, ",") {
			a = strings.TrimSpace(a)
			if a != "" {
				cfg.Address = append(cfg.Address, a)
			}
		}
	case "dns":
		for _, d := range strings.Split(val, ",") {
			d = strings.TrimSpace(d)
			if d != "" {
				cfg.DNS = append(cfg.DNS, d)
			}
		}
	case "mtu":
		fmt.Sscanf(val, "%d", &cfg.MTU)
	case "table":
		cfg.Table = val
	case "preup":
		cfg.PreUp = val
	case "postup":
		cfg.PostUp = val
	case "predown":
		cfg.PreDown = val
	case "postdown":
		cfg.PostDown = val
	}
}

func parsePeerField(peer *PeerConfig, key, val string) {
	switch strings.ToLower(key) {
	case "publickey":
		peer.PublicKey = val
	case "presharedkey":
		peer.PresharedKey = val
	case "endpoint":
		peer.Endpoint = val
	case "allowedips":
		for _, a := range strings.Split(val, ",") {
			a = strings.TrimSpace(a)
			if a != "" {
				peer.AllowedIPs = append(peer.AllowedIPs, a)
			}
		}
	case "persistentkeepalive":
		fmt.Sscanf(val, "%d", &peer.PersistentKeepalive)
	}
}
