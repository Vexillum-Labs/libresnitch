package procmon

import (
	"net"
	"testing"
)

func TestIpToHex(t *testing.T) {
	tests := []struct {
		ip   string
		want string
	}{
		{"127.0.0.1", "0100007F"},
		{"0.0.0.0", "00000000"},
		{"192.168.1.1", "0101A8C0"},
	}

	for _, tt := range tests {
		got := ipToHex(net.ParseIP(tt.ip).To4())
		if got != tt.want {
			t.Errorf("ipToHex(%s) = %s, want %s", tt.ip, got, tt.want)
		}
	}
}

func TestIpToHexNil(t *testing.T) {
	got := ipToHex(nil)
	if got != "00000000" {
		t.Fatalf("expected 00000000 for nil, got %s", got)
	}
}
