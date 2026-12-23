package discovery

import (
	"bufio"
	"io"
	"net/netip"
	"os"
	"strings"
)

// readNeighbors returns the MAC addresses the Linux kernel learned while connecting. Elsewhere the map is empty.
func readNeighbors() map[netip.Addr]string {
	file, err := os.Open("/proc/net/arp")
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	return parseNeighbors(file)
}

// Format: IP address, HW type, Flags, HW address, Mask, Device
func parseNeighbors(table io.Reader) map[netip.Addr]string {
	macs := map[netip.Addr]string{}
	for lines := bufio.NewScanner(table); lines.Scan(); {
		fields := strings.Fields(lines.Text())
		if len(fields) < 6 || fields[2] == "0x0" || fields[3] == "00:00:00:00:00:00" {
			continue
		}
		if ip, err := netip.ParseAddr(fields[0]); err == nil {
			macs[ip] = strings.ToLower(fields[3])
		}
	}
	return macs
}
