package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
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

	mu             sync.RWMutex
	connected      bool
	windowVisible  bool
	promptOnly     bool
	savedW, savedH int
}

func NewApp(daemonAddr string, startHidden bool) *App {
	if daemonAddr == "" {
		daemonAddr = "localhost:50051"
	}
	return &App{
		daemonAddr:    daemonAddr,
		windowVisible: !startHidden,
		savedW:        1024,
		savedH:        768,
	}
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
		fmt.Println("[UI] Connecting to daemon at", a.daemonAddr)
		if err := a.connect(); err != nil {
			fmt.Println("[UI] Connection failed:", err)
			a.setConnected(false)
			runtime.EventsEmit(a.ctx, "daemon:status", map[string]any{
				"connected": false,
				"error":     err.Error(),
			})
			time.Sleep(3 * time.Second)
			continue
		}

		fmt.Println("[UI] Connected to daemon")
		a.setConnected(true)
		runtime.EventsEmit(a.ctx, "daemon:status", map[string]any{
			"connected": true,
		})

		a.subscribeEvents()
		fmt.Println("[UI] Event stream ended, reconnecting...")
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
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(64*1024*1024)),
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
		fmt.Println("[UI] Subscribe failed:", err)
		return
	}
	fmt.Println("[UI] Event stream started")

	for {
		evt, err := stream.Recv()
		if err == io.EOF {
			fmt.Println("[UI] Event stream EOF")
			return
		}
		if err != nil {
			fmt.Println("[UI] Event stream error:", err)
			return
		}

		switch e := evt.Event.(type) {
		case *pb.Event_Connection:
			go a.showForPrompt()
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
						"pid":      c.Process.Pid,
						"comm":     c.Process.Comm,
						"path":     c.Process.Path,
						"cmdline":  c.Process.Cmdline,
						"category": c.Process.Category,
						"app_name": c.Process.AppName,
						"app_icon": c.Process.AppIcon,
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

func (a *App) showForPrompt() {
	a.mu.Lock()
	wasVisible := a.windowVisible
	a.windowVisible = true
	if !wasVisible {
		a.promptOnly = true
	}
	a.mu.Unlock()

	if !wasVisible {
		if w, h := runtime.WindowGetSize(a.ctx); w > 0 && h > 0 {
			a.mu.Lock()
			a.savedW = w
			a.savedH = h
			a.mu.Unlock()
		}
		runtime.WindowSetMinSize(a.ctx, 520, 500)
		runtime.WindowSetMaxSize(a.ctx, 520, 500)
		runtime.WindowSetSize(a.ctx, 520, 500)
		runtime.WindowCenter(a.ctx)
		runtime.WindowShow(a.ctx)
	}

	// Aggressively bring the window to front: keep always-on-top briefly,
	// then use wmctrl/xdotool as fallback for compositors that block
	// focus stealing. Run async to not block the event stream.
	go a.focusPromptWindow()
}

func (a *App) focusPromptWindow() {
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	time.Sleep(200 * time.Millisecond)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)

	// Try wmctrl first (EWMH-compliant WMs), fall back to xdotool
	if err := exec.Command("wmctrl", "-a", "LibreSnitch").Run(); err != nil {
		exec.Command("xdotool", "search", "--name", "LibreSnitch", "windowactivate", "--sync").Run()
	}
}

func (a *App) PromptDismissed() {
	a.mu.Lock()
	po := a.promptOnly
	if po {
		a.promptOnly = false
		a.windowVisible = false
		w, h := a.savedW, a.savedH
		a.mu.Unlock()
		runtime.WindowSetAlwaysOnTop(a.ctx, false)
		runtime.WindowSetMinSize(a.ctx, 520, 300)
		runtime.WindowSetMaxSize(a.ctx, 0, 0)
		runtime.WindowHide(a.ctx)
		runtime.WindowSetSize(a.ctx, w, h)
	} else {
		a.mu.Unlock()
	}
}

func (a *App) IsPromptOnly() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.promptOnly
}

func (a *App) SetPromptExpanded(expanded bool) {
	a.mu.RLock()
	po := a.promptOnly
	a.mu.RUnlock()
	if !po {
		return
	}
	if expanded {
		runtime.WindowSetMaxSize(a.ctx, 520, 900)
		runtime.WindowSetSize(a.ctx, 520, 700)
	} else {
		runtime.WindowSetMaxSize(a.ctx, 520, 500)
		runtime.WindowSetSize(a.ctx, 520, 500)
	}
	runtime.WindowCenter(a.ctx)
}

func (a *App) OnBeforeClose(ctx context.Context) (prevent bool) {
	a.mu.Lock()
	a.windowVisible = false
	a.mu.Unlock()
	runtime.WindowHide(a.ctx)
	return true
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
	return "0.1.0-beta.1"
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
			"id":          r.Id,
			"name":        r.Name,
			"enabled":     r.Enabled,
			"action":      r.Action.String(),
			"operator":    r.OperatorType,
			"operand":     r.Operand,
			"expires_at":  r.ExpiresAt,
			"shadow":      r.Shadow,
			"trial":       r.Trial,
			"shadow_hits": r.ShadowHits,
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
	return a.AddRuleEx(name, action, operator, operand, duration, false, false)
}

func (a *App) AddRuleEx(name, action, operator, operand, duration string, shadow, trial bool) error {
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

	if trial {
		expiresAt = time.Now().Add(10 * time.Minute).Unix()
		shadow = false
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
		Shadow:       shadow,
		Trial:        trial,
	})
	if err != nil {
		return err
	}
	if !resp.Ok {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (a *App) ConfirmRule(id string) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.ConfirmRule(context.Background(), &pb.RuleID{Id: id})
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

func (a *App) GetConnections(limit int) (map[string]any, error) {
	return a.GetConnectionsFiltered(limit, 0, "", "", "", 0, "", "", "", 0, 0)
}

func (a *App) GetConnectionsFiltered(limit, offset int, process, dstHost, dstIP string, dstPort int, verdict, protocol, search string, sinceMs, untilMs int64) (map[string]any, error) {
	if !a.IsConnected() {
		log.Printf("[UI] GetConnectionsFiltered: not connected to daemon")
		return nil, fmt.Errorf("not connected to daemon")
	}
	log.Printf("[UI] GetConnectionsFiltered: limit=%d offset=%d verdict=%q protocol=%q search=%q", limit, offset, verdict, protocol, search)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resp, err := a.client.GetConnections(ctx, &pb.GetConnectionsRequest{
		Limit:          uint32(limit),
		Offset:         uint32(offset),
		Process:        process,
		DstHost:        dstHost,
		DstIp:          dstIP,
		DstPort:        int32(dstPort),
		VerdictFilter:  verdict,
		ProtocolFilter: protocol,
		Search:         search,
		SinceMs:        sinceMs,
		UntilMs:        untilMs,
	})
	if err != nil {
		log.Printf("[UI] GetConnectionsFiltered: gRPC error: %v", err)
		return nil, err
	}
	log.Printf("[UI] GetConnectionsFiltered: got %d records, total_count=%d", len(resp.Records), resp.TotalCount)
	out := make([]map[string]any, len(resp.Records))
	for i, r := range resp.Records {
		rec := connRecordToMap(r)
		out[i] = rec
	}
	return map[string]any{
		"records":     out,
		"total_count": resp.TotalCount,
	}, nil
}

func connRecordToMap(r *pb.ConnectionRecord) map[string]any {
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
				"pid":      r.Connection.Process.Pid,
				"comm":     r.Connection.Process.Comm,
				"path":     r.Connection.Process.Path,
				"cmdline":  r.Connection.Process.Cmdline,
				"category": r.Connection.Process.Category,
				"app_name": r.Connection.Process.AppName,
				"app_icon": r.Connection.Process.AppIcon,
			}
		}
	}
	return rec
}

func (a *App) GetDNSRecords(limit int) (map[string]any, error) {
	return a.GetDNSRecordsFiltered(limit, 0, "", "", "", "", 0, 0)
}

func (a *App) GetDNSRecordsFiltered(limit, offset int, domain, process, ip, search string, sinceMs, untilMs int64) (map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.GetDNSRecords(context.Background(), &pb.GetDNSRequest{
		Limit:   uint32(limit),
		Offset:  uint32(offset),
		Domain:  domain,
		Process: process,
		Ip:      ip,
		Search:  search,
		SinceMs: sinceMs,
		UntilMs: untilMs,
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
		"total_count":          resp.TotalCount,
	}, nil
}

func (a *App) ExportPCAP(process, dstHost, dstIP string, dstPort int, verdict, protocol, search string, sinceMs, untilMs int64, maxPackets int) (map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.ExportPCAP(context.Background(), &pb.ExportPCAPRequest{
		Process:        process,
		DstHost:        dstHost,
		DstIp:          dstIP,
		DstPort:        int32(dstPort),
		VerdictFilter:  verdict,
		ProtocolFilter: protocol,
		Search:         search,
		SinceMs:        sinceMs,
		UntilMs:        untilMs,
		MaxPackets:     int32(maxPackets),
	})
	if err != nil {
		return nil, err
	}

	filePath := filepath.Join(os.TempDir(), fmt.Sprintf("libresnitch-export-%d.pcap", time.Now().Unix()))
	if err := os.WriteFile(filePath, resp.PcapData, 0644); err != nil {
		return nil, fmt.Errorf("write pcap file: %w", err)
	}

	return map[string]any{
		"file_path":    filePath,
		"packet_count": resp.PacketCount,
	}, nil
}

func (a *App) GetDBStats() (map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.GetDBStats(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"size_mb":           resp.SizeMb,
		"max_size_mb":       resp.MaxSizeMb,
		"total_connections": resp.TotalConnections,
		"total_dns_queries": resp.TotalDnsQueries,
	}, nil
}

func (a *App) SetDBMaxSize(sizeMB int) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.SetDBMaxSize(context.Background(), &pb.DBMaxSizeRequest{
		MaxSizeMb: int32(sizeMB),
	})
	if err != nil {
		return err
	}
	if !resp.Ok {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (a *App) QuerySQL(query string, maxRows int) (map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.QuerySQL(context.Background(), &pb.SQLRequest{
		Query:   query,
		MaxRows: int32(maxRows),
	})
	if err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return map[string]any{"error": resp.Error}, nil
	}
	rows := make([][]string, len(resp.Rows))
	for i, r := range resp.Rows {
		rows[i] = r.Values
	}
	return map[string]any{
		"columns":   resp.Columns,
		"rows":      rows,
		"row_count": resp.RowCount,
	}, nil
}

type UISettings struct {
	DaemonAddr     string `json:"daemon_addr"`
	DefaultAction  string `json:"default_action"`
	PromptTimeout  int    `json:"prompt_timeout"`
	StartMinimized bool   `json:"start_minimized"`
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
		"daemon_addr":     "localhost:50051",
		"default_action":  "prompt",
		"prompt_timeout":  15,
		"start_minimized": false,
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
		"daemon_addr":     s.DaemonAddr,
		"default_action":  s.DefaultAction,
		"prompt_timeout":  s.PromptTimeout,
		"start_minimized": s.StartMinimized,
	}
}

func (a *App) SaveSettings(daemonAddr string, defaultAction string, promptTimeout int, startMinimized bool) error {
	s := UISettings{
		DaemonAddr:     daemonAddr,
		DefaultAction:  defaultAction,
		PromptTimeout:  promptTimeout,
		StartMinimized: startMinimized,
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

func (a *App) GetDNSConfig() (map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.GetDNSConfig(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"enabled":     resp.Enabled,
		"listen_addr": resp.ListenAddr,
		"protocol":    resp.Protocol,
		"upstream":    resp.Upstream,
		"fallback":    resp.Fallback,
		"running":     resp.Running,
	}, nil
}

func (a *App) SetDNSConfig(enabled bool, protocol, upstream, fallback string) error {
	if !a.IsConnected() {
		return fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.SetDNSConfig(context.Background(), &pb.DNSConfigRequest{
		Enabled:  enabled,
		Protocol: protocol,
		Upstream: upstream,
		Fallback: fallback,
	})
	if err != nil {
		return err
	}
	if !resp.Ok {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (a *App) RestartDaemon() (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Try systemctl first (production: daemon managed by systemd)
	cmd := exec.CommandContext(ctx, "pkexec", "systemctl", "restart", "libresnitch-daemon")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return map[string]any{
			"ok":      true,
			"message": "Daemon restarted via systemd",
		}, nil
	}

	// Systemctl failed — try killing the daemon directly (dev mode)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	killCmd := exec.CommandContext(ctx2, "pkexec", "killall", "libresnitch-daemon")
	killOut, killErr := killCmd.CombinedOutput()
	if killErr != nil {
		return map[string]any{
			"ok":      false,
			"message": fmt.Sprintf("Could not restart daemon: systemctl failed (%s), kill failed (%s)", string(out), string(killOut)),
		}, nil
	}

	return map[string]any{
		"ok":      true,
		"message": "Daemon stopped — restart it manually from your terminal",
	}, nil
}

func (a *App) BulkAddRules(action, operator, format, rawText string, priority int) (map[string]any, error) {
	if !a.IsConnected() {
		return nil, fmt.Errorf("not connected to daemon")
	}
	resp, err := a.client.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		Action:   action,
		Operator: operator,
		Format:   format,
		RawText:  rawText,
		Priority: int32(priority),
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":      resp.Ok,
		"added":   resp.Added,
		"skipped": resp.Skipped,
		"message": resp.Message,
	}, nil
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
			"pid":      c.Process.Pid,
			"comm":     c.Process.Comm,
			"path":     c.Process.Path,
			"cmdline":  c.Process.Cmdline,
			"category": c.Process.Category,
			"app_name": c.Process.AppName,
			"app_icon": c.Process.AppIcon,
		}
	}
	return m
}

func (a *App) ListTunnels() ([]map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.ListTunnels(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, t := range resp.Tunnels {
		out = append(out, map[string]any{
			"name":       t.Name,
			"active":     t.Active,
			"endpoint":   t.Endpoint,
			"address":    t.Address,
			"public_key": t.PublicKey,
		})
	}
	return out, nil
}

func (a *App) ImportTunnelConfig(configText string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}

	cfg, pErr := parseWireGuardConfigText(configText)
	if pErr != nil {
		return map[string]any{"ok": false, "message": pErr.Error()}, nil
	}

	resp, err := a.client.ImportTunnel(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) GetDNSCryptStatus() (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.GetDNSCryptStatus(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	var servers []map[string]any
	for _, s := range resp.Servers {
		servers = append(servers, map[string]any{
			"name":       s.Name,
			"stamp":      s.Stamp,
			"is_default": s.IsDefault,
		})
	}
	return map[string]any{
		"running":     resp.Running,
		"listen_addr": resp.ListenAddr,
		"servers":     servers,
	}, nil
}

func (a *App) AddDNSCryptServer(name, stamp string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.AddDNSCryptServer(context.Background(), &pb.DNSCryptServerRequest{
		Name:  name,
		Stamp: stamp,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func parseWireGuardConfigText(text string) (*pb.TunnelConfig, error) {
	cfg := &pb.TunnelConfig{}
	var currentPeer *pb.TunnelPeer
	section := ""

	for _, rawLine := range splitLines(text) {
		line := trimSpace(rawLine)
		if line == "" || line[0] == '#' {
			continue
		}
		lower := toLower(line)
		if lower == "[interface]" {
			section = "interface"
			currentPeer = nil
			continue
		}
		if lower == "[peer]" {
			section = "peer"
			currentPeer = &pb.TunnelPeer{}
			cfg.Peers = append(cfg.Peers, currentPeer)
			continue
		}

		k, v, ok := cutEquals(line)
		if !ok {
			continue
		}

		switch section {
		case "interface":
			switch toLower(k) {
			case "privatekey":
				cfg.PrivateKey = v
			case "address":
				cfg.Address = append(cfg.Address, splitCSV(v)...)
			case "dns":
				cfg.Dns = append(cfg.Dns, splitCSV(v)...)
			case "mtu":
				var n int32
				fmt.Sscanf(v, "%d", &n)
				cfg.Mtu = n
			}
		case "peer":
			if currentPeer == nil {
				continue
			}
			switch toLower(k) {
			case "publickey":
				currentPeer.PublicKey = v
			case "presharedkey":
				currentPeer.PresharedKey = v
			case "endpoint":
				currentPeer.Endpoint = v
			case "allowedips":
				currentPeer.AllowedIps = append(currentPeer.AllowedIps, splitCSV(v)...)
			case "persistentkeepalive":
				var n int32
				fmt.Sscanf(v, "%d", &n)
				currentPeer.PersistentKeepalive = n
			}
		}
	}

	if cfg.PrivateKey == "" {
		return nil, fmt.Errorf("missing PrivateKey in [Interface]")
	}
	if len(cfg.Peers) == 0 {
		return nil, fmt.Errorf("no [Peer] section found")
	}

	// derive name from endpoint
	if cfg.Name == "" && len(cfg.Peers) > 0 && cfg.Peers[0].Endpoint != "" {
		cfg.Name = cfg.Peers[0].Endpoint
		if idx := indexByte(cfg.Name, ':'); idx > 0 {
			cfg.Name = cfg.Name[:idx]
		}
	}

	return cfg, nil
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func trimSpace(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\r') {
		j--
	}
	return s[i:j]
}

func toLower(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}

func cutEquals(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return trimSpace(s[:i]), trimSpace(s[i+1:]), true
		}
	}
	return "", "", false
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range splitBy(s, ',') {
		t := trimSpace(part)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func splitBy(s string, sep byte) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

func (a *App) TunnelUp(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.TunnelUp(context.Background(), &pb.TunnelName{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) RemoveDNSCryptServer(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.RemoveDNSCryptServer(context.Background(), &pb.NameRequest{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) TunnelDown(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.TunnelDown(context.Background(), &pb.TunnelName{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) SetDNSCryptDefault(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.SetDNSCryptDefault(context.Background(), &pb.NameRequest{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) RemoveTunnel(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.RemoveTunnel(context.Background(), &pb.TunnelName{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) GetSplitRoutes() (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.GetSplitRoutes(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	var routes []map[string]any
	for _, r := range resp.Routes {
		routes = append(routes, map[string]any{
			"process_path": r.ProcessPath,
			"tunnel_name":  r.TunnelName,
		})
	}
	return map[string]any{"routes": routes, "enabled": resp.Enabled}, nil
}

func (a *App) AddSplitRoute(processPath, tunnelName string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.AddSplitRoute(context.Background(), &pb.SplitRouteRequest{
		ProcessPath: processPath,
		TunnelName:  tunnelName,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) GetProxyStatus() (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.GetProxyStatus(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"socks5_running":     resp.Socks5Running,
		"socks5_addr":        resp.Socks5Addr,
		"socks5_connections": resp.Socks5Connections,
		"http_running":       resp.HttpRunning,
		"http_addr":          resp.HttpAddr,
		"http_connections":   resp.HttpConnections,
	}, nil
}

func (a *App) SetProxyConfig(socks5Enabled bool, socks5Addr, socks5Upstream string, httpEnabled bool, httpAddr, httpUpstream string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.SetProxyConfig(context.Background(), &pb.ProxyConfigRequest{
		Socks5Enabled:  socks5Enabled,
		Socks5Addr:     socks5Addr,
		Socks5Upstream: socks5Upstream,
		HttpEnabled:    httpEnabled,
		HttpAddr:       httpAddr,
		HttpUpstream:   httpUpstream,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) StartDNSCrypt() (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.StartDNSCrypt(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) ListMultiHopChains() ([]map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.ListMultiHopChains(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	var result []map[string]any
	for _, c := range resp.Chains {
		hops := make([]map[string]any, 0, len(c.Hops))
		for _, h := range c.Hops {
			hops = append(hops, map[string]any{
				"tunnel_name":    h.TunnelName,
				"interface_name": h.InterfaceName,
				"endpoint":       h.Endpoint,
			})
		}
		result = append(result, map[string]any{
			"name":   c.Name,
			"active": c.Active,
			"hops":   hops,
		})
	}
	return result, nil
}

func (a *App) AddMultiHopChain(name string, tunnelNames []string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.AddMultiHopChain(context.Background(), &pb.MultiHopChainRequest{
		Name:        name,
		TunnelNames: tunnelNames,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) RemoveSplitRoute(processPath string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.RemoveSplitRoute(context.Background(), &pb.SplitRouteRequest{
		ProcessPath: processPath,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) RemoveMultiHopChain(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.RemoveMultiHopChain(context.Background(), &pb.TunnelName{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) SetSplitEnabled(enabled bool) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.SetSplitEnabled(context.Background(), &pb.SplitEnabledRequest{
		Enabled: enabled,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) ConnectMultiHopChain(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.ConnectMultiHopChain(context.Background(), &pb.TunnelName{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) DisconnectMultiHopChain(name string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.DisconnectMultiHopChain(context.Background(), &pb.TunnelName{Name: name})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) StopDNSCrypt() (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.StopDNSCrypt(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": resp.Ok, "message": resp.Message}, nil
}

func (a *App) GetAppCategories() ([]map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.GetAppCategories(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	var result []map[string]any
	for _, app := range resp.Apps {
		result = append(result, map[string]any{
			"exec_path":  app.ExecPath,
			"name":       app.Name,
			"icon":       app.Icon,
			"category":   app.Category,
			"categories": app.Categories,
		})
	}
	return result, nil
}

func (a *App) GetAppCategory(execPath string) (map[string]any, error) {
	if a.client == nil {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := a.client.GetAppCategory(context.Background(), &pb.AppCategoryRequest{
		ExecPath: execPath,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"exec_path":  resp.ExecPath,
		"name":       resp.Name,
		"icon":       resp.Icon,
		"category":   resp.Category,
		"categories": resp.Categories,
	}, nil
}
