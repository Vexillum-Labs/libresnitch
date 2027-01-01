package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/db"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
	ebpftracker "github.com/Vexillum-Labs/libresnitch/daemon/ebpf"
	"github.com/Vexillum-Labs/libresnitch/daemon/firewall"
	"github.com/Vexillum-Labs/libresnitch/daemon/procmon"
	"github.com/Vexillum-Labs/libresnitch/daemon/rules"
	"github.com/Vexillum-Labs/libresnitch/daemon/server"
	"github.com/Vexillum-Labs/libresnitch/daemon/statistics"
	"github.com/Vexillum-Labs/libresnitch/internal/config"
	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

var (
	version       = "0.1.0-beta.1"
	configDir     = flag.String("config", "/etc/libresnitch", "configuration directory")
	logLevel      = flag.String("log-level", "info", "log level (debug, info, warn, error)")
	queueNum      = flag.Int("queue-num", 0, "netfilter queue number")
	grpcAddr      = flag.String("grpc-addr", "localhost:50051", "gRPC listen address for UI")
	promptTime    = flag.Int("prompt-timeout", 15, "seconds to wait for UI verdict before default action")
	defaultAction = flag.String("default-action", "deny", "action when no UI responds (allow or deny)")
	bpfObj        = flag.String("ebpf-obj", "/etc/libresnitch/opensnitch-procs.o", "path to compiled eBPF object")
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
	ruleEngine.SeedDefaults()
	ruleEngine.StartCleanup()
	log.Info("loaded %d rules", len(ruleEngine.All()))

	dnsTracker := dns.NewTracker()
	defer dnsTracker.Stop()
	dnsSniffer := dns.NewSniffer(dnsTracker, log)
	if err := dnsSniffer.Start(); err != nil {
		log.Warn("DNS sniffer failed (hostname resolution will be limited): %v", err)
	} else {
		defer dnsSniffer.Stop()
	}

	var ebpf *ebpftracker.Tracker
	if *bpfObj != "" {
		ebpf = ebpftracker.NewTracker(log)
		if err := ebpf.Start(*bpfObj); err != nil {
			log.Warn("eBPF tracker failed (falling back to /proc): %v", err)
			ebpf = nil
		} else {
			defer ebpf.Stop()
		}
	}

	inodeCache := procmon.NewInodeCache()
	inodeCache.Start(500 * time.Millisecond)
	defer inodeCache.Stop()
	procmon.SetCache(inodeCache)
	log.Info("inode cache started (refreshes every 500ms)")

	stats := statistics.New()

	var database *db.DB
	dbPath := cfg.DBPath
	if dbPath == "" {
		dbPath = "/var/lib/libresnitch/libresnitch.db"
	}
	database, err = db.Open(dbPath, cfg.DBMaxSizeMB)
	if err != nil {
		log.Warn("SQLite database failed (running without persistence): %v", err)
	} else {
		defer database.Close()
		database.StartPruneLoop(5 * time.Minute)
		log.Info("database opened at %s (max %d MB)", dbPath, cfg.DBMaxSizeMB)
	}

	defVerdict := core.VerdictDeny
	if *defaultAction == "allow" {
		defVerdict = core.VerdictAllow
	}

	categoryDB := procmon.NewCategoryDB()
	categoryDB.Scan()
	log.Info("scanned %d desktop apps for categorization", categoryDB.Count())

	srv := server.New(ruleEngine, stats, dnsTracker, database, version, defVerdict)
	srv.SetCategoryDB(categoryDB)
	srv.SetConfigDir(*configDir)
	srv.SetLogger(log)
	if err := srv.Start(*grpcAddr); err != nil {
		log.Error("start grpc server: %v", err)
		os.Exit(1)
	}
	defer srv.Stop()
	log.Info("gRPC server listening on %s", *grpcAddr)

	// DNS resolver (encrypted DNS forwarding)
	if cfg.DNS.Enabled {
		resolverCfg := dns.ResolverConfig{
			Enabled:    cfg.DNS.Enabled,
			ListenAddr: cfg.DNS.ListenAddr,
			Protocol:   cfg.DNS.Protocol,
			Upstream:   cfg.DNS.Upstream,
			Fallback:   cfg.DNS.Fallback,
		}
		if resolverCfg.ListenAddr == "" {
			resolverCfg.ListenAddr = "127.0.0.2:53"
		}
		resolver, err := dns.NewResolver(resolverCfg, dnsTracker, log)
		if err != nil {
			log.Warn("DNS resolver init failed: %v", err)
		} else {
			if err := resolver.Start(); err != nil {
				log.Warn("DNS resolver start failed: %v", err)
			} else {
				defer resolver.Stop()
				srv.SetResolver(resolver)

				// Set up DNS blocklists if configured
				if cfg.Blocklist.Enabled {
					blCfg := dns.BlocklistConfig{
						Enabled:     cfg.Blocklist.Enabled,
						ListsDir:    cfg.Blocklist.ListsDir,
						UpdateHours: cfg.Blocklist.UpdateHours,
						Allowlist:   cfg.Blocklist.Allowlist,
					}
					if blCfg.ListsDir == "" {
						blCfg.ListsDir = "/var/lib/libresnitch/blocklists"
					}
					for _, l := range cfg.Blocklist.Lists {
						blCfg.Lists = append(blCfg.Lists, dns.BlocklistEntry{
							Name: l.Name, URL: l.URL, Enabled: l.Enabled, Format: l.Format,
						})
					}
					if len(blCfg.Lists) == 0 {
						defaultCfg := dns.DefaultBlocklistConfig()
						blCfg.Lists = defaultCfg.Lists
					}
					blocklist := dns.NewBlocklist(blCfg, log)
					if err := blocklist.Load(); err != nil {
						log.Warn("DNS blocklist load failed: %v", err)
					} else {
						resolver.SetBlocklist(blocklist)
						blocklist.StartUpdateLoop()
						defer blocklist.Stop()
						log.Info("DNS blocklists active (%d domains)", blocklist.DomainCount())
					}
				}

				dnsNAT, err := firewall.NewDNSNAT(resolverCfg.ListenAddr)
				if err != nil {
					log.Warn("DNS NAT init failed: %v", err)
				} else {
					if err := dnsNAT.Enable(); err != nil {
						log.Warn("DNS NAT enable failed: %v", err)
					} else {
						defer func() {
							if err := dnsNAT.Disable(); err != nil {
								log.Error("DNS NAT disable failed: %v", err)
							}
						}()
						log.Info("DNS NAT active, redirecting port 53 to %s", resolverCfg.ListenAddr)
							resolver.StartIPv6(dnsNAT.IPv6ListenAddr())
							srv.SetDNSNAT(dnsNAT)
					}
				}
			}
		}
	}

	qn := uint16(*queueNum)
	ipt, err := firewall.NewIPTables(qn)
	if err != nil {
		log.Error("init iptables: %v", err)
		os.Exit(1)
	}

	interceptor := firewall.NewNFQueueInterceptor(qn, cfg.EffectiveQueueSize())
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

	dnsTracker.SetOnTrack(func(domain string, ips []string, queryType string, process, procPath string, ttl uint32, latencyMs float64) {
		srv.RecordDNS(domain, ips, queryType, process, procPath, ttl, latencyMs)
	})

	srv.StartStatsBroadcast(2 * time.Second)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	timeout := time.Duration(*promptTime) * time.Second
	workerPool := cfg.EffectiveWorkerPoolSize()
	log.Info("worker pool size: %d, queue size: %d", workerPool, cfg.EffectiveQueueSize())
	go processConnections(log, interceptor, ruleEngine, dnsTracker, stats, srv, ebpf, inodeCache, timeout, workerPool)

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
	srv *server.Server,
	ebpf *ebpftracker.Tracker,
	inodeCache *procmon.InodeCache,
	promptTimeout time.Duration,
	workerPoolSize int,
) {
	sem := make(chan struct{}, workerPoolSize)

	for conn := range interceptor.Connections() {
		if srv.IsPaused() {
			interceptor.SetVerdict(conn.PacketID, core.VerdictAllow)
			continue
		}

		sem <- struct{}{}
		go func(conn *core.Connection) {
			defer func() { <-sem }()
			handleConnection(log, conn, interceptor, ruleEngine, dnsTracker, stats, srv, ebpf, inodeCache, promptTimeout)
		}(conn)
	}
}

func handleConnection(
	log *logger.Logger,
	conn *core.Connection,
	interceptor *firewall.NFQueueInterceptor,
	ruleEngine *rules.Engine,
	dnsTracker *dns.Tracker,
	stats *statistics.Stats,
	srv *server.Server,
	ebpf *ebpftracker.Tracker,
	inodeCache *procmon.InodeCache,
	promptTimeout time.Duration,
) {
	var pid int32

	// Try eBPF first (fast path), fall back to /proc scanning
	if ebpf != nil {
		srcIP := ipToUint32LE(conn.SrcIP)
		dstIP := ipToUint32LE(conn.DstIP)
		if p, ok := ebpf.LookupByConn(srcIP, dstIP, conn.SrcPort, conn.DstPort); ok {
			pid = int32(p)
		}
	}
	if pid == 0 {
		if p, err := procmon.FindPID(conn); err != nil {
			log.Debug("resolve pid: %v", err)
		} else {
			pid = p
		}
	}
	if pid != 0 {
		conn.ProcessID = pid
		// Try the cache first for process info
		if info := inodeCache.LookupProcess(pid); info != nil {
			conn.Process = info
		} else if info, err := procmon.Lookup(pid); err != nil {
			log.Debug("lookup process %d: %v", pid, err)
		} else {
			conn.Process = info
		}
	}

	if host := dnsTracker.Resolve(conn.DstIP.String()); host != "" {
		conn.DstHost = host
	}

	rule := ruleEngine.Match(conn)

	var verdict core.Verdict
	var ruleName string
	if rule != nil {
		ruleName = rule.Name
		switch rule.Action {
		case "allow":
			verdict = core.VerdictAllow
		case "deny":
			verdict = core.VerdictDeny
		}
	} else if conn.Protocol == core.TCP {
		verdict = srv.RequestVerdict(conn, promptTimeout)
	} else {
		verdict = srv.DefaultVerdict()
	}

	procName := "unknown"
	if conn.Process != nil {
		procName = conn.Process.Comm
	}

	dst := conn.DstIP.String()
	if conn.DstHost != "" {
		dst = conn.DstHost
	}

	switch verdict {
	case core.VerdictAllow:
		stats.RecordAllowed()
		log.Info("ALLOW %s -> %s:%d (%s)", conn.Protocol, dst, conn.DstPort, procName)
	default:
		stats.RecordDenied()
		log.Info("DENY  %s -> %s:%d (%s)", conn.Protocol, dst, conn.DstPort, procName)
	}

	srv.RecordConnection(conn, verdict, ruleName)
	srv.BroadcastDecided(conn, verdict, ruleName)

	if err := interceptor.SetVerdict(conn.PacketID, verdict); err != nil {
		log.Error("set verdict: %v", err)
	}
}

func ipToUint32LE(ip net.IP) uint32 {
	ip4 := ip.To4()
	if ip4 == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(ip4)
}
