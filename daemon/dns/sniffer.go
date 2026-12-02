package dns

import (
	"net"
	"sync"
	"syscall"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type Sniffer struct {
	tracker *Tracker
	log     *logger.Logger
	fd      int
	done    chan struct{}
	wg      sync.WaitGroup
}

func NewSniffer(tracker *Tracker, log *logger.Logger) *Sniffer {
	return &Sniffer{
		tracker: tracker,
		log:     log,
		done:    make(chan struct{}),
	}
}

func (s *Sniffer) Start() error {
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_DGRAM, htons(syscall.ETH_P_IP))
	if err != nil {
		return err
	}
	s.fd = fd

	s.wg.Add(1)
	go s.run()

	s.log.Info("DNS sniffer active (AF_PACKET)")
	return nil
}

func (s *Sniffer) Stop() {
	close(s.done)
	syscall.Close(s.fd)
	s.wg.Wait()
}

func (s *Sniffer) run() {
	defer s.wg.Done()

	buf := make([]byte, 65535)
	for {
		select {
		case <-s.done:
			return
		default:
		}

		n, _, err := syscall.Recvfrom(s.fd, buf, 0)
		if err != nil {
			select {
			case <-s.done:
				return
			default:
				continue
			}
		}
		if n < 28 {
			continue
		}

		s.parsePacket(buf[:n])
	}
}

func (s *Sniffer) parsePacket(data []byte) {
	packet := gopacket.NewPacket(data, layers.LayerTypeIPv4, gopacket.NoCopy)

	udpLayer := packet.Layer(layers.LayerTypeUDP)
	if udpLayer == nil {
		return
	}
	udp := udpLayer.(*layers.UDP)

	if udp.SrcPort != 53 {
		return
	}

	dnsLayer := packet.Layer(layers.LayerTypeDNS)
	if dnsLayer == nil {
		return
	}
	dns := dnsLayer.(*layers.DNS)

	if !dns.QR {
		return
	}

	for _, answer := range dns.Answers {
		if answer.Type != layers.DNSTypeA && answer.Type != layers.DNSTypeAAAA {
			continue
		}

		domain := string(answer.Name)
		ip := net.IP(answer.IP).String()

		s.tracker.Track(domain, []string{ip}, answer.TTL)
		s.log.Debug("DNS: %s -> %s (TTL %d)", domain, ip, answer.TTL)
	}
}

func htons(v uint16) int {
	return int((v<<8)&0xff00 | (v>>8)&0x00ff)
}
