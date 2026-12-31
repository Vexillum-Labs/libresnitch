package firewall

import (
	"context"
	"fmt"
	"time"

	nfqueue "github.com/florianl/go-nfqueue/v2"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"golang.org/x/sys/unix"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

const defaultQueueNum = 0

type NFQueueInterceptor struct {
	queueNum    uint16
	maxQueueLen uint32
	nf4         *nfqueue.Nfqueue
	nf6         *nfqueue.Nfqueue
	connCh      chan *core.Connection
	ctx         context.Context
	cancel      context.CancelFunc
	nextID      uint64
}

func NewNFQueueInterceptor(queueNum uint16, queueSize int) *NFQueueInterceptor {
	if queueNum == 0 {
		queueNum = defaultQueueNum
	}
	if queueSize <= 0 {
		queueSize = 4096
	}
	return &NFQueueInterceptor{
		queueNum:    queueNum,
		maxQueueLen: uint32(queueSize),
		connCh:      make(chan *core.Connection, queueSize),
	}
}

func (i *NFQueueInterceptor) Start() error {
	i.ctx, i.cancel = context.WithCancel(context.Background())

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
	errFn := func(e error) int { return 0 }

	nf4, err := i.openQueue(i.queueNum, unix.AF_INET, fn, errFn)
	if err != nil {
		return fmt.Errorf("open nfqueue (IPv4): %w", err)
	}
	i.nf4 = nf4

	nf6, err := i.openQueue(i.queueNum+1, unix.AF_INET6, fn, errFn)
	if err != nil {
		nf4.Close()
		return fmt.Errorf("open nfqueue (IPv6): %w", err)
	}
	i.nf6 = nf6

	return nil
}

func (i *NFQueueInterceptor) openQueue(queueNum uint16, af uint8, fn func(nfqueue.Attribute) int, errFn func(error) int) (*nfqueue.Nfqueue, error) {
	cfg := nfqueue.Config{
		NfQueue:      queueNum,
		MaxPacketLen: 0xFFFF,
		MaxQueueLen:  i.maxQueueLen,
		Copymode:     nfqueue.NfQnlCopyPacket,
		AfFamily:     af,
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
	}

	nf, err := nfqueue.Open(&cfg)
	if err != nil {
		return nil, err
	}

	if err := nf.RegisterWithErrorFunc(i.ctx, fn, errFn); err != nil {
		nf.Close()
		return nil, err
	}

	return nf, nil
}

func (i *NFQueueInterceptor) Stop() {
	if i.cancel != nil {
		i.cancel()
	}
	if i.nf4 != nil {
		i.nf4.Close()
	}
	if i.nf6 != nil {
		i.nf6.Close()
	}
	close(i.connCh)
}

func (i *NFQueueInterceptor) Connections() <-chan *core.Connection {
	return i.connCh
}

func (i *NFQueueInterceptor) SetVerdict(packetID uint32, verdict core.Verdict) error {
	var nfVerdict int
	switch verdict {
	case core.VerdictAllow:
		nfVerdict = nfqueue.NfAccept
	default:
		nfVerdict = nfqueue.NfDrop
	}
	if err := i.nf4.SetVerdict(packetID, nfVerdict); err != nil {
		return i.nf6.SetVerdict(packetID, nfVerdict)
	}
	return nil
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
