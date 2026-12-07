package firewall

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"time"

	nfqueue "github.com/florianl/go-nfqueue/v2"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"golang.org/x/sys/unix"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

const defaultQueueNum = 0

type NFQueueInterceptor struct {
	queueNum uint16
	nf       *nfqueue.Nfqueue
	connCh   chan *core.Connection
	ctx      context.Context
	cancel   context.CancelFunc
	nextID   uint64
}

func NewNFQueueInterceptor(queueNum uint16) *NFQueueInterceptor {
	if queueNum == 0 {
		queueNum = defaultQueueNum
	}
	return &NFQueueInterceptor{
		queueNum: queueNum,
		connCh:   make(chan *core.Connection, 256),
	}
}

func (i *NFQueueInterceptor) Start() error {
	i.ctx, i.cancel = context.WithCancel(context.Background())

	cfg := nfqueue.Config{
		NfQueue:      i.queueNum,
		MaxPacketLen: 0xFFFF,
		MaxQueueLen:  0xFF,
		Copymode:     nfqueue.NfQnlCopyPacket,
		AfFamily:     uint8(unix.AF_INET),
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
	}

	nf, err := nfqueue.Open(&cfg)
	if err != nil {
		return fmt.Errorf("open nfqueue: %w", err)
	}
	i.nf = nf

	fn := func(a nfqueue.Attribute) int {
		conn := i.parsePacket(a)
		if conn != nil {
			select {
			case i.connCh <- conn:
			default:
			}
		}
		return 0
	}

	if err := nf.RegisterWithErrorFunc(i.ctx, fn, func(e error) int {
		return 0
	}); err != nil {
		nf.Close()
		return fmt.Errorf("register nfqueue handler: %w", err)
	}

	return nil
}

func (i *NFQueueInterceptor) Stop() {
	if i.cancel != nil {
		i.cancel()
	}
	if i.nf != nil {
		i.nf.Close()
	}
	close(i.connCh)
}

func (i *NFQueueInterceptor) Connections() <-chan *core.Connection {
	return i.connCh
}

func (i *NFQueueInterceptor) SetVerdict(packetID uint32, verdict core.Verdict) error {
	switch verdict {
	case core.VerdictAllow:
		return i.nf.SetVerdict(packetID, nfqueue.NfAccept)
	case core.VerdictDeny:
		return i.nf.SetVerdict(packetID, nfqueue.NfDrop)
	default:
		return i.nf.SetVerdict(packetID, nfqueue.NfDrop)
	}
}

func (i *NFQueueInterceptor) parsePacket(a nfqueue.Attribute) *core.Connection {
	if a.Payload == nil || len(*a.Payload) == 0 {
		return nil
	}

	payload := *a.Payload
	conn := &core.Connection{}

	// Detect IP version from the first nibble
	version := payload[0] >> 4

	switch version {
	case 4:
		packet := gopacket.NewPacket(payload, layers.LayerTypeIPv4, gopacket.Default)
		ipLayer := packet.Layer(layers.LayerTypeIPv4)
		if ipLayer == nil {
			return nil
		}
		ip := ipLayer.(*layers.IPv4)
		conn.SrcIP = ip.SrcIP
		conn.DstIP = ip.DstIP
		i.parseTransport(packet, conn)
	case 6:
		packet := gopacket.NewPacket(payload, layers.LayerTypeIPv6, gopacket.Default)
		ipLayer := packet.Layer(layers.LayerTypeIPv6)
		if ipLayer == nil {
			return nil
		}
		ip := ipLayer.(*layers.IPv6)
		conn.SrcIP = ip.SrcIP
		conn.DstIP = ip.DstIP
		i.parseTransport(packet, conn)
	default:
		return nil
	}

	if conn.Protocol == 0 {
		return nil
	}

	if a.PacketID != nil {
		conn.PacketID = *a.PacketID
	}

	i.nextID++
	conn.ID = i.nextID

	return conn
}

func (i *NFQueueInterceptor) parseTransport(packet gopacket.Packet, conn *core.Connection) {
	if tcpLayer := packet.Layer(layers.LayerTypeTCP); tcpLayer != nil {
		tcp := tcpLayer.(*layers.TCP)
		conn.Protocol = core.TCP
		conn.SrcPort = uint16(tcp.SrcPort)
		conn.DstPort = uint16(tcp.DstPort)
		if !tcp.SYN || tcp.ACK {
			conn.Protocol = 0
		}
	} else if udpLayer := packet.Layer(layers.LayerTypeUDP); udpLayer != nil {
		udp := udpLayer.(*layers.UDP)
		conn.Protocol = core.UDP
		conn.SrcPort = uint16(udp.SrcPort)
		conn.DstPort = uint16(udp.DstPort)
	}
}

func ipToUint32(ip net.IP) uint32 {
	ip = ip.To4()
	if ip == nil {
		return 0
	}
	return binary.BigEndian.Uint32(ip)
}
