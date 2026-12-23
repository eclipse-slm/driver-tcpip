# driver-tcpip

TCP/IP driver of [Eclipse SLM](https://github.com/eclipse-slm/slm). It finds devices in configured IPv4 networks by
opening TCP connections and reports them to the Resource Management. The driver is an asset link built on the
[Asset Link SDK](https://github.com/industrial-asset-hub/asset-link-sdk) and registers itself at the driver registry.

> [!WARNING]
> Scan only networks you are allowed to scan. Some industrial controllers react badly to unexpected connections. Start
> with a small range, few ports and a low `SCAN_CONCURRENCY`, outside of production.

## How devices are found

The driver tries every port of `SCAN_PORTS` on every address of `SCAN_TARGETS` and closes the connection at once, without
sending data. A host is reported if it accepts **or refuses** at least one connection. Hosts that silently drop all
connections (firewall) are not found. A firewall that refuses connections on behalf of other addresses makes these look
like devices.

| Reported value | Source |
|---|---|
| Name | reverse DNS, otherwise the IP address |
| MAC address | ARP table of the driver: only for hosts in a network it is directly connected to (in Docker usually only with `--network host`), on Linux |
| Open ports | in the description and the connection parameters |
| Manufacturer, product | not visible in a TCP scan: `Unknown`, `TCP/IP device` |

A device is identified by its MAC address, or by its IP address if the MAC address is unknown or shared by several
addresses. Without a MAC address, a device that gets a new IP address appears as a new device.

If `DISCOVERY_TIMEOUT` is reached, the driver reports the devices found so far and logs a warning.

## Configuration

| Environment variable | Default | Meaning |
|---|---|---|
| `SCAN_TARGETS` | *(required)* | IPv4 networks and addresses, comma separated, e.g. `192.168.1.0/24,10.0.0.5`. At most a `/16` per entry |
| `SCAN_PORTS` | `22,80,102,443,502,4840,44818` | TCP ports, comma separated (SSH, HTTP, S7, HTTPS, Modbus, OPC UA, EtherNet/IP) |
| `SCAN_CONCURRENCY` | `128` | connection attempts at the same time |
| `CONNECT_TIMEOUT` | `1s` | how long to wait for an answer |
| `DISCOVERY_TIMEOUT` | `2m` | limit for one discovery |
| `GRPC_SERVER_ENDPOINT_ADDRESS` | host name | name under which the Resource Management reaches the driver |
| `GRPC_REGISTRY_ADDRESS` | `localhost:50051` | driver registry |
| `LISTEN_ADDRESS` | `0.0.0.0` | address the driver listens on |
| `GRPC_PORT` | `18081` | gRPC port; the next port is reserved for the HTTP server of the SDK |
| `LOG_LEVEL` | `info` | `trace`, `debug`, `info`, `warn`, `error` |

A scan takes at most about *addresses × ports ÷ `SCAN_CONCURRENCY` × `CONNECT_TIMEOUT`*: 14 seconds for a `/24` with the
defaults. The driver logs this value at the start and warns if it exceeds `DISCOVERY_TIMEOUT`.

## Run with Eclipse SLM

Add the driver to the `env.override.yml` of the
[installation](https://eclipse-slm.github.io/slm/docs/getting-started/installation):

```yaml
RESOURCE_MANAGEMENT:
  DRIVERS:
    ENABLED: true
    COMPOSE_DEFINITION:
      services:
        driver-tcpip:
          image: ghcr.io/eclipse-slm/driver-tcpip:main
          restart: always
          networks:
            eclipse-slm_default:
              aliases:
                - driver-tcpip
          environment:
            SCAN_TARGETS: 192.168.1.0/24
            GRPC_SERVER_ENDPOINT_ADDRESS: driver-tcpip
            GRPC_REGISTRY_ADDRESS: driver-registry:50051
```

## Build and test

```bash
go vet ./... && go test -race ./...
docker build -t driver-tcpip .
```

## License

Apache License 2.0, see [LICENSE](LICENSE).
