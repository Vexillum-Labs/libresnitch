package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

var (
	version   = "0.1.0-dev"
	configDir = flag.String("config", "/etc/libresnitch", "configuration directory")
	logLevel  = flag.String("log-level", "info", "log level (debug, info, warn, error)")
	uiSocket  = flag.String("ui-socket", "unix:///var/run/libresnitch.sock", "UI gRPC listen address")
)

func main() {
	flag.Parse()

	log := logger.New(*logLevel)
	log.Info("libresnitch-daemon %s starting", version)

	if os.Getuid() != 0 {
		log.Error("daemon must run as root")
		os.Exit(1)
	}

	log.Info("config dir: %s", *configDir)
	log.Info("ui socket: %s", *uiSocket)

	// TODO: Initialize eBPF/netfilter interception
	// TODO: Initialize rule engine
	// TODO: Start gRPC server for UI communication
	// TODO: Start DNS tracker
	// TODO: Start process monitor

	fmt.Println("LibreSnitch daemon is running. Press Ctrl+C to stop.")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Info("shutting down")
}
