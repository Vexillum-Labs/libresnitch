package firewall

import (
	"net"
	"testing"

	nfqueue "github.com/florianl/go-nfqueue/v2"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

func craftIPv4TCPSyn(srcIP, dstIP string, srcPort, dstPort uint16) []byte {
	ip := &layers.IPv4{
		Version:  4,
		IHL:      5,
		TTL:      64,
		Protocol: layers.IPProtocolTCP,
		SrcIP:    net.ParseIP(srcIP),
		DstIP:    net.ParseIP(dstIP),
	}
	tcp := &layers.TCP{
		SrcPort: layers.TCPPort(srcPort),
		DstPort: layers.TCPPort(dstPort),
		SYN:     true,
		ACK:     false,
		Window:  65535,
	}
	tcp.SetNetworkLayerForChecksum(ip)

	buf := gopacket.NewSerializeBuffer()
	gopacket.SerializeLayers(buf, gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}, ip, tcp, gopacket.Payload([]byte{}))
	return buf.Bytes()
}

func craftIPv6TCPSyn(srcIP, dstIP string, srcPort, dstPort uint16) []byte {
	ip := &layers.IPv6{
		Version:    6,
		NextHeader: layers.IPProtocolTCP,
		HopLimit:   64,
		SrcIP:      net.ParseIP(srcIP),
		DstIP:      net.ParseIP(dstIP),
	}
	tcp := &layers.TCP{
		SrcPort: layers.TCPPort(srcPort),
		DstPort: layers.TCPPort(dstPort),
		SYN:     true,
		ACK:     false,
		Window:  65535,
	}
	tcp.SetNetworkLayerForChecksum(ip)

	buf := gopacket.NewSerializeBuffer()
	gopacket.SerializeLayers(buf, gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}, ip, tcp, gopacket.Payload([]byte{}))
	return buf.Bytes()
}

func craftIPv4UDP(srcIP, dstIP string, srcPort, dstPort uint16) []byte {
	ip := &layers.IPv4{
		Version:  4,
		IHL:      5,
		TTL:      64,
		Protocol: layers.IPProtocolUDP,
		SrcIP:    net.ParseIP(srcIP),
		DstIP:    net.ParseIP(dstIP),
	}
	udp := &layers.UDP{
		SrcPort: layers.UDPPort(srcPort),
		DstPort: layers.UDPPort(dstPort),
	}
	udp.SetNetworkLayerForChecksum(ip)

	buf := gopacket.NewSerializeBuffer()
	gopacket.SerializeLayers(buf, gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}, ip, udp, gopacket.Payload([]byte("test")))
	return buf.Bytes()
}

func craftIPv6UDP(srcIP, dstIP string, srcPort, dstPort uint16) []byte {
	ip := &layers.IPv6{
		Version:    6,
		NextHeader: layers.IPProtocolUDP,
		HopLimit:   64,
		SrcIP:      net.ParseIP(srcIP),
		DstIP:      net.ParseIP(dstIP),
	}
	udp := &layers.UDP{
		SrcPort: layers.UDPPort(srcPort),
		DstPort: layers.UDPPort(dstPort),
	}
	udp.SetNetworkLayerForChecksum(ip)

	buf := gopacket.NewSerializeBuffer()
	gopacket.SerializeLayers(buf, gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}, ip, udp, gopacket.Payload([]byte("test")))
	return buf.Bytes()
}

func newTestInterceptor() *NFQueueInterceptor {
	return &NFQueueInterceptor{
		connCh: make(chan *core.Connection, 256),
	}
}

func TestParseIPv4TCPSyn(t *testing.T) {
	i := newTestInterceptor()
	payload := craftIPv4TCPSyn("192.168.1.10", "93.184.216.34", 54321, 443)
	packetID := uint32(1)

	attr := newAttr(&payload, &packetID)
	conn := i.parsePacket(attr)

	if conn == nil {
		t.Fatal("expected connection from IPv4 TCP SYN, got nil")
	}
	if conn.Protocol != core.TCP {
		t.Fatalf("expected TCP, got %s", conn.Protocol)
	}
	if conn.SrcIP.String() != "192.168.1.10" {
		t.Fatalf("expected src 192.168.1.10, got %s", conn.SrcIP)
	}
	if conn.DstIP.String() != "93.184.216.34" {
		t.Fatalf("expected dst 93.184.216.34, got %s", conn.DstIP)
	}
	if conn.SrcPort != 54321 {
		t.Fatalf("expected src port 54321, got %d", conn.SrcPort)
	}
	if conn.DstPort != 443 {
		t.Fatalf("expected dst port 443, got %d", conn.DstPort)
	}
	if conn.PacketID != 1 {
		t.Fatalf("expected packet ID 1, got %d", conn.PacketID)
	}
}

func TestParseIPv6TCPSyn(t *testing.T) {
	i := newTestInterceptor()
	payload := craftIPv6TCPSyn("2001:db8::1", "2001:db8::2", 12345, 80)
	packetID := uint32(2)

	attr := newAttr(&payload, &packetID)
	conn := i.parsePacket(attr)

	if conn == nil {
		t.Fatal("expected connection from IPv6 TCP SYN, got nil")
	}
	if conn.Protocol != core.TCP {
		t.Fatalf("expected TCP, got %s", conn.Protocol)
	}
	if conn.SrcIP.String() != "2001:db8::1" {
		t.Fatalf("expected src 2001:db8::1, got %s", conn.SrcIP)
	}
	if conn.DstIP.String() != "2001:db8::2" {
		t.Fatalf("expected dst 2001:db8::2, got %s", conn.DstIP)
	}
	if conn.SrcPort != 12345 {
		t.Fatalf("expected src port 12345, got %d", conn.SrcPort)
	}
	if conn.DstPort != 80 {
		t.Fatalf("expected dst port 80, got %d", conn.DstPort)
	}
}

func TestParseIPv4UDP(t *testing.T) {
	i := newTestInterceptor()
	payload := craftIPv4UDP("10.0.0.1", "8.8.8.8", 55555, 53)
	packetID := uint32(3)

	attr := newAttr(&payload, &packetID)
	conn := i.parsePacket(attr)

	if conn == nil {
		t.Fatal("expected connection from IPv4 UDP, got nil")
	}
	if conn.Protocol != core.UDP {
		t.Fatalf("expected UDP, got %s", conn.Protocol)
	}
	if conn.DstPort != 53 {
		t.Fatalf("expected dst port 53, got %d", conn.DstPort)
	}
}

func TestParseIPv6UDP(t *testing.T) {
	i := newTestInterceptor()
	payload := craftIPv6UDP("fd00::1", "2001:4860:4860::8888", 44444, 53)
	packetID := uint32(4)

	attr := newAttr(&payload, &packetID)
	conn := i.parsePacket(attr)

	if conn == nil {
		t.Fatal("expected connection from IPv6 UDP, got nil")
	}
	if conn.Protocol != core.UDP {
		t.Fatalf("expected UDP, got %s", conn.Protocol)
	}
	if conn.SrcIP.String() != "fd00::1" {
		t.Fatalf("expected src fd00::1, got %s", conn.SrcIP)
	}
	if conn.DstIP.String() != "2001:4860:4860::8888" {
		t.Fatalf("expected dst 2001:4860:4860::8888, got %s", conn.DstIP)
	}
}

func TestRejectNonSynTCP(t *testing.T) {
	// ACK packet (not SYN) should be rejected
	ip := &layers.IPv4{
		Version:  4,
		IHL:      5,
		TTL:      64,
		Protocol: layers.IPProtocolTCP,
		SrcIP:    net.ParseIP("10.0.0.1"),
		DstIP:    net.ParseIP("10.0.0.2"),
	}
	tcp := &layers.TCP{
		SrcPort: 12345,
		DstPort: 443,
		SYN:     false,
		ACK:     true,
		Window:  65535,
	}
	tcp.SetNetworkLayerForChecksum(ip)
	buf := gopacket.NewSerializeBuffer()
	gopacket.SerializeLayers(buf, gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}, ip, tcp)
	payload := buf.Bytes()

	i := newTestInterceptor()
	attr := newAttr(&payload, nil)
	conn := i.parsePacket(attr)
	if conn != nil {
		t.Fatal("expected nil for non-SYN TCP packet")
	}
}

func TestRejectSynAck(t *testing.T) {
	ip := &layers.IPv4{
		Version:  4,
		IHL:      5,
		TTL:      64,
		Protocol: layers.IPProtocolTCP,
		SrcIP:    net.ParseIP("10.0.0.1"),
		DstIP:    net.ParseIP("10.0.0.2"),
	}
	tcp := &layers.TCP{
		SrcPort: 443,
		DstPort: 12345,
		SYN:     true,
		ACK:     true,
		Window:  65535,
	}
	tcp.SetNetworkLayerForChecksum(ip)
	buf := gopacket.NewSerializeBuffer()
	gopacket.SerializeLayers(buf, gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}, ip, tcp)
	payload := buf.Bytes()

	i := newTestInterceptor()
	attr := newAttr(&payload, nil)
	conn := i.parsePacket(attr)
	if conn != nil {
		t.Fatal("expected nil for SYN+ACK (incoming connection response)")
	}
}

func TestNilPayload(t *testing.T) {
	i := newTestInterceptor()
	attr := newAttr(nil, nil)
	if conn := i.parsePacket(attr); conn != nil {
		t.Fatal("expected nil for nil payload")
	}
}

func TestEmptyPayload(t *testing.T) {
	i := newTestInterceptor()
	payload := []byte{}
	attr := newAttr(&payload, nil)
	if conn := i.parsePacket(attr); conn != nil {
		t.Fatal("expected nil for empty payload")
	}
}

func TestGarbagePayload(t *testing.T) {
	i := newTestInterceptor()
	payload := []byte{0xff, 0x01, 0x02, 0x03, 0x04}
	attr := newAttr(&payload, nil)
	if conn := i.parsePacket(attr); conn != nil {
		t.Fatal("expected nil for garbage payload")
	}
}

func TestSequentialIDs(t *testing.T) {
	i := newTestInterceptor()
	payload := craftIPv4TCPSyn("10.0.0.1", "10.0.0.2", 1111, 443)
	packetID := uint32(99)

	attr := newAttr(&payload, &packetID)
	c1 := i.parsePacket(attr)
	c2 := i.parsePacket(attr)

	if c1 == nil || c2 == nil {
		t.Fatal("expected non-nil connections")
	}
	if c1.ID == c2.ID {
		t.Fatalf("expected unique IDs, both got %d", c1.ID)
	}
	if c2.ID != c1.ID+1 {
		t.Fatalf("expected sequential IDs: %d then %d, got %d then %d", c1.ID, c1.ID+1, c1.ID, c2.ID)
	}
}

func TestNewNFQueueInterceptorQueueSize(t *testing.T) {
	i := NewNFQueueInterceptor(0, 8192)
	if i.maxQueueLen != 8192 {
		t.Fatalf("expected maxQueueLen 8192, got %d", i.maxQueueLen)
	}
	if cap(i.connCh) != 8192 {
		t.Fatalf("expected connCh capacity 8192, got %d", cap(i.connCh))
	}
}

func TestNewNFQueueInterceptorDefaultQueueSize(t *testing.T) {
	i := NewNFQueueInterceptor(0, 0)
	if i.maxQueueLen != 4096 {
		t.Fatalf("expected default maxQueueLen 4096, got %d", i.maxQueueLen)
	}
	if cap(i.connCh) != 4096 {
		t.Fatalf("expected default connCh capacity 4096, got %d", cap(i.connCh))
	}
}

func TestNewNFQueueInterceptorNegativeQueueSize(t *testing.T) {
	i := NewNFQueueInterceptor(0, -1)
	if i.maxQueueLen != 4096 {
		t.Fatalf("expected fallback maxQueueLen 4096 for negative input, got %d", i.maxQueueLen)
	}
}

func TestNewNFQueueInterceptorCustomQueueNum(t *testing.T) {
	i := NewNFQueueInterceptor(5, 1024)
	if i.queueNum != 5 {
		t.Fatalf("expected queueNum 5, got %d", i.queueNum)
	}
}

func newAttr(payload *[]byte, packetID *uint32) nfqueue.Attribute {
	return nfqueue.Attribute{Payload: payload, PacketID: packetID}
}
