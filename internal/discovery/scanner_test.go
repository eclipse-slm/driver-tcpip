package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func prefixes(values ...string) (result []netip.Prefix) {
	for _, value := range values {
		result = append(result, netip.MustParsePrefix(value))
	}
	return result
}

func TestAddresses(t *testing.T) {
	count := func(values ...string) int { return len(Addresses(prefixes(values...))) }
	require.Equal(t, 254, count("192.168.1.0/24"))
	require.Equal(t, 2, count("192.168.1.0/31"))
	require.Equal(t, 1, count("192.168.1.5/32"))
	require.Equal(t, 254, count("192.168.1.0/24", "192.168.1.5/32", "192.168.1.0/25"), "overlapping targets")
	require.Equal(t, 65534, count("10.1.0.0/16"))
	require.Equal(t, 1, count("255.255.255.255/32"), "last address")
}

func TestScanRealConnections(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	open := listener.Addr().(*net.TCPAddr).AddrPort().Port()
	closed, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	closedPort := closed.Addr().(*net.TCPAddr).AddrPort().Port()
	require.NoError(t, closed.Close())

	scanner := NewScanner(Options{
		Targets: prefixes("127.0.0.1/32"), Ports: []uint16{open, closedPort}, Concurrency: 4, ConnectTimeout: time.Second,
	})
	scanner.lookup = func(context.Context, string) ([]string, error) { return []string{"plc.example."}, nil }
	devices, err := scanner.Scan(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Device{{IP: netip.MustParseAddr("127.0.0.1"), Hostname: "plc.example", OpenPorts: []uint16{open}}}, devices)
}

func TestScanResponses(t *testing.T) {
	scanner := NewScanner(Options{Targets: prefixes("10.0.0.0/29"), Ports: []uint16{80, 22}, Concurrency: 3, ConnectTimeout: time.Second})
	scanner.dial = func(_ context.Context, address string) (net.Conn, error) {
		switch address {
		case "10.0.0.1:80", "10.0.0.1:22", "10.0.0.3:22":
			client, server := net.Pipe()
			_ = server.Close()
			return client, nil
		case "10.0.0.2:80":
			return nil, &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
		case "10.0.0.4:80":
			return nil, &net.OpError{Op: "dial", Err: syscall.EHOSTUNREACH}
		}
		return nil, errors.New("timeout")
	}
	scanner.lookup = func(context.Context, string) ([]string, error) { return nil, errors.New("not found") }
	scanner.neighbors = func() map[netip.Addr]string {
		return map[netip.Addr]string{netip.MustParseAddr("10.0.0.3"): "00:11:22:33:44:55"}
	}
	devices, err := scanner.Scan(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Device{
		{IP: netip.MustParseAddr("10.0.0.1"), OpenPorts: []uint16{22, 80}},
		{IP: netip.MustParseAddr("10.0.0.2")}, // refuses connections, so it exists
		{IP: netip.MustParseAddr("10.0.0.3"), MAC: "00:11:22:33:44:55", OpenPorts: []uint16{22}},
	}, devices)
}

func TestScanKeepsDevicesFoundBeforeTimeout(t *testing.T) {
	scanner := NewScanner(Options{Targets: prefixes("10.0.0.0/24"), Ports: []uint16{80}, Concurrency: 2, ConnectTimeout: time.Minute})
	scanner.dial = func(ctx context.Context, address string) (net.Conn, error) {
		if address == "10.0.0.1:80" {
			return nil, syscall.ECONNREFUSED
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	devices, err := scanner.Scan(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Len(t, devices, 1)
}

func TestParseNeighbors(t *testing.T) {
	table := `IP address       HW type     Flags       HW address            Mask     Device
10.0.0.1         0x1         0x2         AA:BB:CC:00:11:22     *        eth0
10.0.0.2         0x1         0x0         00:00:00:00:00:00     *        eth0
`
	require.Equal(t, map[netip.Addr]string{netip.MustParseAddr("10.0.0.1"): "aa:bb:cc:00:11:22"}, parseNeighbors(strings.NewReader(table)))
}
