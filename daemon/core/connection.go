package core

import "net"

type Protocol uint8

const (
	TCP Protocol = 6
	UDP Protocol = 17
)

func (p Protocol) String() string {
	switch p {
	case TCP:
		return "TCP"
	case UDP:
		return "UDP"
	default:
		return "???"
	}
}

type Connection struct {
	ID        uint64
	PacketID  uint32
	Protocol  Protocol
	SrcIP     net.IP
	SrcPort   uint16
	DstIP     net.IP
	DstPort   uint16
	DstHost   string
	ProcessID int32
	Process   *ProcessInfo
}

type ProcessInfo struct {
	PID     int32
	UID     int32
	Comm    string
	Path    string
	Args    []string
	CmdLine string
}

type Verdict int

const (
	VerdictUnknown Verdict = iota
	VerdictAllow
	VerdictDeny
	VerdictPrompt
)
