package proxy

import (
	"net"
	"testing"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

func TestSOCKS5StartStop(t *testing.T) {
	log := logger.New("info")
	s := NewSOCKS5Server("127.0.0.1:0", "", log)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	s.listenAddr = addr
	if err := s.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	if !s.Running() {
		t.Fatal("expected running")
	}
	s.Stop()
	if s.Running() {
		t.Fatal("expected stopped")
	}
}

func TestHTTPProxyStartStop(t *testing.T) {
	log := logger.New("info")
	h := NewHTTPProxyServer("127.0.0.1:0", "", log)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	h.listenAddr = addr
	if err := h.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	if !h.Running() {
		t.Fatal("expected running")
	}
	h.Stop()
	if h.Running() {
		t.Fatal("expected stopped")
	}
}
