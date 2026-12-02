package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
	"github.com/Vexillum-Labs/libresnitch/daemon/firewall"
	"github.com/Vexillum-Labs/libresnitch/daemon/procmon"
	"github.com/Vexillum-Labs/libresnitch/daemon/rules"
	"github.com/Vexillum-Labs/libresnitch/daemon/statistics"
	"github.com/Vexillum-Labs/libresnitch/internal/config"
	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

var (
	version   = "0.1.0-dev"
	configDir = flag.String("config", "/etc/libresnitch", "configuration directory")
	logLevel  = flag.String("log-level", "info", "log level (debug, info, warn, error)")
	queueNum  = flag.Int("queue-num", 0, "netfilter queue number")
)

func main() {
	flag.Parse()

	log := logger.New(*logLevel)
	log.Info("libresnitch-daemon %s starting", version)

	if os.Getuid() != 0 {
		log.Error("daemon must run as root")
		os.Exit(1)
	}

	cfg, err := config.Load(*configDir)
	if err != nil {
		log.Error("load config: %v", err)
		os.Exit(1)
	}

	ruleEngine := rules.NewEngine()
	if err := ruleEngine.LoadDir(cfg.RulesDir); err != nil {
		log.Warn("load rules: %v", err)
	}
	log.Info("loaded %d rules", len(ruleEngine.All()))

	dnsTracker := dns.NewTracker()
	stats := statistics.New()

	qn := uint16(*queueNum)
	ipt, err := firewall.NewIPTables(qn)
	if err != nil {
		log.Error("init iptables: %v", err)
		os.Exit(1)
	}

	interceptor := firewall.NewNFQueueInterceptor(qn)
	if err := interceptor.Start(); err != nil {
		log.Error("start interceptor: %v", err)
		os.Exit(1)
	}
	defer interceptor.Stop()

	if err := ipt.Enable(); err != nil {
		log.Error("enable firewall rules: %v", err)
		os.Exit(1)
	}
	defer func() {
		if err := ipt.Disable(); err != nil {
			log.Error("disable firewall rules: %v", err)
		}
	}()

	log.Info("firewall active, intercepting connections on queue %d", qn)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go processConnections(log, interceptor, ruleEngine, dnsTracker, stats)

	fmt.Println("LibreSnitch daemon is running. Press Ctrl+C to stop.")
	<-sigCh

	log.Info("shutting down (total: %d, allowed: %d, denied: %d)",
		stats.Total(), stats.Allowed(), stats.Denied())
}

func processConnections(
	log *logger.Logger,
	interceptor *firewall.NFQueueInterceptor,
	ruleEngine *rules.Engine,
	dnsTracker *dns.Tracker,
	stats *statistics.Stats,
) {
	for conn := range interceptor.Connections() {
		pid, err := procmon.FindPID(conn)
		if err != nil {
			log.Debug("resolve pid: %v", err)
		} else {
			conn.ProcessID = pid
			info, err := procmon.Lookup(pid)
			if err != nil {
				log.Debug("lookup process %d: %v", pid, err)
			} else {
				conn.Process = info
			}
		}

		if host := dnsTracker.Resolve(conn.DstIP.String()); host != "" {
			conn.DstHost = host
		}

		rule := ruleEngine.Match(conn)

		verdict := core.VerdictDeny
		if rule != nil {
			switch rule.Action {
			case "allow":
				verdict = core.VerdictAllow
			case "deny":
				verdict = core.VerdictDeny
			}
		} else {
			// No matching rule — default deny for now
			// TODO: When gRPC UI is wired, prompt user instead
			verdict = core.VerdictDeny
		}

		procName := "unknown"
		if conn.Process != nil {
			procName = conn.Process.Comm
		}

		switch verdict {
		case core.VerdictAllow:
			stats.RecordAllowed()
			log.Info("ALLOW %s %s:%d -> %s:%d (%s)",
				conn.Protocol, conn.SrcIP, conn.SrcPort,
				conn.DstIP, conn.DstPort, procName)
		case core.VerdictDeny:
			stats.RecordDenied()
			log.Info("DENY  %s %s:%d -> %s:%d (%s)",
				conn.Protocol, conn.SrcIP, conn.SrcPort,
				conn.DstIP, conn.DstPort, procName)
		}

		if err := interceptor.SetVerdict(conn.PacketID, verdict); err != nil {
			log.Error("set verdict: %v", err)
		}

		_ = time.Now() // placeholder for future timestamp tracking
	}
}
