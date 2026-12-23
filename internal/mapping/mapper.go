// Package mapping converts scan results to the device model of the Asset Link SDK.
package mapping

import (
	"encoding/json"
	"fmt"
	"strings"

	gd "github.com/industrial-asset-hub/asset-link-sdk/v3/generated/iah-discovery"
	"github.com/industrial-asset-hub/asset-link-sdk/v3/model"

	"github.com/eclipse-slm/driver-tcpip/internal/discovery"
)

const (
	parameterSchema = "urn:eclipse-slm:driver-tcpip:connection-parameters:1"
	// A TCP scan cannot tell these, but the Resource Management needs a value to accept the device
	unknownManufacturer = "Unknown"
	productName         = "TCP/IP device"
)

// ConnectionParameters identify a device in later requests of the Resource Management.
type ConnectionParameters struct {
	IPAddress  string   `json:"ipAddress"`
	MACAddress string   `json:"macAddress,omitempty"`
	Hostname   string   `json:"hostname,omitempty"`
	OpenPorts  []uint16 `json:"openPorts"`
}

// ToDiscoveredDevices maps all devices of one scan. A MAC address that several addresses share (a device with several
// addresses, or a router answering for others) does not identify one of them, so these are identified by address.
func ToDiscoveredDevices(devices []discovery.Device) ([]*gd.DiscoveredDevice, error) {
	macUses := map[string]int{}
	for _, device := range devices {
		macUses[device.MAC]++
	}
	result := make([]*gd.DiscoveredDevice, 0, len(devices))
	for _, device := range devices {
		id := "ip:" + device.IP.String()
		if device.MAC != "" && macUses[device.MAC] == 1 {
			id = "mac:" + strings.ReplaceAll(device.MAC, ":", "-")
		}
		mapped, err := toDiscoveredDevice(device, id)
		if err != nil {
			return nil, err
		}
		result = append(result, mapped)
	}
	return result, nil
}

func toDiscoveredDevice(device discovery.Device, id string) (*gd.DiscoveredDevice, error) {
	ip := device.IP.String()
	name := device.Hostname
	if name == "" {
		name = ip
	}
	_, serial, _ := strings.Cut(id, ":")

	info := model.NewDevice("EthernetDevice", name)
	info.AddNameplate(unknownManufacturer, "urn:eclipse-slm:tcpip:"+id, productName, productName, "", serial)
	info.AddIPv4(info.AddNic("eth", device.MAC), ip, "", "")
	info.AddDescription(description(device.OpenPorts))

	ports := device.OpenPorts
	if ports == nil {
		ports = []uint16{}
	}
	parameters, err := json.Marshal(ConnectionParameters{
		IPAddress: ip, MACAddress: device.MAC, Hostname: device.Hostname, OpenPorts: ports,
	})
	if err != nil {
		return nil, fmt.Errorf("encode connection parameters: %w", err)
	}
	discovered := info.ConvertToDiscoveredDevice()
	discovered.ConnectionParameterSet = &gd.ConnectionParameterSet{
		SchemaUri: parameterSchema, ParameterJson: string(parameters),
	}
	return discovered, nil
}

func description(ports []uint16) string {
	if len(ports) == 0 {
		return "Found by TCP scan, none of the scanned ports is open"
	}
	return "Found by TCP scan, open ports: " + strings.Trim(strings.ReplaceAll(fmt.Sprint(ports), " ", ", "), "[]")
}
