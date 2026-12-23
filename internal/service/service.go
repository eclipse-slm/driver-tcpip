// Package service implements the discovery and identifiers features of the Asset Link SDK.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/industrial-asset-hub/asset-link-sdk/v3/config"
	gd "github.com/industrial-asset-hub/asset-link-sdk/v3/generated/iah-discovery"
	"github.com/industrial-asset-hub/asset-link-sdk/v3/publish"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/eclipse-slm/driver-tcpip/internal/discovery"
	"github.com/eclipse-slm/driver-tcpip/internal/mapping"
)

type Scanner interface {
	Scan(ctx context.Context) ([]discovery.Device, error)
}

type Service struct {
	scanner Scanner
	timeout time.Duration
	running sync.Mutex

	lastLock sync.RWMutex
	last     map[string][]*gd.DeviceIdentifier // of the last scan, by IP address
}

func New(scanner Scanner, timeout time.Duration) *Service {
	return &Service{scanner: scanner, timeout: timeout}
}

func (s *Service) Discover(_ config.DiscoveryConfig, publisher publish.DevicePublisher) error {
	if !s.running.TryLock() {
		return status.Error(codes.ResourceExhausted, "another discovery is already running")
	}
	defer s.running.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	start := time.Now()
	log.Info().Dur("timeout", s.timeout).Msg("Starting discovery")

	devices, scanErr := s.scanner.Scan(ctx)
	if scanErr != nil && !errors.Is(scanErr, context.DeadlineExceeded) {
		return status.Errorf(codes.Unavailable, "scan failed: %v", scanErr)
	}
	discovered, err := mapping.ToDiscoveredDevices(devices)
	if err != nil {
		return status.Errorf(codes.Internal, "map devices: %v", err)
	}

	last := make(map[string][]*gd.DeviceIdentifier, len(devices))
	for i, device := range discovered {
		if err := publisher.PublishDevice(device); err != nil {
			return status.Errorf(codes.Canceled, "publish device: %v", err)
		}
		last[devices[i].IP.String()] = device.GetIdentifiers()
	}
	s.lastLock.Lock()
	s.last = last
	s.lastLock.Unlock()

	if scanErr != nil {
		// Not returned as an error: the Resource Management would drop the devices that were found
		message := fmt.Sprintf("scan incomplete: DISCOVERY_TIMEOUT of %s reached", s.timeout)
		log.Warn().Int("devices", len(devices)).Msg(message)
		if err := publisher.PublishError(&gd.DiscoverError{
			ResultCode: int32(codes.DeadlineExceeded), Description: message,
		}); err != nil {
			return status.Errorf(codes.Canceled, "publish error: %v", err)
		}
		return nil
	}
	log.Info().Int("devices", len(devices)).Dur("duration", time.Since(start)).Msg("Finished discovery")
	return nil
}

func (s *Service) GetSupportedOptions() []*gd.SupportedOption { return nil }

func (s *Service) GetSupportedFilters() []*gd.SupportedFilter { return nil }

func (s *Service) GetIdentifiers(request config.IdentifiersRequest) ([]*gd.DeviceIdentifier, error) {
	var parameters mapping.ConnectionParameters
	if err := json.Unmarshal([]byte(request.GetParameterJson()), &parameters); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid connection parameters: %v", err)
	}
	s.lastLock.RLock()
	defer s.lastLock.RUnlock()
	identifiers, ok := s.last[parameters.IPAddress]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "device %q was not found by the last discovery", parameters.IPAddress)
	}
	return identifiers, nil
}
