package tunnel

import (
	"strings"
	"testing"
)

const sampleConf = `[Interface]
PrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=
Address = 10.14.0.2/16, fd00::2/128
DNS = 10.14.0.1, 1.1.1.1
MTU = 1420

[Peer]
PublicKey = xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=
PresharedKey = abc123=
Endpoint = demo.wireguard.com:51820
AllowedIPs = 0.0.0.0/0, ::/0
PersistentKeepalive = 25
`

func TestParseConfig(t *testing.T) {
	cfg, err := ParseConfig(strings.NewReader(sampleConf))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.PrivateKey != "yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=" {
		t.Errorf("wrong private key: %s", cfg.PrivateKey)
	}
	if len(cfg.Address) != 2 {
		t.Fatalf("expected 2 addresses, got %d", len(cfg.Address))
	}
	if cfg.Address[0] != "10.14.0.2/16" {
		t.Errorf("wrong address[0]: %s", cfg.Address[0])
	}
	if len(cfg.DNS) != 2 {
		t.Fatalf("expected 2 DNS, got %d", len(cfg.DNS))
	}
	if cfg.MTU != 1420 {
		t.Errorf("wrong MTU: %d", cfg.MTU)
	}

	if len(cfg.Peers) != 1 {
		t.Fatalf("expected 1 peer, got %d", len(cfg.Peers))
	}
	p := cfg.Peers[0]
	if p.PublicKey != "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=" {
		t.Errorf("wrong peer public key: %s", p.PublicKey)
	}
	if p.PresharedKey != "abc123=" {
		t.Errorf("wrong preshared key: %s", p.PresharedKey)
	}
	if p.Endpoint != "demo.wireguard.com:51820" {
		t.Errorf("wrong endpoint: %s", p.Endpoint)
	}
	if len(p.AllowedIPs) != 2 {
		t.Fatalf("expected 2 allowed IPs, got %d", len(p.AllowedIPs))
	}
	if p.PersistentKeepalive != 25 {
		t.Errorf("wrong keepalive: %d", p.PersistentKeepalive)
	}
}

func TestParseConfigMissingPrivateKey(t *testing.T) {
	_, err := ParseConfig(strings.NewReader("[Interface]\nAddress = 10.0.0.1/24\n[Peer]\nPublicKey=abc\nEndpoint=1.2.3.4:51820\n"))
	if err == nil {
		t.Fatal("expected error for missing PrivateKey")
	}
}

func TestParseConfigNoPeer(t *testing.T) {
	_, err := ParseConfig(strings.NewReader("[Interface]\nPrivateKey=abc123\nAddress=10.0.0.1/24\n"))
	if err == nil {
		t.Fatal("expected error for no peer")
	}
}

func TestParseConfigMultiplePeers(t *testing.T) {
	conf := `[Interface]
PrivateKey = key1
Address = 10.0.0.1/24

[Peer]
PublicKey = peer1
Endpoint = 1.2.3.4:51820
AllowedIPs = 0.0.0.0/0

[Peer]
PublicKey = peer2
Endpoint = 5.6.7.8:51820
AllowedIPs = 10.0.0.0/8
`
	cfg, err := ParseConfig(strings.NewReader(conf))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Peers) != 2 {
		t.Fatalf("expected 2 peers, got %d", len(cfg.Peers))
	}
	if cfg.Peers[0].PublicKey != "peer1" {
		t.Errorf("wrong peer[0]: %s", cfg.Peers[0].PublicKey)
	}
	if cfg.Peers[1].PublicKey != "peer2" {
		t.Errorf("wrong peer[1]: %s", cfg.Peers[1].PublicKey)
	}
}
