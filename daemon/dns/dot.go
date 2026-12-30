package dns

import (
	"crypto/tls"
	"fmt"
	"sync"
	"time"

	"github.com/miekg/dns"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type DoTClient struct {
	addr string
	log  *logger.Logger

	mu   sync.Mutex
	conn *dns.Conn
}

func NewDoTClient(addr string, log *logger.Logger) *DoTClient {
	return &DoTClient{
		addr: addr,
		log:  log,
	}
}

func (c *DoTClient) Exchange(req *dns.Msg) (*dns.Msg, time.Duration, error) {
	start := time.Now()

	conn, err := c.getConn()
	if err != nil {
		return nil, 0, fmt.Errorf("dot connect: %w", err)
	}

	conn.SetDeadline(time.Now().Add(10 * time.Second))

	if err := conn.WriteMsg(req); err != nil {
		c.closeConn()
		return nil, 0, fmt.Errorf("dot write: %w", err)
	}

	resp, err := conn.ReadMsg()
	if err != nil {
		c.closeConn()
		return nil, 0, fmt.Errorf("dot read: %w", err)
	}

	rtt := time.Since(start)
	return resp, rtt, nil
}

func (c *DoTClient) getConn() (*dns.Conn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		return c.conn, nil
	}

	host := c.addr
	if host == "" {
		host = "1.1.1.1:853"
	}

	tlsConf := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	conn, err := dns.DialTimeoutWithTLS("tcp-tls", host, tlsConf, 5*time.Second)
	if err != nil {
		return nil, err
	}
	c.conn = conn
	return conn, nil
}

func (c *DoTClient) closeConn() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}

func (c *DoTClient) Name() string {
	return "DoT(" + c.addr + ")"
}
