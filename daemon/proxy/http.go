package proxy

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type HTTPProxyServer struct {
	listenAddr string
	upstream   string
	listener   net.Listener
	log        *logger.Logger
	mu         sync.RWMutex
	running    bool
	connCount  uint64
}

func NewHTTPProxyServer(listenAddr, upstream string, log *logger.Logger) *HTTPProxyServer {
	return &HTTPProxyServer{
		listenAddr: listenAddr,
		upstream:   upstream,
		log:        log,
	}
}

func (h *HTTPProxyServer) Start() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.running {
		return fmt.Errorf("HTTP proxy already running")
	}

	ln, err := net.Listen("tcp", h.listenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	h.listener = ln
	h.running = true
	h.log.Info("HTTP proxy listening on %s (upstream: %s)", h.listenAddr, h.upstream)

	go h.acceptLoop()
	return nil
}

func (h *HTTPProxyServer) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.running {
		return
	}
	h.listener.Close()
	h.running = false
	h.log.Info("HTTP proxy stopped")
}

func (h *HTTPProxyServer) Running() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.running
}

func (h *HTTPProxyServer) ConnCount() uint64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.connCount
}

func (h *HTTPProxyServer) acceptLoop() {
	for {
		conn, err := h.listener.Accept()
		if err != nil {
			h.mu.RLock()
			running := h.running
			h.mu.RUnlock()
			if !running {
				return
			}
			h.log.Debug("accept error: %v", err)
			continue
		}
		h.mu.Lock()
		h.connCount++
		h.mu.Unlock()
		go h.handleClient(conn)
	}
}

func (h *HTTPProxyServer) handleClient(conn net.Conn) {
	defer conn.Close()

	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}

	if req.Method == http.MethodConnect {
		h.handleConnect(conn, req)
		return
	}

	h.handleHTTP(conn, req)
}

func (h *HTTPProxyServer) handleConnect(conn net.Conn, req *http.Request) {
	target := req.Host
	if target == "" {
		target = req.URL.Host
	}

	var remote net.Conn
	var err error
	if h.upstream != "" {
		remote, err = net.Dial("tcp", h.upstream)
	} else {
		remote, err = net.Dial("tcp", target)
	}
	if err != nil {
		h.log.Debug("HTTP CONNECT to %s failed: %v", target, err)
		fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer remote.Close()

	fmt.Fprintf(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	relay(conn, remote)
}

func (h *HTTPProxyServer) handleHTTP(conn net.Conn, req *http.Request) {
	target := req.Host
	if target == "" {
		target = req.URL.Host
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		target = target + ":80"
	}

	var remote net.Conn
	var err error
	if h.upstream != "" {
		remote, err = net.Dial("tcp", h.upstream)
	} else {
		remote, err = net.Dial("tcp", target)
	}
	if err != nil {
		h.log.Debug("HTTP proxy to %s failed: %v", target, err)
		fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer remote.Close()

	req.Write(remote)
	io.Copy(conn, remote)
}
