package service

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/industrial-asset-hub/asset-link-sdk/v3/config"
	"github.com/industrial-asset-hub/asset-link-sdk/v3/publish"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/eclipse-slm/driver-tcpip/internal/discovery"
)

type scannerFunc func(ctx context.Context) ([]discovery.Device, error)

func (f scannerFunc) Scan(ctx context.Context) ([]discovery.Device, error) { return f(ctx) }

type identifiersRequest struct {
	config.IdentifiersRequest
	json string
}

func (r identifiersRequest) GetParameterJson() string { return r.json }

var device = discovery.Device{IP: netip.MustParseAddr("10.0.0.1")}

func TestDiscoverThenIdentify(t *testing.T) {
	service := New(scannerFunc(func(context.Context) ([]discovery.Device, error) { return []discovery.Device{device}, nil }), time.Second)
	publisher := &publish.DevicePublisherMock{}
	require.NoError(t, service.Discover(config.NewDiscoveryConfigWithDefaults(), publisher))
	require.Len(t, publisher.GetDevices(), 1)
	require.Empty(t, publisher.GetErrors())

	identifiers, err := service.GetIdentifiers(identifiersRequest{json: `{"ipAddress":"10.0.0.1"}`})
	require.NoError(t, err)
	require.NotEmpty(t, identifiers)
	_, err = service.GetIdentifiers(identifiersRequest{json: `{"ipAddress":"10.0.0.9"}`})
	require.Equal(t, codes.NotFound, status.Code(err))
	_, err = service.GetIdentifiers(identifiersRequest{json: ""})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestTimeoutKeepsFoundDevices(t *testing.T) {
	service := New(scannerFunc(func(ctx context.Context) ([]discovery.Device, error) {
		<-ctx.Done()
		return []discovery.Device{device}, ctx.Err()
	}), 10*time.Millisecond)
	publisher := &publish.DevicePublisherMock{}
	require.NoError(t, service.Discover(config.NewDiscoveryConfigWithDefaults(), publisher))
	require.Len(t, publisher.GetDevices(), 1)
	require.Len(t, publisher.GetErrors(), 1)
}

func TestScanErrorFails(t *testing.T) {
	service := New(scannerFunc(func(context.Context) ([]discovery.Device, error) { return nil, errors.New("no network") }), time.Second)
	err := service.Discover(config.NewDiscoveryConfigWithDefaults(), &publish.DevicePublisherMock{})
	require.Equal(t, codes.Unavailable, status.Code(err))
}

func TestOnlyOneDiscoveryAtATime(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	service := New(scannerFunc(func(context.Context) ([]discovery.Device, error) {
		close(started)
		<-finish
		return nil, nil
	}), time.Minute)
	done := make(chan error)
	go func() {
		done <- service.Discover(config.NewDiscoveryConfigWithDefaults(), &publish.DevicePublisherMock{})
	}()
	<-started
	err := service.Discover(config.NewDiscoveryConfigWithDefaults(), &publish.DevicePublisherMock{})
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	close(finish)
	require.NoError(t, <-done)
}
