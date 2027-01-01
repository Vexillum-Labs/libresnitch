package server

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/db"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
	"github.com/Vexillum-Labs/libresnitch/daemon/firewall"
	"github.com/Vexillum-Labs/libresnitch/daemon/procmon"
	"github.com/Vexillum-Labs/libresnitch/daemon/proxy"
	"github.com/Vexillum-Labs/libresnitch/daemon/rules"
	"github.com/Vexillum-Labs/libresnitch/daemon/statistics"
	"github.com/Vexillum-Labs/libresnitch/daemon/tunnel"
	"github.com/Vexillum-Labs/libresnitch/internal/config"
	"github.com/Vexillum-Labs/libresnitch/internal/logger"
	pb "github.com/Vexillum-Labs/libresnitch/proto"
)

const maxHistory = 100000

type connectionRecord struct {
	conn      *core.Connection
	verdict   core.Verdict
	ruleName  string
	timestamp time.Time
}

type DNSResolverController interface {
	Running() bool
	Config() dns.ResolverConfig
}

type Server struct {
	pb.UnimplementedDaemonUIServer

	ruleEngine     *rules.Engine
	stats          *statistics.Stats
	dnsTracker     *dns.Tracker
	database       *db.DB
	startTime      time.Time
	grpcServer     *grpc.Server
	version        string
	defaultVerdict core.Verdict

	mu          sync.Mutex
	subscribers map[uint64]chan *pb.Event
	nextSubID   uint64

	batchMu       sync.Mutex
	batchedEvents []*pb.Event
	batchTimer    *time.Timer
	batchInterval time.Duration
	eventCount    int64
	lastRateCheck time.Time

	pendingMu       sync.Mutex
	pendingVerdicts map[uint64]chan core.Verdict
	pendingConns    map[uint64]*core.Connection

	historyMu sync.RWMutex
	history   []connectionRecord

	pausedMu sync.RWMutex
	paused   bool

	resolverMu sync.RWMutex
	resolver   DNSResolverController
	dnsNAT     *firewall.DNSNAT

	configDir string
	log       *logger.Logger

	tunnelMgr   *tunnel.Manager
	splitTunnel *tunnel.SplitTunneling
	multiHopMgr *tunnel.MultiHopManager
	dnsCryptMgr *dns.DNSCryptManager
	socks5      *proxy.SOCKS5Server
	httpPx      *proxy.HTTPProxyServer
	categoryDB  *procmon.CategoryDB
}

func New(ruleEngine *rules.Engine, stats *statistics.Stats, dnsTracker *dns.Tracker, database *db.DB, version string, defaultVerdict core.Verdict) *Server {
	return &Server{
		ruleEngine:      ruleEngine,
		stats:           stats,
		dnsTracker:      dnsTracker,
		database:        database,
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

	s.grpcServer = grpc.NewServer(grpc.MaxSendMsgSize(64 * 1024 * 1024))
	pb.RegisterDaemonUIServer(s.grpcServer, s)

	go func() {
		if err := s.grpcServer.Serve(lis); err != nil {
			fmt.Fprintf(os.Stderr, "[server] gRPC Serve failed: %v\n", err)
		}
	}()
	fmt.Printf("[server] gRPC server listening on %s\n", address)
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
			Connection: coreConnToProto(conn, s.categoryDB),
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
				Connection:  coreConnToProto(conn, s.categoryDB),
				Verdict:     action,
				RuleName:    ruleName,
				TimestampMs: time.Now().UnixMilli(),
			},
		},
	}

	s.batchMu.Lock()
	s.eventCount++
	s.batchedEvents = append(s.batchedEvents, evt)
	if s.batchTimer == nil {
		interval := s.adaptiveBatchInterval()
		s.batchTimer = time.AfterFunc(interval, s.flushBatch)
	}
	s.batchMu.Unlock()
}

// adaptiveBatchInterval returns a flush interval scaled to event rate.
// Must be called with batchMu held. See #45.
func (s *Server) adaptiveBatchInterval() time.Duration {
	now := time.Now()
	elapsed := now.Sub(s.lastRateCheck)
	if elapsed >= 5*time.Second {
		rate := float64(s.eventCount) / elapsed.Seconds()
		switch {
		case rate > 100:
			s.batchInterval = 2 * time.Second
		case rate > 10:
			s.batchInterval = 1 * time.Second
		default:
			s.batchInterval = 500 * time.Millisecond
		}
		s.eventCount = 0
		s.lastRateCheck = now
	}
	if s.batchInterval == 0 {
		return 500 * time.Millisecond
	}
	return s.batchInterval
}

func (s *Server) flushBatch() {
	s.batchMu.Lock()
	batch := s.batchedEvents
	s.batchedEvents = nil
	s.batchTimer = nil
	s.batchMu.Unlock()

	if len(batch) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, evt := range batch {
		for _, ch := range s.subscribers {
			select {
			case ch <- evt:
			default:
			}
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

	if existing := s.ruleEngine.FindDuplicate(operator, operand, action); existing != nil {
		return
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
	if existing := s.ruleEngine.FindDuplicate(rule.Operator, rule.Operand, rule.Action); existing != nil {
		return &pb.RuleResponse{Ok: false, Message: fmt.Sprintf("duplicate rule exists: %s", existing.Name)}, nil
	}
	if err := s.ruleEngine.Add(rule); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	s.autoResolvePending()
	return &pb.RuleResponse{Ok: true}, nil
}

func (s *Server) autoResolvePending() {
	type resolution struct {
		ch      chan core.Verdict
		verdict core.Verdict
	}

	var toResolve []resolution

	s.pendingMu.Lock()
	for id, conn := range s.pendingConns {
		if rule := s.ruleEngine.Match(conn); rule != nil {
			if ch, ok := s.pendingVerdicts[id]; ok {
				verdict := core.VerdictDeny
				if rule.Action == "allow" {
					verdict = core.VerdictAllow
				}
				toResolve = append(toResolve, resolution{ch, verdict})
			}
		}
	}
	s.pendingMu.Unlock()

	for _, r := range toResolve {
		select {
		case r.ch <- r.verdict:
		default:
		}
	}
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

func (s *Server) ConfirmRule(_ context.Context, id *pb.RuleID) (*pb.RuleResponse, error) {
	if err := s.ruleEngine.ConfirmTrial(id.Id); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "trial confirmed"}, nil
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
	s.historyMu.Unlock()

	if s.database != nil {
		verdictStr := "deny"
		if verdict == core.VerdictAllow {
			verdictStr = "allow"
		}
		procName := ""
		procPath := ""
		cmdline := ""
		var pid int32
		if conn.Process != nil {
			procName = conn.Process.Comm
			procPath = conn.Process.Path
			cmdline = conn.Process.CmdLine
			pid = conn.Process.PID
		}
		s.database.InsertConnection(&db.ConnectionRow{
			Protocol:    conn.Protocol.String(),
			SrcIP:       conn.SrcIP.String(),
			SrcPort:     conn.SrcPort,
			DstIP:       conn.DstIP.String(),
			DstPort:     conn.DstPort,
			DstHost:     conn.DstHost,
			ProcessName: procName,
			ProcessPath: procPath,
			ProcessPID:  pid,
			Cmdline:     cmdline,
			Verdict:     verdictStr,
			RuleName:    ruleName,
			TimestampMS: time.Now().UnixMilli(),
		})
	}
}

func (s *Server) GetConnections(_ context.Context, req *pb.GetConnectionsRequest) (*pb.ConnectionList, error) {
	if s.database != nil {
		return s.getConnectionsFromDB(req)
	}
	return s.getConnectionsFromMemory(req)
}

func (s *Server) getConnectionsFromDB(req *pb.GetConnectionsRequest) (*pb.ConnectionList, error) {
	verdictFilter := ""
	if req.VerdictFilter != "" {
		v := strings.ToLower(req.VerdictFilter)
		if v == "allowed" || v == "allow" {
			verdictFilter = "allow"
		} else if v == "denied" || v == "deny" {
			verdictFilter = "deny"
		}
	}

	f := &db.ConnectionFilter{
		Process:  req.Process,
		DstHost:  req.DstHost,
		DstIP:    req.DstIp,
		DstPort:  int(req.DstPort),
		Verdict:  verdictFilter,
		Protocol: req.ProtocolFilter,
		Search:   req.Search,
		Since:    req.SinceMs,
		Until:    req.UntilMs,
		Limit:    int(req.Limit),
		Offset:   int(req.Offset),
	}

	rows, total, err := s.database.QueryConnections(f)
	if err != nil {
		fmt.Printf("[server] QueryConnections error: %v\n", err)
		return nil, fmt.Errorf("query connections: %w", err)
	}
	fmt.Printf("[server] QueryConnections: %d rows, total=%d (limit=%d offset=%d)\n", len(rows), total, f.Limit, f.Offset)

	records := make([]*pb.ConnectionRecord, len(rows))
	for i, r := range rows {
		action := pb.Action_ACTION_DENY
		if r.Verdict == "allow" {
			action = pb.Action_ACTION_ALLOW
		}
		records[i] = &pb.ConnectionRecord{
			Connection: &pb.Connection{
				Protocol: r.Protocol,
				SrcIp:    r.SrcIP,
				SrcPort:  uint32(r.SrcPort),
				DstIp:    r.DstIP,
				DstPort:  uint32(r.DstPort),
				DstHost:  r.DstHost,
				Process: &pb.ProcessInfo{
					Pid:     r.ProcessPID,
					Comm:    r.ProcessName,
					Path:    r.ProcessPath,
					Cmdline: r.Cmdline,
				},
			},
			Verdict:     action,
			RuleName:    r.RuleName,
			TimestampMs: r.TimestampMS,
		}
	}
	return &pb.ConnectionList{Records: records, TotalCount: total}, nil
}

func (s *Server) getConnectionsFromMemory(req *pb.GetConnectionsRequest) (*pb.ConnectionList, error) {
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
			Connection:  coreConnToProto(rec.conn, s.categoryDB),
			Verdict:     action,
			RuleName:    rec.ruleName,
			TimestampMs: rec.timestamp.UnixMilli(),
		}
	}
	return &pb.ConnectionList{Records: records, TotalCount: int64(len(s.history))}, nil
}

func (s *Server) StartStatsBroadcast(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		snapshotCounter := 0
		for range ticker.C {
			s.broadcastStats()
			snapshotCounter++
			if s.database != nil && snapshotCounter%15 == 0 {
				s.database.InsertStatsSnapshot(
					s.stats.Total(), s.stats.Allowed(), s.stats.Denied(),
					uint64(len(s.ruleEngine.All())),
				)
			}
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

func coreConnToProto(c *core.Connection, cdb *procmon.CategoryDB) *pb.Connection {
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
		pi := &pb.ProcessInfo{
			Pid:     c.ProcessID,
			Comm:    c.Process.Comm,
			Path:    c.Process.Path,
			Cmdline: c.Process.CmdLine,
		}
		if cdb != nil {
			if app := cdb.Lookup(c.Process.Path); app != nil {
				pi.Category = app.Category
				pi.AppName = app.Name
				pi.AppIcon = app.Icon
			}
		}
		pc.Process = pi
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
		Shadow:       r.Shadow,
		Trial:        r.Trial,
		ShadowHits:   r.ShadowHits(),
	}
}

func (s *Server) GetDNSRecords(_ context.Context, req *pb.GetDNSRequest) (*pb.DNSRecordList, error) {
	if s.database != nil {
		return s.getDNSFromDB(req)
	}
	return s.getDNSFromMemory(req)
}

func (s *Server) getDNSFromDB(req *pb.GetDNSRequest) (*pb.DNSRecordList, error) {
	f := &db.DNSFilter{
		Domain:  req.Domain,
		Process: req.Process,
		IP:      req.Ip,
		Search:  req.Search,
		Since:   req.SinceMs,
		Until:   req.UntilMs,
		Limit:   int(req.Limit),
		Offset:  int(req.Offset),
	}
	if f.Limit <= 0 {
		f.Limit = 100
	}

	rows, total, err := s.database.QueryDNS(f)
	if err != nil {
		return nil, fmt.Errorf("query dns: %w", err)
	}

	out := make([]*pb.DNSRecord, len(rows))
	for i, r := range rows {
		ips := strings.Split(r.IPs, ",")
		if len(ips) == 1 && ips[0] == "" {
			ips = nil
		}
		out[i] = &pb.DNSRecord{
			Domain:      r.Domain,
			Ips:         ips,
			QueryType:   r.QueryType,
			Process:     r.Process,
			ProcessPath: r.ProcessPath,
			TimestampMs: r.TimestampMS,
			Ttl:         r.TTL,
			LatencyMs:   r.LatencyMs,
		}
	}
	return &pb.DNSRecordList{
		Records:            out,
		TotalQueries:       s.dnsTracker.TotalQueries(),
		ActiveCacheEntries: uint64(s.dnsTracker.Len()),
		TotalCount:         total,
	}, nil
}

func (s *Server) getDNSFromMemory(req *pb.GetDNSRequest) (*pb.DNSRecordList, error) {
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
		TotalCount:         int64(len(records)),
	}, nil
}

func (s *Server) RecordDNS(domain string, ips []string, queryType string, process, procPath string, ttl uint32, latencyMs float64) {
	if s.database == nil {
		return
	}
	s.database.InsertDNS(&db.DNSRow{
		Domain:      domain,
		IPs:         strings.Join(ips, ","),
		QueryType:   queryType,
		Process:     process,
		ProcessPath: procPath,
		TTL:         ttl,
		TimestampMS: time.Now().UnixMilli(),
		LatencyMs:   latencyMs,
	})
}

func (s *Server) ExportPCAP(_ context.Context, req *pb.ExportPCAPRequest) (*pb.ExportPCAPResponse, error) {
	if s.database == nil {
		return &pb.ExportPCAPResponse{}, fmt.Errorf("database not configured")
	}

	verdictFilter := ""
	if req.VerdictFilter != "" {
		v := strings.ToLower(req.VerdictFilter)
		if v == "allowed" || v == "allow" {
			verdictFilter = "allow"
		} else if v == "denied" || v == "deny" {
			verdictFilter = "deny"
		}
	}

	f := &db.ConnectionFilter{
		Process:  req.Process,
		DstHost:  req.DstHost,
		DstIP:    req.DstIp,
		DstPort:  int(req.DstPort),
		Verdict:  verdictFilter,
		Protocol: req.ProtocolFilter,
		Search:   req.Search,
		Since:    req.SinceMs,
		Until:    req.UntilMs,
		Limit:    int(req.MaxPackets),
	}
	if f.Limit <= 0 {
		f.Limit = 10000
	}

	rows, err := s.database.ExportConnectionsForPCAP(f)
	if err != nil {
		return nil, fmt.Errorf("export pcap: %w", err)
	}

	var buf bytes.Buffer
	if err := db.WritePCAP(&buf, rows); err != nil {
		return nil, fmt.Errorf("write pcap: %w", err)
	}

	return &pb.ExportPCAPResponse{
		PcapData:    buf.Bytes(),
		PacketCount: int32(len(rows)),
	}, nil
}

func (s *Server) GetDBStats(_ context.Context, _ *pb.Empty) (*pb.DBStatsResponse, error) {
	if s.database == nil {
		return &pb.DBStatsResponse{}, nil
	}

	totalConns, _ := s.database.TotalConnections()
	totalDNS, _ := s.database.TotalDNSQueries()

	return &pb.DBStatsResponse{
		SizeMb:           s.database.DBSizeMB(),
		MaxSizeMb:        int32(s.database.MaxSizeMB()),
		TotalConnections: totalConns,
		TotalDnsQueries:  totalDNS,
	}, nil
}

func (s *Server) SetDBMaxSize(_ context.Context, req *pb.DBMaxSizeRequest) (*pb.RuleResponse, error) {
	if s.database == nil {
		return &pb.RuleResponse{Ok: false, Message: "database not available"}, nil
	}
	s.database.SetMaxSizeMB(int(req.MaxSizeMb))
	return &pb.RuleResponse{Ok: true, Message: fmt.Sprintf("max size set to %d MB", req.MaxSizeMb)}, nil
}

func (s *Server) QuerySQL(_ context.Context, req *pb.SQLRequest) (*pb.SQLResponse, error) {
	if s.database == nil {
		return &pb.SQLResponse{Error: "database not available"}, nil
	}

	maxRows := int(req.MaxRows)
	result, err := s.database.QueryRaw(req.Query, maxRows)
	if err != nil {
		return &pb.SQLResponse{Error: err.Error()}, nil
	}

	rows := make([]*pb.SQLRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = &pb.SQLRow{Values: r}
	}

	return &pb.SQLResponse{
		Columns:  result.Columns,
		Rows:     rows,
		RowCount: int32(len(rows)),
	}, nil
}

func (s *Server) SetResolver(r DNSResolverController) {
	s.resolverMu.Lock()
	defer s.resolverMu.Unlock()
	s.resolver = r
}

func (s *Server) SetDNSNAT(nat *firewall.DNSNAT) {
	s.resolverMu.Lock()
	defer s.resolverMu.Unlock()
	s.dnsNAT = nat
}

func (s *Server) SetConfigDir(dir string)    { s.configDir = dir }
func (s *Server) SetLogger(l *logger.Logger) { s.log = l }

func (s *Server) GetDNSConfig(_ context.Context, _ *pb.Empty) (*pb.DNSConfigResponse, error) {
	s.resolverMu.RLock()
	defer s.resolverMu.RUnlock()

	if s.resolver == nil {
		return &pb.DNSConfigResponse{
			Enabled: false,
		}, nil
	}

	cfg := s.resolver.Config()
	return &pb.DNSConfigResponse{
		Enabled:    cfg.Enabled,
		ListenAddr: cfg.ListenAddr,
		Protocol:   cfg.Protocol,
		Upstream:   cfg.Upstream,
		Fallback:   cfg.Fallback,
		Running:    s.resolver.Running(),
	}, nil
}

func (s *Server) SetDNSConfig(_ context.Context, req *pb.DNSConfigRequest) (*pb.RuleResponse, error) {
	s.resolverMu.Lock()
	defer s.resolverMu.Unlock()

	// Load current config, update DNS section, save back
	cfg, err := config.Load(s.configDir)
	if err != nil {
		return &pb.RuleResponse{Ok: false, Message: fmt.Sprintf("load config: %v", err)}, nil
	}
	cfg.DNS.Enabled = req.Enabled
	cfg.DNS.Protocol = req.Protocol
	cfg.DNS.Upstream = req.Upstream
	cfg.DNS.Fallback = req.Fallback
	if cfg.DNS.ListenAddr == "" {
		cfg.DNS.ListenAddr = "127.0.0.2:53"
	}

	if err := cfg.Save(s.configDir); err != nil {
		return &pb.RuleResponse{Ok: false, Message: fmt.Sprintf("save config: %v", err)}, nil
	}

	// Stop existing resolver and NAT
	if r, ok := s.resolver.(*dns.Resolver); ok && r != nil {
		r.Stop()
	}
	if s.dnsNAT != nil {
		_ = s.dnsNAT.Disable()
		s.dnsNAT = nil
	}
	s.resolver = nil

	if !req.Enabled {
		if s.log != nil {
			s.log.Info("DNS resolver disabled")
		}
		return &pb.RuleResponse{Ok: true, Message: "DNS resolver disabled"}, nil
	}

	// Start new resolver
	resolverCfg := dns.ResolverConfig{
		Enabled:    true,
		ListenAddr: cfg.DNS.ListenAddr,
		Protocol:   req.Protocol,
		Upstream:   req.Upstream,
		Fallback:   req.Fallback,
	}
	resolver, err := dns.NewResolver(resolverCfg, s.dnsTracker, s.log)
	if err != nil {
		return &pb.RuleResponse{Ok: false, Message: fmt.Sprintf("init resolver: %v", err)}, nil
	}
	if err := resolver.Start(); err != nil {
		return &pb.RuleResponse{Ok: false, Message: fmt.Sprintf("start resolver: %v", err)}, nil
	}
	s.resolver = resolver

	// Set up DNS NAT to redirect port 53 traffic
	nat, err := firewall.NewDNSNAT(resolverCfg.ListenAddr)
	if err != nil {
		if s.log != nil {
			s.log.Warn("DNS NAT init failed: %v", err)
		}
	} else {
		if err := nat.Enable(); err != nil {
			if s.log != nil {
				s.log.Warn("DNS NAT enable failed: %v", err)
			}
		} else {
			s.dnsNAT = nat
			resolver.StartIPv6(nat.IPv6ListenAddr())
			if s.log != nil {
				s.log.Info("DNS NAT active, redirecting port 53 to %s", resolverCfg.ListenAddr)
			}
		}
	}

	if s.log != nil {
		s.log.Info("DNS resolver started: %s via %s", req.Upstream, req.Protocol)
	}
	return &pb.RuleResponse{Ok: true, Message: "DNS resolver started"}, nil
}

func (s *Server) BulkAddRules(_ context.Context, req *pb.BulkAddRulesRequest) (*pb.BulkAddRulesResponse, error) {
	operands := req.Operands

	// If raw_text is provided, parse it into operands
	if req.RawText != "" {
		operands = parseBulkText(req.RawText, req.Format)
	}

	if len(operands) == 0 {
		return &pb.BulkAddRulesResponse{Ok: false, Message: "no entries to import"}, nil
	}

	action := req.Action
	if action == "" {
		action = "deny"
	}
	operator := req.Operator
	if operator == "" {
		operator = "dest_host"
	}
	priority := int(req.Priority)
	if priority == 0 {
		priority = 50
	}

	var bulkRules []*rules.Rule
	for _, operand := range operands {
		operand = strings.TrimSpace(operand)
		if operand == "" || operand[0] == '#' || operand[0] == '!' {
			continue
		}
		ruleID := fmt.Sprintf("bulk-%s-%s-%d", operator, operand, time.Now().UnixNano())
		ruleName := fmt.Sprintf("%s %s", action, operand)
		bulkRules = append(bulkRules, &rules.Rule{
			ID:       ruleID,
			Name:     ruleName,
			Enabled:  true,
			Action:   action,
			Duration: "always",
			Operator: operator,
			Operand:  operand,
			Priority: priority,
		})
	}

	result := s.ruleEngine.BulkAdd(bulkRules)
	return &pb.BulkAddRulesResponse{
		Ok:      true,
		Added:   int32(result.Added),
		Skipped: int32(result.Skipped),
		Message: fmt.Sprintf("added %d rules, skipped %d duplicates", result.Added, result.Skipped),
	}, nil
}

func parseBulkText(text, format string) []string {
	lines := strings.Split(text, "\n")
	var result []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		switch format {
		case "hosts":
			fields := strings.Fields(line)
			if len(fields) >= 2 && (fields[0] == "0.0.0.0" || fields[0] == "127.0.0.1") {
				result = append(result, fields[1])
			}
		case "csv":
			fields := strings.Split(line, ",")
			if len(fields) > 0 {
				result = append(result, strings.TrimSpace(fields[0]))
			}
		default:
			result = append(result, line)
		}
	}
	return result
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
		Shadow:    r.Shadow,
		Trial:     r.Trial,
	}
}

func (s *Server) SetTunnelManager(mgr *tunnel.Manager) {
	s.tunnelMgr = mgr
}

func (s *Server) ListTunnels(_ context.Context, _ *pb.Empty) (*pb.TunnelList, error) {
	if s.tunnelMgr == nil {
		return &pb.TunnelList{}, nil
	}
	states := s.tunnelMgr.List()
	out := make([]*pb.TunnelState, len(states))
	for i, ts := range states {
		out[i] = &pb.TunnelState{
			Name:      ts.Name,
			Active:    ts.Active,
			Endpoint:  ts.Endpoint,
			Address:   ts.Address,
			PublicKey: ts.PublicKey,
		}
	}
	return &pb.TunnelList{Tunnels: out}, nil
}

func (s *Server) ImportTunnel(_ context.Context, req *pb.TunnelConfig) (*pb.RuleResponse, error) {
	if s.tunnelMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "tunnel manager not initialized"}, nil
	}
	cfg := &tunnel.WireGuardConfig{
		Name:       req.Name,
		PrivateKey: req.PrivateKey,
		Address:    req.Address,
		DNS:        req.Dns,
		MTU:        int(req.Mtu),
	}
	for _, p := range req.Peers {
		cfg.Peers = append(cfg.Peers, tunnel.PeerConfig{
			PublicKey:           p.PublicKey,
			PresharedKey:        p.PresharedKey,
			Endpoint:            p.Endpoint,
			AllowedIPs:          p.AllowedIps,
			PersistentKeepalive: int(p.PersistentKeepalive),
		})
	}
	if err := s.tunnelMgr.ImportConfig(cfg); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "tunnel imported: " + req.Name}, nil
}

func (s *Server) RemoveTunnel(_ context.Context, req *pb.TunnelName) (*pb.RuleResponse, error) {
	if s.tunnelMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "tunnel manager not initialized"}, nil
	}
	if err := s.tunnelMgr.RemoveTunnel(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "tunnel removed: " + req.Name}, nil
}

func (s *Server) TunnelUp(_ context.Context, req *pb.TunnelName) (*pb.RuleResponse, error) {
	if s.tunnelMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "tunnel manager not initialized"}, nil
	}
	if err := s.tunnelMgr.Up(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "tunnel up: " + req.Name}, nil
}

func (s *Server) TunnelDown(_ context.Context, req *pb.TunnelName) (*pb.RuleResponse, error) {
	if s.tunnelMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "tunnel manager not initialized"}, nil
	}
	if err := s.tunnelMgr.Down(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "tunnel down: " + req.Name}, nil
}

func (s *Server) SetSplitTunneling(st *tunnel.SplitTunneling) {
	s.splitTunnel = st
}

func (s *Server) GetSplitRoutes(_ context.Context, _ *pb.Empty) (*pb.SplitRouteList, error) {
	if s.splitTunnel == nil {
		return &pb.SplitRouteList{}, nil
	}
	routes := s.splitTunnel.ListRoutes()
	out := make([]*pb.SplitRoute, len(routes))
	for i, r := range routes {
		out[i] = &pb.SplitRoute{
			ProcessPath: r.ProcessPath,
			TunnelName:  r.TunnelName,
		}
	}
	return &pb.SplitRouteList{
		Routes:  out,
		Enabled: s.splitTunnel.IsEnabled(),
	}, nil
}

func (s *Server) AddSplitRoute(_ context.Context, req *pb.SplitRouteRequest) (*pb.RuleResponse, error) {
	if s.splitTunnel == nil {
		return &pb.RuleResponse{Ok: false, Message: "split tunneling not initialized"}, nil
	}
	if err := s.splitTunnel.AddRoute(req.ProcessPath, req.TunnelName); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: fmt.Sprintf("route added: %s → %s", req.ProcessPath, req.TunnelName)}, nil
}

func (s *Server) RemoveSplitRoute(_ context.Context, req *pb.SplitRouteRequest) (*pb.RuleResponse, error) {
	if s.splitTunnel == nil {
		return &pb.RuleResponse{Ok: false, Message: "split tunneling not initialized"}, nil
	}
	if err := s.splitTunnel.RemoveRoute(req.ProcessPath); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "route removed: " + req.ProcessPath}, nil
}

func (s *Server) SetSplitEnabled(_ context.Context, req *pb.SplitEnabledRequest) (*pb.RuleResponse, error) {
	if s.splitTunnel == nil {
		return &pb.RuleResponse{Ok: false, Message: "split tunneling not initialized"}, nil
	}
	var err error
	if req.Enabled {
		err = s.splitTunnel.Enable()
	} else {
		err = s.splitTunnel.Disable()
	}
	if err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	state := "disabled"
	if req.Enabled {
		state = "enabled"
	}
	return &pb.RuleResponse{Ok: true, Message: "split tunneling " + state}, nil
}

func (s *Server) GetSplitEnabled(_ context.Context, _ *pb.Empty) (*pb.SplitEnabledResponse, error) {
	if s.splitTunnel == nil {
		return &pb.SplitEnabledResponse{Enabled: false}, nil
	}
	return &pb.SplitEnabledResponse{Enabled: s.splitTunnel.IsEnabled()}, nil
}

func (s *Server) SetMultiHopManager(mgr *tunnel.MultiHopManager) {
	s.multiHopMgr = mgr
}

func (s *Server) ListMultiHopChains(_ context.Context, _ *pb.Empty) (*pb.MultiHopChainList, error) {
	if s.multiHopMgr == nil {
		return &pb.MultiHopChainList{}, nil
	}
	states := s.multiHopMgr.List()
	list := &pb.MultiHopChainList{}
	for _, st := range states {
		chain := &pb.MultiHopChainState{
			Name:   st.Name,
			Active: st.Active,
		}
		for _, h := range st.Hops {
			chain.Hops = append(chain.Hops, &pb.MultiHopHop{
				TunnelName:    h.TunnelName,
				InterfaceName: h.Interface,
				Endpoint:      h.Endpoint,
			})
		}
		list.Chains = append(list.Chains, chain)
	}
	return list, nil
}

func (s *Server) SetCategoryDB(cdb *procmon.CategoryDB) {
	s.categoryDB = cdb
}

func (s *Server) GetAppCategories(_ context.Context, _ *pb.Empty) (*pb.AppCategoryList, error) {
	if s.categoryDB == nil {
		return &pb.AppCategoryList{}, nil
	}
	apps := s.categoryDB.AllApps()
	list := &pb.AppCategoryList{Total: int32(len(apps))}
	for _, a := range apps {
		list.Apps = append(list.Apps, &pb.AppCategory{
			ExecPath:   a.Exec,
			Name:       a.Name,
			Icon:       a.Icon,
			Category:   a.Category,
			Categories: a.Categories,
		})
	}
	return list, nil
}

func (s *Server) AddMultiHopChain(_ context.Context, req *pb.MultiHopChainRequest) (*pb.RuleResponse, error) {
	if s.multiHopMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "multi-hop manager not initialized"}, nil
	}
	if err := s.multiHopMgr.AddChain(req.Name, req.TunnelNames); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "chain added: " + req.Name}, nil
}

func (s *Server) RemoveMultiHopChain(_ context.Context, req *pb.TunnelName) (*pb.RuleResponse, error) {
	if s.multiHopMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "multi-hop manager not initialized"}, nil
	}
	if err := s.multiHopMgr.RemoveChain(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "chain removed: " + req.Name}, nil
}

func (s *Server) ConnectMultiHopChain(_ context.Context, req *pb.TunnelName) (*pb.RuleResponse, error) {
	if s.multiHopMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "multi-hop manager not initialized"}, nil
	}
	if err := s.multiHopMgr.Connect(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "chain connected: " + req.Name}, nil
}

func (s *Server) DisconnectMultiHopChain(_ context.Context, req *pb.TunnelName) (*pb.RuleResponse, error) {
	if s.multiHopMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "multi-hop manager not initialized"}, nil
	}
	if err := s.multiHopMgr.Disconnect(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "chain disconnected: " + req.Name}, nil
}

func (s *Server) SetDNSCryptManager(mgr *dns.DNSCryptManager) {
	s.dnsCryptMgr = mgr
}

func (s *Server) GetDNSCryptStatus(_ context.Context, _ *pb.Empty) (*pb.DNSCryptStatusResponse, error) {
	if s.dnsCryptMgr == nil {
		return &pb.DNSCryptStatusResponse{}, nil
	}
	servers := s.dnsCryptMgr.ListServers()
	resp := &pb.DNSCryptStatusResponse{
		Running:    s.dnsCryptMgr.IsRunning(),
		ListenAddr: s.dnsCryptMgr.ListenAddr(),
	}
	for _, srv := range servers {
		resp.Servers = append(resp.Servers, &pb.DNSCryptServerInfo{
			Name:      srv.Name,
			Stamp:     srv.Stamp,
			IsDefault: srv.IsDefault,
		})
	}
	return resp, nil
}

func (s *Server) GetProxyStatus(_ context.Context, _ *pb.Empty) (*pb.ProxyStatusResponse, error) {
	resp := &pb.ProxyStatusResponse{}
	if s.socks5 != nil {
		resp.Socks5Running = s.socks5.Running()
		resp.Socks5Connections = s.socks5.ConnCount()
	}
	if s.httpPx != nil {
		resp.HttpRunning = s.httpPx.Running()
		resp.HttpConnections = s.httpPx.ConnCount()
	}
	return resp, nil
}

func (s *Server) AddDNSCryptServer(_ context.Context, req *pb.DNSCryptServerRequest) (*pb.RuleResponse, error) {
	if s.dnsCryptMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "dnscrypt not initialized"}, nil
	}
	if err := s.dnsCryptMgr.AddServer(req.Name, req.Stamp); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "server added: " + req.Name}, nil
}

func (s *Server) RemoveDNSCryptServer(_ context.Context, req *pb.NameRequest) (*pb.RuleResponse, error) {
	if s.dnsCryptMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "dnscrypt not initialized"}, nil
	}
	if err := s.dnsCryptMgr.RemoveServer(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "server removed: " + req.Name}, nil
}

func (s *Server) SetDNSCryptDefault(_ context.Context, req *pb.NameRequest) (*pb.RuleResponse, error) {
	if s.dnsCryptMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "dnscrypt not initialized"}, nil
	}
	if err := s.dnsCryptMgr.SetDefault(req.Name); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "default set: " + req.Name}, nil
}

func (s *Server) StartDNSCrypt(_ context.Context, _ *pb.Empty) (*pb.RuleResponse, error) {
	if s.dnsCryptMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "dnscrypt not initialized"}, nil
	}
	if err := s.dnsCryptMgr.Start(); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "dnscrypt-proxy started"}, nil
}

func (s *Server) StopDNSCrypt(_ context.Context, _ *pb.Empty) (*pb.RuleResponse, error) {
	if s.dnsCryptMgr == nil {
		return &pb.RuleResponse{Ok: false, Message: "dnscrypt not initialized"}, nil
	}
	if err := s.dnsCryptMgr.Stop(); err != nil {
		return &pb.RuleResponse{Ok: false, Message: err.Error()}, nil
	}
	return &pb.RuleResponse{Ok: true, Message: "dnscrypt-proxy stopped"}, nil
}

func (s *Server) SetProxyConfig(_ context.Context, req *pb.ProxyConfigRequest) (*pb.RuleResponse, error) {
	log := logger.New("info")

	if req.Socks5Enabled {
		if s.socks5 == nil || !s.socks5.Running() {
			addr := req.Socks5Addr
			if addr == "" {
				addr = "127.0.0.1:1080"
			}
			if s.socks5 != nil {
				s.socks5.Stop()
			}
			s.socks5 = proxy.NewSOCKS5Server(addr, req.Socks5Upstream, log)
			if err := s.socks5.Start(); err != nil {
				return &pb.RuleResponse{Ok: false, Message: "SOCKS5: " + err.Error()}, nil
			}
		}
	} else if s.socks5 != nil {
		s.socks5.Stop()
	}

	if req.HttpEnabled {
		if s.httpPx == nil || !s.httpPx.Running() {
			addr := req.HttpAddr
			if addr == "" {
				addr = "127.0.0.1:8118"
			}
			if s.httpPx != nil {
				s.httpPx.Stop()
			}
			s.httpPx = proxy.NewHTTPProxyServer(addr, req.HttpUpstream, log)
			if err := s.httpPx.Start(); err != nil {
				return &pb.RuleResponse{Ok: false, Message: "HTTP: " + err.Error()}, nil
			}
		}
	} else if s.httpPx != nil {
		s.httpPx.Stop()
	}

	return &pb.RuleResponse{Ok: true, Message: "proxy configuration updated"}, nil
}

func (s *Server) GetAppCategory(_ context.Context, req *pb.AppCategoryRequest) (*pb.AppCategory, error) {
	if s.categoryDB == nil {
		return &pb.AppCategory{}, nil
	}
	app := s.categoryDB.Lookup(req.ExecPath)
	if app == nil {
		return &pb.AppCategory{ExecPath: req.ExecPath, Category: "Other"}, nil
	}
	return &pb.AppCategory{
		ExecPath:   app.Exec,
		Name:       app.Name,
		Icon:       app.Icon,
		Category:   app.Category,
		Categories: app.Categories,
	}, nil
}
