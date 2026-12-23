// Command driver-tcpip is the TCP/IP driver of Eclipse SLM.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/industrial-asset-hub/asset-link-sdk/v3/assetlink"
	"github.com/industrial-asset-hub/asset-link-sdk/v3/metadata"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/eclipse-slm/driver-tcpip/internal/config"
	"github.com/eclipse-slm/driver-tcpip/internal/discovery"
	"github.com/eclipse-slm/driver-tcpip/internal/service"
	"github.com/eclipse-slm/driver-tcpip/internal/version"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid configuration:\n%v\n", err)
		os.Exit(1)
	}
	zerolog.SetGlobalLevel(cfg.LogLevel)
	log.Logger = zerolog.New(os.Stdout).With().Timestamp().Logger()

	addresses := len(discovery.Addresses(cfg.Scan.Targets))
	probes := addresses * len(cfg.Scan.Ports)
	longest := time.Duration((probes+cfg.Scan.Concurrency-1)/cfg.Scan.Concurrency) * cfg.Scan.ConnectTimeout
	log.Info().Str("version", version.Version).Int("addresses", addresses).Uints16("ports", cfg.Scan.Ports).
		Str("longestScan", longest.String()).Msg("Starting TCP/IP driver")
	if longest > cfg.DiscoveryTimeout {
		log.Warn().Str("discoveryTimeout", cfg.DiscoveryTimeout.String()).
			Msg("A scan may not finish in time: raise DISCOVERY_TIMEOUT or SCAN_CONCURRENCY, or scan less")
	}

	driver := service.New(discovery.NewScanner(cfg.Scan), cfg.DiscoveryTimeout)
	link := assetlink.New(metadata.Metadata{
		Version: metadata.Version{Version: version.Version, Commit: version.Commit, Date: version.Date},
		AlId:    "org.eclipse.slm.driver-tcpip",
		AlName:  "TCP/IP Driver",
		Vendor:  "Eclipse SLM",
	}).Discovery(driver).Identifiers(driver).Build()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		log.Info().Msg("Shutting down")
		link.GracefulStop()
	}()
	if err := link.Start(cfg.GRPCAddress(), cfg.RegistrationAddress, cfg.RegistryAddress, cfg.HTTPAddress()); err != nil {
		log.Fatal().Err(err).Msg("Driver stopped with an error")
	}
}
