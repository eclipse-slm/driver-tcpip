package mapping

import (
	"net/netip"
	"strings"
	"testing"

	gd "github.com/industrial-asset-hub/asset-link-sdk/v3/generated/iah-discovery"
	"github.com/stretchr/testify/require"

	"github.com/eclipse-slm/driver-tcpip/internal/discovery"
)

// flatten collects the text values by classifier path, like the Resource Management does.
func flatten(identifiers []*gd.DeviceIdentifier, values map[string]string) map[string]string {
	for _, identifier := range identifiers {
		if children := identifier.GetChildren(); children != nil {
			flatten(children.GetValue(), values)
			continue
		}
		_, path, _ := strings.Cut(identifier.GetClassifiers()[0].GetValue(), "#")
		values[path] = identifier.GetText()
	}
	return values
}

func mapAll(t *testing.T, devices ...discovery.Device) (result []map[string]string) {
	discovered, err := ToDiscoveredDevices(devices)
	require.NoError(t, err)
	for _, device := range discovered {
		result = append(result, flatten(device.GetIdentifiers(), map[string]string{}))
	}
	return result
}

// The Resource Management reads these without a check (DataFormatUtil): one missing value fails the whole discovery.
func TestRequiredValuesArePresent(t *testing.T) {
	values := mapAll(t, discovery.Device{IP: netip.MustParseAddr("10.0.0.2")})[0]
	for path, want := range map[string]string{
		"product_instance_identifier/manufacturer_product/id":                "urn:eclipse-slm:tcpip:ip:10.0.0.2",
		"product_instance_identifier/manufacturer_product/manufacturer/name": "Unknown",
		"product_instance_identifier/manufacturer_product/product_id":        "TCP/IP device",
		"product_instance_identifier/serial_number":                          "10.0.0.2",
		"connection_points/ipv4_address":                                     "10.0.0.2",
	} {
		require.Equal(t, want, values[path], "%s in %v", path, values)
	}
}

func TestIdentity(t *testing.T) {
	const id = "product_instance_identifier/manufacturer_product/id"
	device := func(ip, mac string) discovery.Device { return discovery.Device{IP: netip.MustParseAddr(ip), MAC: mac} }
	values := mapAll(t,
		device("10.0.0.1", "00:11:22:33:44:55"),
		device("10.0.0.2", "00:11:22:33:44:66"),
		device("10.0.0.3", "00:11:22:33:44:66"),
		device("10.0.0.4", ""),
	)
	require.Equal(t, "urn:eclipse-slm:tcpip:mac:00-11-22-33-44-55", values[0][id])
	require.Equal(t, "urn:eclipse-slm:tcpip:ip:10.0.0.2", values[1][id], "shared MAC address")
	require.Equal(t, "urn:eclipse-slm:tcpip:ip:10.0.0.3", values[2][id], "shared MAC address")
	require.Equal(t, "urn:eclipse-slm:tcpip:ip:10.0.0.4", values[3][id])
}

func TestConnectionParametersAndDescription(t *testing.T) {
	discovered, err := ToDiscoveredDevices([]discovery.Device{
		{IP: netip.MustParseAddr("10.0.0.1"), Hostname: "plc", OpenPorts: []uint16{80, 502}},
		{IP: netip.MustParseAddr("10.0.0.2")},
	})
	require.NoError(t, err)
	require.JSONEq(t, `{"ipAddress":"10.0.0.1","hostname":"plc","openPorts":[80,502]}`, discovered[0].GetConnectionParameterSet().GetParameterJson())
	require.JSONEq(t, `{"ipAddress":"10.0.0.2","openPorts":[]}`, discovered[1].GetConnectionParameterSet().GetParameterJson())
	require.Contains(t, discovered[0].String(), "open ports: 80, 502")
}
