package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	pb "github.com/Vexillum-Labs/libresnitch/proto"
)

type App struct {
	ctx        context.Context
	client     pb.DaemonUIClient
	grpcConn   *grpc.ClientConn
	daemonAddr string

	mu        sync.RWMutex
	connected bool
}

func NewApp(daemonAddr string) *App {
	if daemonAddr == "" {
		daemonAddr = "localhost:50051"
	}
	return &App{daemonAddr: daemonAddr}
}

func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	go a.connectLoop()
}

func (a *App) Shutdown(ctx context.Context) {
	if a.grpcConn != nil {
		a.grpcConn.Close()
	}
}

func (a *App) connectLoop() {
	for {
		if err := a.connect(); err != nil {
			a.setConnected(false)
			runtime.EventsEmit(a.ctx, "daemon:status", map[string]any{
				"connected": false,
				"error":     err.Error(),
			})
			time.Sleep(3 * time.Second)
			continue
		}

		a.setConnected(true)
		runtime.EventsEmit(a.ctx, "daemon:status", map[string]any{
			"connected": true,
		})

		a.subscribeEvents()
		a.setConnected(false)
		time.Sleep(2 * time.Second)
	}
}

func (a *App) connect() error {
	if a.grpcConn != nil {
		a.grpcConn.Close()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, a.daemonAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		return fmt.Errorf("connect to daemon: %w", err)
	}

	a.grpcConn = conn
	a.client = pb.NewDaemonUIClient(conn)
	return nil
}

func (a *App) subscribeEvents() {
	stream, err := a.client.Subscribe(context.Background(), &pb.SubscribeRequest{})
	if err != nil {
		return
	}

	for {
		evt, err := stream.Recv()
		if err == io.EOF {
			return
		}
		if err != nil {
			return
		}

		switch e := evt.Event.(type) {
		case *pb.Event_Connection:
			runtime.EventsEmit(a.ctx, "connection:prompt", connToMap(e.Connection))
		case *pb.Event_ConnectionDecided:
			rec := map[string]any{
				"verdict":      e.ConnectionDecided.Verdict.String(),
				"rule_name":    e.ConnectionDecided.RuleName,
				"timestamp_ms": e.ConnectionDecided.TimestampMs,
			}
			if e.ConnectionDecided.Connection != nil {
				c := e.ConnectionDecided.Connection
				rec["id"] = c.Id
				rec["protocol"] = c.Protocol
				rec["src_ip"] = c.SrcIp
				rec["src_port"] = c.SrcPort
				rec["dst_ip"] = c.DstIp
				rec["dst_port"] = c.DstPort
				rec["dst_host"] = c.DstHost
				if c.Process != nil {
					rec["process"] = map[string]any{
						"pid":     c.Process.Pid,
						"comm":    c.Process.Comm,
						"path":    c.Process.Path,
						"cmdline": c.Process.Cmdline,
					}
				}
			}
			runtime.EventsEmit(a.ctx, "connection:new", rec)
		case *pb.Event_StatsUpdate:
			runtime.EventsEmit(a.ctx, "stats:update", map[string]any{
				"total":   e.StatsUpdate.TotalConnections,
				"allowed": e.StatsUpdate.Allowed,
				"denied":  e.StatsUpdate.Denied,
				"rules":   e.StatsUpdate.ActiveRules,
				"uptime":  e.StatsUpdate.UptimeSeconds,
			})
		case *pb.Event_Status:
			runtime.EventsEmit(a.ctx, "daemon:info", map[string]any{
				"running":     e.Status.Running,
				"version":     e.Status.Version,
				"interceptor": e.Status.Interceptor,
				"paused":      e.Status.Paused,
			})
		}
	}
}

func (a *App) setConnected(c bool) {
	a.mu.Lock()
	a.connected = c
	a.mu.Unlock()
}

func (a *App) IsConnected() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.connected
}

func (a *App) GetVersion() string {
	return "0.1.0-dev"
}

func (a *App) GetDaemonStatus() map[string]any {
	if !a.IsConnected() {
		return map[string]any{"connected": false}
	}
	stats, err := a.client.GetStatistics(context.Background(), &pb.StatsRequest{})
	if err != nil {
		return map[string]any{"connected": true, "error": err.Error()}
	}
	paused := false
	if ps, err := a.client.GetPaused(context.Background(), &pb.Empty{}); err == nil {
		paused = ps.Paused
	}
	return map[string]any{
		"connected": true,
		"total":     stats.TotalConnections,
		"allowed":   stats.Allowed,
		"denied":    stats.Denied,
		"rules":     stats.ActiveRules,
		"uptime":    stats.UptimeSeconds,
		"paused":    paused,
	}
}

func (a *App) SetPaused(paused bool) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.SetPaused(context.Background(), &pb.PauseRequest{Paused: paused})
	if err != nil {
		return err
	}
	if !resp.Ok {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (a *App) GetPaused() bool {
	if !a.IsConnected() {
		return false
	}
	ps, err := a.client.GetPaused(context.Background(), &pb.Empty{})
	if err != nil {
		return false
	}
	return ps.Paused
}

func (a *App) GetRules() ([]map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.ListRules(context.Background(), &pb.ListRulesRequest{})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(resp.Rules))
	for i, r := range resp.Rules {
		out[i] = map[string]any{
			"id":       r.Id,
			"name":     r.Name,
			"enabled":  r.Enabled,
			"action":   r.Action.String(),
			"operator": r.OperatorType,
			"operand":  r.Operand,
		}
	}
	return out, nil
}

func (a *App) SubmitVerdict(connectionID uint64, action string, duration string) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}

	pbAction := pb.Action_ACTION_DENY
	if action == "allow" {
		pbAction = pb.Action_ACTION_ALLOW
	}

	pbDuration := pb.Duration_DURATION_ONCE
	switch duration {
	case "session":
		pbDuration = pb.Duration_DURATION_SESSION
	case "always":
		pbDuration = pb.Duration_DURATION_ALWAYS
	}

	_, err := a.client.SubmitVerdict(context.Background(), &pb.Verdict{
		ConnectionId: connectionID,
		Action:       pbAction,
		Duration:     pbDuration,
	})
	return err
}

func (a *App) AddRule(name, action, operator, operand, duration string) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}

	pbAction := pb.Action_ACTION_DENY
	if action == "allow" {
		pbAction = pb.Action_ACTION_ALLOW
	}

	pbDuration := pb.Duration_DURATION_ALWAYS
	switch duration {
	case "session":
		pbDuration = pb.Duration_DURATION_SESSION
	case "once":
		pbDuration = pb.Duration_DURATION_ONCE
	}

	ruleID := fmt.Sprintf("ui-%s-%d", action, time.Now().UnixMilli())

	var expiresAt int64
	switch duration {
	case "5m":
		expiresAt = time.Now().Add(5 * time.Minute).Unix()
		name = fmt.Sprintf("%s (5m)", name)
	case "30m":
		expiresAt = time.Now().Add(30 * time.Minute).Unix()
		name = fmt.Sprintf("%s (30m)", name)
	case "1h":
		expiresAt = time.Now().Add(1 * time.Hour).Unix()
		name = fmt.Sprintf("%s (1h)", name)
	}

	resp, err := a.client.AddRule(context.Background(), &pb.Rule{
		Id:           ruleID,
		Name:         name,
		Enabled:      true,
		Action:       pbAction,
		Duration:     pbDuration,
		OperatorType: operator,
		Operand:      operand,
		ExpiresAt:    expiresAt,
	})
	if err != nil {
		return err
	}
	if !resp.Ok {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (a *App) RemoveRule(id string) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.RemoveRule(context.Background(), &pb.RuleID{Id: id})
	if err != nil {
		return err
	}
	if !resp.Ok {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (a *App) ToggleRule(id string) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.ToggleRule(context.Background(), &pb.RuleID{Id: id})
	if err != nil {
		return err
	}
	if !resp.Ok {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (a *App) GetConnections(limit int) ([]map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.GetConnections(context.Background(), &pb.GetConnectionsRequest{
		Limit: uint32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(resp.Records))
	for i, r := range resp.Records {
		rec := map[string]any{
			"verdict":      r.Verdict.String(),
			"rule_name":    r.RuleName,
			"timestamp_ms": r.TimestampMs,
		}
		if r.Connection != nil {
			rec["id"] = r.Connection.Id
			rec["protocol"] = r.Connection.Protocol
			rec["src_ip"] = r.Connection.SrcIp
			rec["src_port"] = r.Connection.SrcPort
			rec["dst_ip"] = r.Connection.DstIp
			rec["dst_port"] = r.Connection.DstPort
			rec["dst_host"] = r.Connection.DstHost
			if r.Connection.Process != nil {
				rec["process"] = map[string]any{
					"pid":     r.Connection.Process.Pid,
					"comm":    r.Connection.Process.Comm,
					"path":    r.Connection.Process.Path,
					"cmdline": r.Connection.Process.Cmdline,
				}
			}
		}
		out[i] = rec
	}
	return out, nil
}

func (a *App) GetDNSRecords(limit int) (map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.GetDNSRecords(context.Background(), &pb.GetDNSRequest{
		Limit: uint32(limit),
	})
	if err != nil {
		return nil, err
	}
	records := make([]map[string]any, len(resp.Records))
	for i, r := range resp.Records {
		records[i] = map[string]any{
			"domain":       r.Domain,
			"ips":          r.Ips,
			"query_type":   r.QueryType,
			"process":      r.Process,
			"process_path": r.ProcessPath,
			"timestamp_ms": r.TimestampMs,
			"ttl":          r.Ttl,
		}
	}
	return map[string]any{
		"records":              records,
		"total_queries":        resp.TotalQueries,
		"active_cache_entries": resp.ActiveCacheEntries,
	}, nil
}

type UISettings struct {
	DaemonAddr    string `json:"daemon_addr"`
	DefaultAction string `json:"default_action"`
	PromptTimeout int    `json:"prompt_timeout"`
}

func settingsPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = os.Getenv("HOME")
	}
	return filepath.Join(configDir, "libresnitch", "ui-settings.json")
}

func (a *App) LoadSettings() map[string]any {
	defaults := map[string]any{
		"daemon_addr":    "localhost:50051",
		"default_action": "prompt",
		"prompt_timeout": 15,
	}
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		return defaults
	}
	var s UISettings
	if err := json.Unmarshal(data, &s); err != nil {
		return defaults
	}
	return map[string]any{
		"daemon_addr":    s.DaemonAddr,
		"default_action": s.DefaultAction,
		"prompt_timeout": s.PromptTimeout,
	}
}

func (a *App) SaveSettings(daemonAddr string, defaultAction string, promptTimeout int) error {
	s := UISettings{
		DaemonAddr:    daemonAddr,
		DefaultAction: defaultAction,
		PromptTimeout: promptTimeout,
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := settingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func connToMap(c *pb.Connection) map[string]any {
	m := map[string]any{
		"id":       c.Id,
		"protocol": c.Protocol,
		"src_ip":   c.SrcIp,
		"src_port": c.SrcPort,
		"dst_ip":   c.DstIp,
		"dst_port": c.DstPort,
		"dst_host": c.DstHost,
	}
	if c.Process != nil {
		m["process"] = map[string]any{
			"pid":     c.Process.Pid,
			"comm":    c.Process.Comm,
			"path":    c.Process.Path,
			"cmdline": c.Process.Cmdline,
		}
	}
	return m
}
