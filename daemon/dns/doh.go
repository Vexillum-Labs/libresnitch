package dns

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/miekg/dns"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type DoHClient struct {
	url  string
	http *http.Client
	log  *logger.Logger
}

func NewDoHClient(url string, log *logger.Logger) *DoHClient {
	return &DoHClient{
		url: url,
		http: &http.Client{
			Timeout: 10 * time.Second,
		},
		log: log,
	}
}

func (c *DoHClient) Exchange(req *dns.Msg) (*dns.Msg, time.Duration, error) {
	packed, err := req.Pack()
	if err != nil {
		return nil, 0, fmt.Errorf("pack dns message: %w", err)
	}

	start := time.Now()

	httpReq, err := http.NewRequest("POST", c.url, bytes.NewReader(packed))
	if err != nil {
		return nil, 0, fmt.Errorf("create http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/dns-message")
	httpReq.Header.Set("Accept", "application/dns-message")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, 0, fmt.Errorf("doh request: %w", err)
	}
	defer httpResp.Body.Close()

	rtt := time.Since(start)

	if httpResp.StatusCode != http.StatusOK {
		return nil, rtt, fmt.Errorf("doh upstream returned %d", httpResp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(httpResp.Body, 65535))
	if err != nil {
		return nil, rtt, fmt.Errorf("read doh response: %w", err)
	}

	resp := new(dns.Msg)
	if err := resp.Unpack(body); err != nil {
		return nil, rtt, fmt.Errorf("unpack doh response: %w", err)
	}

	return resp, rtt, nil
}

func (c *DoHClient) Name() string {
	return "DoH(" + c.url + ")"
}
