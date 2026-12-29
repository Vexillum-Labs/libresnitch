package proxy

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type SOCKS5Server struct {
	listenAddr string
	upstream   string
	listener   net.Listener
	log        *logger.Logger
	mu         sync.RWMutex
	running    bool
	connCount  uint64
}

func NewSOCKS5Server(listenAddr, upstream string, log *logger.Logger) *SOCKS5Server {
	return &SOCKS5Server{
		listenAddr: listenAddr,
		upstream:   upstream,
		log:        log,
	}
}

func (s *SOCKS5Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return fmt.Errorf("SOCKS5 server already running")
	}

	ln, err := net.Listen("tcp", s.listenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	s.listener = ln
	s.running = true
	s.log.Info("SOCKS5 proxy listening on %s (upstream: %s)", s.listenAddr, s.upstream)

	go s.acceptLoop()
	return nil
}

func (s *SOCKS5Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return
	}
	s.listener.Close()
	s.running = false
	s.log.Info("SOCKS5 proxy stopped")
}

func (s *SOCKS5Server) Running() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

func (s *SOCKS5Server) ConnCount() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.connCount
}

func (s *SOCKS5Server) acceptLoop() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			s.mu.RLock()
			running := s.running
			s.mu.RUnlock()
			if !running {
				return
			}
			s.log.Debug("accept error: %v", err)
			continue
		}
		s.mu.Lock()
		s.connCount++
		s.mu.Unlock()
		go s.handleClient(conn)
	}
}

func (s *SOCKS5Server) handleClient(conn net.Conn) {
	defer conn.Close()

	// SOCKS5 greeting
	buf := make([]byte, 258)
	if _, err := io.ReadFull(conn, buf[:2]); err != nil {
		return
	}
	if buf[0] != 0x05 {
		return
	}
	nMethods := int(buf[1])
	if _, err := io.ReadFull(conn, buf[:nMethods]); err != nil {
		return
	}
	// No auth
	conn.Write([]byte{0x05, 0x00})

	// Request
	if _, err := io.ReadFull(conn, buf[:4]); err != nil {
		return
	}
	if buf[0] != 0x05 || buf[1] != 0x01 {
		conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	var target string
	switch buf[3] {
	case 0x01: // IPv4
		if _, err := io.ReadFull(conn, buf[:4]); err != nil {
			return
		}
		target = net.IP(buf[:4]).String()
	case 0x03: // Domain
		if _, err := io.ReadFull(conn, buf[:1]); err != nil {
			return
		}
		domLen := int(buf[0])
		if _, err := io.ReadFull(conn, buf[:domLen]); err != nil {
			return
		}
		target = string(buf[:domLen])
	case 0x04: // IPv6
		if _, err := io.ReadFull(conn, buf[:16]); err != nil {
			return
		}
		target = net.IP(buf[:16]).String()
	default:
		conn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	var portBuf [2]byte
	if _, err := io.ReadFull(conn, portBuf[:]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBuf[:])
	target = fmt.Sprintf("%s:%d", target, port)

	var remote net.Conn
	var err error
	if s.upstream != "" {
		remote, err = net.Dial("tcp", s.upstream)
	} else {
		remote, err = net.Dial("tcp", target)
	}
	if err != nil {
		s.log.Debug("SOCKS5 connect to %s failed: %v", target, err)
		conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer remote.Close()

	// Success
	conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})

	relay(conn, remote)
}

func relay(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		io.Copy(dst, src)
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
}
