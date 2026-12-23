// Package discovery finds hosts in IPv4 networks by opening TCP connections.
package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// MinPrefixBits limits a target to 65536 addresses.
const MinPrefixBits = 16

const lookupTimeout = 2 * time.Second

type Options struct {
	Targets        []netip.Prefix
	Ports          []uint16
	Concurrency    int // connection attempts at the same time
	ConnectTimeout time.Duration
}

// Device is a host that answered on at least one port, by accepting or by refusing the connection.
type Device struct {
	IP        netip.Addr
	Hostname  string // from reverse DNS, empty if unknown
	MAC       string // only known for hosts in a network the driver is directly connected to
	OpenPorts []uint16
}

type Scanner struct {
	options   Options
	dial      func(ctx context.Context, address string) (net.Conn, error)
	lookup    func(ctx context.Context, ip string) ([]string, error)
	neighbors func() map[netip.Addr]string
}

func NewScanner(options Options) *Scanner {
	dialer := &net.Dialer{Timeout: options.ConnectTimeout}
	return &Scanner{
		options: options,
		dial: func(ctx context.Context, address string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", address)
		},
		lookup:    net.DefaultResolver.LookupAddr,
		neighbors: readNeighbors,
	}
}

// Scan returns the devices sorted by address. If ctx ends early, it returns the devices found so far and the error of ctx.
func (s *Scanner) Scan(ctx context.Context) ([]Device, error) {
	type probe struct {
		ip   netip.Addr
		port uint16
	}
	probes := make(chan probe)
	go func() {
		defer close(probes)
		// port by port, so that a single host does not get all connections at once
		addresses := Addresses(s.options.Targets)
		for _, port := range s.options.Ports {
			for _, ip := range addresses {
				select {
				case probes <- probe{ip, port}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	var lock sync.Mutex
	found := map[netip.Addr][]uint16{}
	var workers sync.WaitGroup
	for range s.options.Concurrency {
		workers.Go(func() {
			for p := range probes {
				open, responded := s.probe(ctx, p.ip, p.port)
				if !responded {
					continue
				}
				lock.Lock()
				ports := found[p.ip]
				if open {
					ports = append(ports, p.port)
				}
				found[p.ip] = ports
				lock.Unlock()
			}
		})
	}
	workers.Wait()
	// before the name lookups, which do not count as an incomplete scan
	scanErr := ctx.Err()

	devices := make([]Device, 0, len(found))
	macs := s.neighbors()
	for ip, ports := range found {
		slices.Sort(ports)
		devices = append(devices, Device{IP: ip, MAC: macs[ip], OpenPorts: ports})
	}
	slices.SortFunc(devices, func(a, b Device) int { return a.IP.Compare(b.IP) })
	s.addHostnames(ctx, devices)
	return devices, scanErr
}

func (s *Scanner) probe(ctx context.Context, ip netip.Addr, port uint16) (open, responded bool) {
	conn, err := s.dial(ctx, net.JoinHostPort(ip.String(), strconv.Itoa(int(port))))
	if err == nil {
		_ = conn.Close()
		return true, true
	}
	return false, errors.Is(err, syscall.ECONNREFUSED)
}

func (s *Scanner) addHostnames(ctx context.Context, devices []Device) {
	ctx, cancel := context.WithTimeout(ctx, 5*lookupTimeout)
	defer cancel()
	slots := make(chan struct{}, 32)
	var lookups sync.WaitGroup
	for i := range devices {
		lookups.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
			defer cancel()
			if names, err := s.lookup(ctx, devices[i].IP.String()); err == nil && len(names) > 0 {
				devices[i].Hostname = strings.TrimSuffix(names[0], ".")
			}
		})
	}
	lookups.Wait()
}

// Addresses lists the host addresses of the networks once each, without network and broadcast addresses.
func Addresses(targets []netip.Prefix) []netip.Addr {
	seen := map[netip.Addr]bool{}
	var addresses []netip.Addr
	for _, target := range targets {
		first := target.Masked().Addr()
		for ip := first; target.Contains(ip); ip = ip.Next() {
			isEdge := ip == first || !target.Contains(ip.Next())
			if (isEdge && target.Bits() < 31) || seen[ip] {
				continue
			}
			seen[ip] = true
			addresses = append(addresses, ip)
		}
	}
	return addresses
}
