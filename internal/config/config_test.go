package config

import (
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("SCAN_TARGETS", "192.168.1.7/24, 10.0.0.5")
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("10.0.0.5/32")}, cfg.Scan.Targets)
	require.Equal(t, []uint16{22, 80, 102, 443, 502, 4840, 44818}, cfg.Scan.Ports)
	require.Equal(t, 2*time.Minute, cfg.DiscoveryTimeout)
	require.Equal(t, "0.0.0.0:18081", cfg.GRPCAddress())
	require.Equal(t, "0.0.0.0:18082", cfg.HTTPAddress())
}

func TestLoadReportsAllProblems(t *testing.T) {
	t.Setenv("SCAN_TARGETS", "")
	t.Setenv("SCAN_PORTS", "80,http")
	t.Setenv("CONNECT_TIMEOUT", "0s")
	t.Setenv("LOG_LEVEL", "loud")
	_, err := Load()
	for _, name := range []string{"SCAN_TARGETS", "SCAN_PORTS", "CONNECT_TIMEOUT", "LOG_LEVEL"} {
		require.ErrorContains(t, err, name)
	}
}

func TestInvalidTargets(t *testing.T) {
	for _, target := range []string{"device.local", "10.0.0.0/8", "fd00::/120", "192.168.1.0/33"} {
		_, err := parseTargets(target)
		require.ErrorContains(t, err, target)
	}
}

func TestPortsAreSortedAndUnique(t *testing.T) {
	ports, err := parsePorts("443, 80,443")
	require.NoError(t, err)
	require.Equal(t, []uint16{80, 443}, ports)
	_, err = parsePorts("0")
	require.Error(t, err)
	_, err = parsePorts("65536")
	require.Error(t, err)
}
