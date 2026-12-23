// Package config reads the configuration of the driver from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/eclipse-slm/driver-tcpip/internal/discovery"
)

const defaultPorts = "22,80,102,443,502,4840,44818"

type Config struct {
	ListenAddress       string
	RegistrationAddress string
	GRPCPort            int
	RegistryAddress     string
	LogLevel            zerolog.Level
	Scan                discovery.Options
	DiscoveryTimeout    time.Duration
}

// Load reads and validates all variables and reports every problem at once.
func Load() (Config, error) {
	var errs []error
	check := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}

	cfg := Config{
		ListenAddress:       env("LISTEN_ADDRESS", "0.0.0.0"),
		RegistrationAddress: env("GRPC_SERVER_ENDPOINT_ADDRESS", hostname()),
		RegistryAddress:     env("GRPC_REGISTRY_ADDRESS", "localhost:50051"),
	}
	if net.ParseIP(cfg.ListenAddress) == nil {
		check(fmt.Errorf("LISTEN_ADDRESS: %q is not an IP address", cfg.ListenAddress))
	}
	if ip := net.ParseIP(cfg.RegistrationAddress); ip != nil && ip.IsUnspecified() {
		check(errors.New("GRPC_SERVER_ENDPOINT_ADDRESS: must be an address other hosts can reach"))
	}

	var err error
	cfg.GRPCPort, err = intEnv("GRPC_PORT", 18081, 1, 65534) // the next port is used for HTTP
	check(err)
	cfg.LogLevel, err = zerolog.ParseLevel(strings.ToLower(env("LOG_LEVEL", "info")))
	if err != nil {
		check(fmt.Errorf("LOG_LEVEL: %w", err))
	}
	cfg.Scan.Targets, err = parseTargets(env("SCAN_TARGETS", ""))
	check(err)
	cfg.Scan.Ports, err = parsePorts(env("SCAN_PORTS", defaultPorts))
	check(err)
	cfg.Scan.Concurrency, err = intEnv("SCAN_CONCURRENCY", 128, 1, 4096)
	check(err)
	cfg.Scan.ConnectTimeout, err = durationEnv("CONNECT_TIMEOUT", time.Second)
	check(err)
	cfg.DiscoveryTimeout, err = durationEnv("DISCOVERY_TIMEOUT", 2*time.Minute)
	check(err)

	return cfg, errors.Join(errs...)
}

func (c Config) GRPCAddress() string {
	return net.JoinHostPort(c.ListenAddress, strconv.Itoa(c.GRPCPort))
}

func (c Config) HTTPAddress() string {
	return net.JoinHostPort(c.ListenAddress, strconv.Itoa(c.GRPCPort+1))
}

func parseTargets(value string) ([]netip.Prefix, error) {
	var targets []netip.Prefix
	for _, item := range split(value) {
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			addr, addrErr := netip.ParseAddr(item)
			if addrErr != nil {
				return nil, fmt.Errorf("SCAN_TARGETS: %q is neither an IPv4 address nor a network such as 192.168.1.0/24", item)
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		if !prefix.Addr().Is4() {
			return nil, fmt.Errorf("SCAN_TARGETS: %q: only IPv4 is supported", item)
		}
		if prefix.Bits() < discovery.MinPrefixBits {
			return nil, fmt.Errorf("SCAN_TARGETS: %q is too large, use /%d or smaller networks", item, discovery.MinPrefixBits)
		}
		targets = append(targets, prefix.Masked())
	}
	if len(targets) == 0 {
		return nil, errors.New("SCAN_TARGETS: must name at least one network or address, e.g. 192.168.1.0/24")
	}
	return targets, nil
}

func parsePorts(value string) ([]uint16, error) {
	var ports []uint16
	for _, item := range split(value) {
		port, err := strconv.ParseUint(item, 10, 16)
		if err != nil || port == 0 {
			return nil, fmt.Errorf("SCAN_PORTS: %q is not a port number", item)
		}
		ports = append(ports, uint16(port))
	}
	if len(ports) == 0 {
		return nil, errors.New("SCAN_PORTS: must name at least one port")
	}
	slices.Sort(ports)
	return slices.Compact(ports), nil
}

func split(value string) []string {
	var items []string
	for item := range strings.SplitSeq(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func intEnv(key string, fallback, lowest, highest int) (int, error) {
	value, err := strconv.Atoi(env(key, strconv.Itoa(fallback)))
	if err != nil || value < lowest || value > highest {
		return 0, fmt.Errorf("%s: must be a number from %d to %d", key, lowest, highest)
	}
	return value, nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	value, err := time.ParseDuration(env(key, fallback.String()))
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s: must be a positive duration such as 500ms or 2m", key)
	}
	return value, nil
}

func hostname() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "localhost"
}
