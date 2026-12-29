package dns

import (
	"time"

	"github.com/miekg/dns"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type PlainClient struct {
	addr   string
	client *dns.Client
	log    *logger.Logger
}

func NewPlainClient(addr string, log *logger.Logger) *PlainClient {
	return &PlainClient{
		addr: addr,
		client: &dns.Client{
			Timeout: 5 * time.Second,
		},
		log: log,
	}
}

func (c *PlainClient) Exchange(req *dns.Msg) (*dns.Msg, time.Duration, error) {
	return c.client.Exchange(req, c.addr)
}

func (c *PlainClient) Name() string {
	return "Plain(" + c.addr + ")"
}
