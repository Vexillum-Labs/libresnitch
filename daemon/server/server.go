package server

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"google.golang.org/grpc"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
	"github.com/Vexillum-Labs/libresnitch/daemon/rules"
	"github.com/Vexillum-Labs/libresnitch/daemon/statistics"
	pb "github.com/Vexillum-Labs/libresnitch/proto"
)

const maxHistory = 500

type connectionRecord struct {
	conn      *core.Connection
	verdict   core.Verdict
	ruleName  string
	timestamp time.Time
}

type Server struct {
	pb.UnimplementedDaemonUIServer

	ruleEngine     *rules.Engine
	stats          *statistics.Stats
	dnsTracker     *dns.Tracker
	startTime      time.Time
	grpcServer     *grpc.Server
	version        string
	defaultVerdict core.Verdict

	mu          sync.Mutex
	subscribers map[uint64]chan *pb.Event
	nextSubID   uint64

	pendingMu       sync.Mutex
	pendingVerdicts map[uint64]chan core.Verdict
	pendingConns    map[uint64]*core.Connection

	historyMu sync.RWMutex
	history   []connectionRecord

	pausedMu sync.RWMutex
	paused   bool
}

func New(ruleEngine *rules.Engine, stats *statistics.Stats, dnsTracker *dns.Tracker, version string, defaultVerdict core.Verdict) *Server {
	return &Server{
		ruleEngine:      ruleEngine,
		stats:           stats,
		dnsTracker:      dnsTracker,
		startTime:       time.Now(),
		version:         version,
		defaultVerdict:  defaultVerdict,
		subscribers:     make(map[uint64]chan *pb.Event),
		pendingVerdicts: make(map[uint64]chan core.Verdict),
		pendingConns:    make(map[uint64]*core.Connection),
		history:         make([]connectionRecord, 0, maxHistory),
	}
}

func (s *Server) Start(address string) error {
	lis, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	s.grpcServer = grpc.NewServer()
	pb.RegisterDaemonUIServer(s.grpcServer, s)

	go s.grpcServer.Serve(lis)
	return nil
}

func (s *Server) Stop() {
	if s.grpcServer != nil {
		s.grpcServer.GracefulStop()
	}
}

func (s *Server) IsPaused() bool {
	s.pausedMu.RLock()
	defer s.pausedMu.RUnlock()
	return s.paused
}

func (s *Server) DefaultVerdict() core.Verdict {
	return s.defaultVerdict
}

func (s *Server) SetPaused(_ context.Context, req *pb.PauseRequest) (*pb.RuleResponse, error) {
	s.pausedMu.Lock()
	s.paused = req.Paused
	s.pausedMu.Unlock()

	s.broadcastPauseState(req.Paused)

	action := "resumed"
	if req.Paused {
		action = "paused"
	}
	return &pb.RuleResponse{Ok: true, Message: action}, nil
}

func (s *Server) GetPaused(_ context.Context, _ *pb.Empty) (*pb.PauseStatus, error) {
	return &pb.PauseStatus{Paused: s.IsPaused()}, nil
}

func (s *Server) broadcastPauseState(paused bool) {
	evt := &pb.Event{
		Event: &pb.Event_Status{
			Status: &pb.DaemonStatus{
				Running:     true,
				Version:     s.version,
				Interceptor: "nfqueue",
				Paused:      paused,
			},
		},
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.subscribers {
		select {
		case ch <- evt:
		default:
		}
	}
}

func (s *Server) Subscribe(_ *pb.SubscribeRequest, stream grpc.ServerStreamingServer[pb.Event]) error {
	statusEvt := &pb.Event{
		Event: &pb.Event_Status{
			Status: &pb.DaemonStatus{
				Running:     true,
				Version:     s.version,
				Interceptor: "nfqueue",
				Paused:      s.IsPaused(),
			},
		},
	}
	if err := stream.Send(statusEvt); err != nil {
		return err
	}

	ch := make(chan *pb.Event, 64)

	s.mu.Lock()
	s.nextSubID++
	id := s.nextSubID
	s.subscribers[id] = ch
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.subscribers, id)
		s.mu.Unlock()
	}()

	for {
		select {
		case evt, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(evt); err != nil {
				return err
			}
		case <-stream.Context().Done():
			return stream.Context().Err()
		}
	}
}

func (s *Server) BroadcastConnection(conn *core.Connection) {
	evt := &pb.Event{
		Event: &pb.Event_Connection{
			Connection: coreConnToProto(conn),
		},
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, ch := range s.subscribers {
		select {
		case ch <- evt:
		default:
		}
	}
}

func (s *Server) BroadcastDecided(conn *core.Connection, verdict core.Verdict, ruleName string) {
	action := pb.Action_ACTION_DENY
	if verdict == core.VerdictAllow {
		action = pb.Action_ACTION_ALLOW
	}
	evt := &pb.Event{
		Event: &pb.Event_ConnectionDecided{
			ConnectionDecided: &pb.ConnectionRecord{
				Connection:  coreConnToProto(conn),
				Verdict:     action,
				RuleName:    ruleName,
				TimestampMs: time.Now().UnixMilli(),
			},
		},
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, ch := range s.subscribers {
		select {
		case ch <- evt:
		default:
		}
	}
}

func (s *Server) RequestVerdict(conn *core.Connection, timeout time.Duration) core.Verdict {
	s.BroadcastConnection(conn)

	ch := make(chan core.Verdict, 1)
	s.pendingMu.Lock()
	s.pendingVerdicts[conn.ID] = ch
	s.pendingConns[conn.ID] = conn
	s.pendingMu.Unlock()

	defer func() {
		s.pendingMu.Lock()
		delete(s.pendingVerdicts, conn.ID)
		delete(s.pendingConns, conn.ID)
		s.pendingMu.Unlock()
	}()

	select {
	case v := <-ch:
		return v
	case <-time.After(timeout):
		return s.defaultVerdict
	}
}

func (s *Server) SubmitVerdict(_ context.Context, v *pb.Verdict) (*pb.RuleResponse, error) {
	s.pendingMu.Lock()
	ch, ok := s.pendingVerdicts[v.ConnectionId]
	conn := s.pendingConns[v.ConnectionId]
	s.pendingMu.Unlock()

	if !ok {
		return &pb.RuleResponse{Ok: false, Message: "no pending verdict for this connection"}, nil
	}

	verdict := core.VerdictDeny
	action := "deny"
	switch v.Action {
	case pb.Action_ACTION_ALLOW:
		verdict = core.VerdictAllow
		action = "allow"
	case pb.Action_ACTION_DENY:
		verdict = core.VerdictDeny
		action = "deny"
	}

	if conn != nil && v.Duration != pb.Duration_DURATION_ONCE {
		s.createRuleFromVerdict(conn, action, v.Duration)
	}

	select {
	case ch <- verdict:
	default:
	}

	return &pb.RuleResponse{Ok: true}, nil
}

func (s *Server) createRuleFromVerdict(conn *core.Connection, action string, duration pb.Duration) {
	procPath := ""
	procName := "unknown"
	if conn.Process != nil {
		procPath = conn.Process.Path
		procName = conn.Process.Comm
	}

	operator := "simple"
	operand := conn.DstIP.String()
	ruleName := fmt.Sprintf("%s %s to %s", action, procName, operand)

	if procPath != "" {
		operator = "process_path"
		operand = procPath
		ruleName = fmt.Sprintf("%s %s", action, procName)
	}

	dur := "always"
	if duration == pb.Duration_DURATION_SESSION {
		dur = "session"
	}

	ruleID := fmt.Sprintf("auto-%s-%d", procName, time.Now().UnixMilli())

	rule := &rules.Rule{
		ID:       ruleID,
		Name:     ruleName,
		Enabled:  true,
		Action:   action,
		Duration: dur,
		Operator: operator,
		Operand:  operand,
	}

	s.ruleEngine.Add(rule)
}

func (s *Server) ListRules(_ context.Context, _ *pb.ListRulesRequest) (*pb.RuleList, error) {
	all := s.ruleEngine.All()
	pbRules := make([]*pb.Rule, len(all))
	for i, r := range all {
		pbRules[i] = ruleToProto(r)
	}
	return &pb.RuleList{Rules: pbRules}, nil
}

func (s *Server) AddRule(_ context.Context, r *pb.Rule) (*pb.RuleResponse, error) {
	rule := protoToRule(r)
	if err := s.ruleEngine.Add(rule); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true}, nil
}

func (s *Server) RemoveRule(_ context.Context, id *pb.RuleID) (*pb.RuleResponse, error) {
	if err := s.ruleEngine.Remove(id.Id); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true}, nil
}

func (s *Server) ToggleRule(_ context.Context, id *pb.RuleID) (*pb.RuleResponse, error) {
	all := s.ruleEngine.All()
	for _, r := range all {
		if r.ID == id.Id {
			r.Enabled = !r.Enabled
			s.ruleEngine.Add(r)
			return &pb.RuleResponse{Ok: true}, nil
		}
	}
	return &pb.RuleResponse{Ok: false, Message: "rule not found"}, nil
}

func (s *Server) GetStatistics(_ context.Context, _ *pb.StatsRequest) (*pb.Statistics, error) {
	return &pb.Statistics{
		TotalConnections: s.stats.Total(),
		Allowed:          s.stats.Allowed(),
		Denied:           s.stats.Denied(),
		ActiveRules:      uint64(len(s.ruleEngine.All())),
		UptimeSeconds:    time.Since(s.startTime).Seconds(),
	}, nil
}

func (s *Server) RecordConnection(conn *core.Connection, verdict core.Verdict, ruleName string) {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()

	rec := connectionRecord{
		conn:      conn,
		verdict:   verdict,
		ruleName:  ruleName,
		timestamp: time.Now(),
	}
	if len(s.history) >= maxHistory {
		s.history = s.history[1:]
	}
	s.history = append(s.history, rec)
}

func (s *Server) GetConnections(_ context.Context, req *pb.GetConnectionsRequest) (*pb.ConnectionList, error) {
	s.historyMu.RLock()
	defer s.historyMu.RUnlock()

	limit := int(req.Limit)
	if limit <= 0 || limit > len(s.history) {
		limit = len(s.history)
	}

	start := len(s.history) - limit
	records := make([]*pb.ConnectionRecord, limit)
	for i, rec := range s.history[start:] {
		action := pb.Action_ACTION_DENY
		if rec.verdict == core.VerdictAllow {
			action = pb.Action_ACTION_ALLOW
		}
		records[limit-1-i] = &pb.ConnectionRecord{
			Connection:  coreConnToProto(rec.conn),
			Verdict:     action,
			RuleName:    rec.ruleName,
			TimestampMs: rec.timestamp.UnixMilli(),
		}
	}
	return &pb.ConnectionList{Records: records}, nil
}

func (s *Server) StartStatsBroadcast(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			s.broadcastStats()
		}
	}()
}

func (s *Server) broadcastStats() {
	evt := &pb.Event{
		Event: &pb.Event_StatsUpdate{
			StatsUpdate: &pb.Statistics{
				TotalConnections: s.stats.Total(),
				Allowed:          s.stats.Allowed(),
				Denied:           s.stats.Denied(),
				ActiveRules:      uint64(len(s.ruleEngine.All())),
				UptimeSeconds:    time.Since(s.startTime).Seconds(),
			},
		},
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, ch := range s.subscribers {
		select {
		case ch <- evt:
		default:
		}
	}
}

func coreConnToProto(c *core.Connection) *pb.Connection {
	pc := &pb.Connection{
		Id:      c.ID,
		SrcIp:   c.SrcIP.String(),
		SrcPort: uint32(c.SrcPort),
		DstIp:   c.DstIP.String(),
		DstPort: uint32(c.DstPort),
		DstHost: c.DstHost,
	}
	switch c.Protocol {
	case core.TCP:
		pc.Protocol = "TCP"
	case core.UDP:
		pc.Protocol = "UDP"
	}
	if c.Process != nil {
		pc.Process = &pb.ProcessInfo{
			Pid:     c.ProcessID,
			Comm:    c.Process.Comm,
			Path:    c.Process.Path,
			Cmdline: c.Process.CmdLine,
		}
	}
	return pc
}

func ruleToProto(r *rules.Rule) *pb.Rule {
	action := pb.Action_ACTION_DENY
	if r.Action == "allow" {
		action = pb.Action_ACTION_ALLOW
	}
	return &pb.Rule{
		Id:           r.ID,
		Name:         r.Name,
		Enabled:      r.Enabled,
		Action:       action,
		OperatorType: r.Operator,
		Operand:      r.Operand,
		Priority:     int32(r.Priority),
		ExpiresAt:    r.ExpiresAt,
	}
}

func (s *Server) GetDNSRecords(_ context.Context, req *pb.GetDNSRequest) (*pb.DNSRecordList, error) {
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 100
	}
	records := s.dnsTracker.GetHistory(limit)
	out := make([]*pb.DNSRecord, len(records))
	for i, r := range records {
		out[i] = &pb.DNSRecord{
			Domain:      r.Domain,
			Ips:         r.IPs,
			QueryType:   r.QueryType,
			Process:     r.Process,
			ProcessPath: r.ProcPath,
			TimestampMs: r.Timestamp.UnixMilli(),
			Ttl:         r.TTL,
		}
	}
	return &pb.DNSRecordList{
		Records:            out,
		TotalQueries:       s.dnsTracker.TotalQueries(),
		ActiveCacheEntries: uint64(s.dnsTracker.Len()),
	}, nil
}

func protoToRule(r *pb.Rule) *rules.Rule {
	action := "deny"
	if r.Action == pb.Action_ACTION_ALLOW {
		action = "allow"
	}
	dur := "always"
	switch r.Duration {
	case pb.Duration_DURATION_SESSION:
		dur = "session"
	case pb.Duration_DURATION_ONCE:
		dur = "once"
	}
	return &rules.Rule{
		ID:        r.Id,
		Name:      r.Name,
		Enabled:   r.Enabled,
		Action:    action,
		Duration:  dur,
		Operator:  r.OperatorType,
		Operand:   r.Operand,
		Priority:  int(r.Priority),
		ExpiresAt: r.ExpiresAt,
	}
}
