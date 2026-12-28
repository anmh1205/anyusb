# AnyUSB architecture

**Phase 1 design.** The [M0 report](test-report/m0.md) records the evidence and
open hardware checks. The builds carry the Linux and Windows backends, peer
control plane, Remote ESP operations, local web UI and CLI.

The data plane forwards a whole USB device; COM/tty discovery is only one kind
of client-side binding. The [general USB support plan](general-usb-support.md)
defines the implemented function/binding model and class-aware policy plus the
remaining physical ST-Link/J-Link compatibility work, without changing that
whole-device lease boundary.

## Components and interfaces

Each Windows or Linux machine can act as a USB host, a USB client, or both.
`anyusbd` is a Go service managed by systemd or the Windows Service Control
Manager. `anyusb` and the loopback web UI use its local API. Device drivers such
as CP210x, CH340, CDC ACM, and the Windows JTAG interface driver bind on the
importing computer during USB passthrough. Remote ESP operations use the drivers
and physical port on the exporting computer. [USB/IP protocol](https://docs.kernel.org/usb/usbip_protocol.html)

```mermaid
flowchart LR
    CLI[Local CLI and web UI] --> C[Client anyusbd]
    C <-->|Mutual TLS, HTTPS and WebSocket| H[Host anyusbd]
    C --> V[Client USB/IP virtual controller]
    V <-->|USB/IP on loopback| R[Client relay]
    R <-->|Lease-authorized binary WebSocket| H
    H <-->|USB/IP on loopback TCP 3240| S[Host USB/IP backend]
    T[Stock USB/IP client] -.->|Direct TCP 3240 on trusted lab network| S
    H --> E[Built-in ESP bootloader and serial service]
    S --> U[Physical USB device]
    E --> U
```

| Platform | Exports local devices | Imports remote devices | Inventory and events |
| --- | --- | --- | --- |
| Linux | `usbip-host`, `usbipd`, `usbip bind` and `usbip unbind` | `vhci_hcd`, `usbip list --remote`, `usbip attach`, `usbip port`, `usbip detach` | sysfs topology, udev notifications and inventory reconciliation |
| Windows | `usbipd-win` service, `usbipd bind`, `usbipd unbind` | `usbip-win2` UDE, `usbip.exe list`, `attach`, `port`, `detach` | `usbipd state` JSON, PnP location paths and device notifications |

The agent polls Linux sysfs or Windows PnP for inventory changes. The native
local API uses a root-only Unix socket or administrator-only named pipe. It serves device and import
snapshots, share and unshare, connect and disconnect, diagnostics, and a
newline-delimited JSON event stream. Mutations are serialized across callers.
The native `usbipd` remains a separate service. The M1 agent neither starts it
nor changes firewall rules. The loopback UI exposes the same operations through
an ephemeral bearer token and same-origin checks.

The adapter exposes `ListLocalDevices`, `Export`, `Unexport`, `ListRemote`,
`Attach`, `Detach`, and `WatchHotplug`. Use typed state for inventory, errors,
session identifiers, and export readiness. Prefer structured backend state such
as `usbipd state` or sysfs when available. Wrap commands using explicit executable
paths and argument arrays. Preserve exit code and stderr for diagnostics and
normalize known errors such as absent, busy, permission denied, and unsupported.
Enumerate imported devices separately to prevent exporting them again. On Windows,
use the virtual port reported by the import backend to find the corresponding PnP
device and its interface handles. The usbip-win2 hub port is matched to the PnP
device address below its emulated root hub, so identical VID/PID devices still
resolve to their own COM ports. [Linux tooling](https://github.com/torvalds/linux/blob/master/tools/usb/usbip/README), [Windows host automation](https://github.com/dorssel/usbipd-win/wiki/Automation), [Windows client CLI](https://github.com/vadimgrn/usbip-win2/blob/v.0.9.8.1/userspace/usbip/usbip.cpp)

Device inventory also models USB interface functions. Imported-device state
maps those functions to client-local bindings such as serial, HID, block,
network, debug-driver and generic USB objects, then reports readiness separately
from the existence of the native USB/IP port. `serial_ports` remains a v1
compatibility view rather than the transport contract. See the
[function and binding ADR](adr/0006-usb-functions-bindings-readiness.md).
Concrete additive fields and local managed endpoints are illustrated in the
[local USB model](api/local-usb-model.md).

## Control plane and leases

LAN mDNS advertises control-plane endpoints. Remote peers can enter a host, IP,
or Tailscale MagicDNS name. Pairing pins each peer's long-lived identity key. A
versioned HTTPS API provides snapshots and mutations. A WebSocket carries device
events and job logs. See the [protocol ADR](adr/0002-control-plane.md).

The agent that owns the physical port grants and serializes an exclusive lease
for each device. Share records the operator's sharing intent. A managed export
is published for a passthrough lease. A remote-operations lease requires any
USB/IP session to be drained, the export withdrawn, and the host's local serial
interface reopened. If ownership is uncertain, the operation fails with a busy
or recovery-needed state. The second client gets a conflict identifying the
current lease holder. Unshare and mode changes that conflict with a running job
return busy.

Every lease has a server-issued ID, a mode, and a generation or fencing token.
The host serializes side effects and validates the current generation before
applying asynchronous results. Lease expiry or revocation invalidates new work.
An active flash keeps the device reserved until the subprocess exits and serial
ownership is reconciled, including when its initiating client disconnects.
After an agent restart, reconcile unknown exports and sessions before opening a
local port or granting a managed lease.

The importing agent persists the operator's desired peer/device attachment, not
the short-lived remote lease ID or USB bus ID. It recreates the lease, loopback
tunnel, and native import after its own restart and keeps retrying while the
peer, network, or device is absent. An explicit disconnect removes that desired
attachment. This keeps recovery automatic without treating a stale native
virtual port as proof that a current lease still exists.

### Audit log and peer ACL

Every security-relevant action appends one JSON line to `audit.jsonl` in the
agent state directory (mode 0600, fsync per record, rotated at 5 MB keeping two
backups): lease acquire/release/force-release, tunnel attach/reattach/close,
connection connect/disconnect/attach, ESP job start/finish and monitor, tap
toggle/watch, pairing, peer revoke/address, share/unshare, profile probe and
ACL denials. Records carry `ts`, `actor` (peer ID or `local`), `action`,
`device`, `mode`, `result`, `detail` and `request_id`. The log is local-only:
`GET /v1/mesh/audit` and `anyusb audit` read it; audit write failures are
logged and never fail the audited operation.

A per-peer policy (`peer_policy` in `state.json`) restricts one paired peer to
a list of capabilities (`view`, `connect`, `esp`, `monitor`, `tap`, `doctor`,
`log`, `service`) and device IDs. An empty list on one axis means no
restriction on that axis; a peer without a policy entry keeps full access, and
revoking the peer drops its policy. The peer plane enforces the policy on
shared-device listing, events, leases, tunnels, ESP jobs/logs/monitor, tap,
doctor and log-tail; a denial answers 403 `acl_denied` and is audited.

### Debug relay / service tunnel

Debug probes over USB/IP pay one USB transfer per SWD/JTAG transaction, and the
vendor remote servers (pyOCD remote probe on TCP 5555, OpenOCD GDB server on
3333, J-Link Remote Server on 19020, RFC 2217 on 4000) are plaintext and
unauthenticated. The service tunnel relays one allowlisted loopback TCP service
on the host through the paired mutual-TLS peer plane instead:

- The host keeps an explicit allowlist (`services` in `state.json`): name,
  loopback host (`127.0.0.1` or `::1` only) and port. Presets exist for
  `pyocd`, `openocd-gdb`, `jlink-remote` and `rfc2217`; custom names require an
  explicit port. Non-loopback targets are rejected at allowlist time and
  re-checked before dialing.
- A peer acquires a lease in mode `service` for a shared device
  (`POST /v1/leases` with `mode: "service"`, `service: "pyocd"`). The host
  withdraws any USB/IP export so the host-side tool can own the probe, refuses
  USB/IP leases while the service lease is active, and gates the lease on the
  `service` peer capability. The lease renews like a USB/IP lease and expires
  after 30 seconds without renewal; force-release and release work the same
  way.
- `GET /v1/service/{leaseID}` (WebSocket subprotocol `anyusb-service-v1`)
  relays one active connection per lease to the allowlisted target. The client
  side (`anyusb forward --peer PEER --device DEVICE --service NAME
  [--local-port N]`) opens a loopback listener, renews the lease, relays each
  local connection and prints the tool hint. Service leases, tunnel open/close
  and forward start/stop are audited.

This is Phase 1 (mock-verified relay); a pure-Go host-side debug engine
(CMSIS-DAP/ST-Link speaking pyOCD remote-probe or GDB RSP without Python or
USB/IP) remains Phase 2 and needs real hardware.

### TCP 3240 access by backend

| Backend | Network control | Limit |
| --- | --- | --- |
| Linux `usbipd` | Host firewall scoped to approved source addresses and interfaces, or a Tailscale grant for TCP 3240 | USB/IP has no peer authentication. Any permitted machine can request any export reachable on that listener. |
| Windows `usbipd-win` | Replace or narrow the installer's local-subnet rule with an explicit Windows Firewall scope, or use a Tailscale grant on the Tailnet path | `AutoBind` matches devices and can make them available to the network. It provides no AnyUSB identity or lease check. Broad parallel allow rules can bypass a narrower rule. |
| Linux `vhci_hcd` and Windows `usbip-win2` | Clients initiate the outgoing USB/IP connection | These clients cannot enforce the host's pairing policy. |

Use the host firewall to cover all listening paths, including IPv6 and any LAN
path outside the tailnet. A source-address allowlist can approximate a paired
node allowlist when network identity is stable and verified. Tailscale grants
protect the tailnet path. Standard USB/IP carries USB traffic without its own
encryption. Pairing alone grants no access to TCP 3240. [Debian usbipd manual](https://manpages.debian.org/bookworm/usbip/usbipd.8.en.html), [Windows installer rule](https://github.com/dorssel/usbipd-win/blob/v5.3.0/Installer/Server.wxs), [Windows AutoBind policy](https://github.com/dorssel/usbipd-win/wiki/New-design:-policies), [Tailscale grants](https://tailscale.com/docs/features/access-control/grants)

Managed imports use a mutually authenticated tunnel and validate the first
import request against the leased busid. Block direct network access to TCP
3240 for managed deployments. Test stock-tool interoperability on a designated
trusted network where direct access is intentional. See the
[managed import ADR](adr/0005-managed-usbip-tunnel.md).
[USB/IP import request](https://docs.kernel.org/usb/usbip_protocol.html#protocol)

## Identity and recovery

A stable device record belongs to a physical USB port on a host. VID, PID and
serial describe its current incarnation and help detect swaps. The current
`busid`, client virtual port, and COM/tty names are transient. Explicitly
approved runtime and bootloader identities can share a record when they appear
at the same location. See the [identity ADR](adr/0003-device-identity.md) and
[reconnect ADR](adr/0004-reconnect.md).

## Remote ESP operations

The peer uploads an ESP-IDF `flasher_args.json` and its referenced BIN files, or
an explicit list of offsets and firmware files. The host normalizes either input
to a typed manifest. Validate allowed options, file sizes, paths, offsets and
overlaps before running the job. The job executes inside a per-request workspace
using AnyUSB's built-in pure-Go ROM SLIP bootloader and serial engine (requiring
no external Python or `esptool` installation) and streams sequenced stdout,
stderr, and terminal status. `doctor` reports built-in ESP engine readiness.
Use typed operations for chip identification, erase, write, verify, and reset.
[Espressif ROM serial protocol reference](https://docs.espressif.com/projects/esptool/en/latest/esp32s3/esptool/basic-commands.html)

The serial monitor uses a leased host-local port and a separate WebSocket for
byte input/output, baud changes, and DTR/RTS state. Reset uses the selected
board's host-local reset strategy. Native USB Serial/JTAG ports (`0x303A:0x1001`)
use dedicated IO0/EN sequencing and watch-dog cleanup over USB CDC control
lines, avoiding external remote-serial bottlenecks. [ESP32-S3 USB Serial/JTAG](https://docs.espressif.com/projects/esp-idf/en/stable/esp32s3/api-guides/usb-serial-jtag-console.html)

## Operator interfaces and deployment

Serve the web UI on loopback with local authorization, origin checking and
request forgery protection. The local devices view presents sharing and lease
status. The remote devices view presents connection, recovery and disconnect
controls. It displays any COM or tty ports detected on the importing machine so
local applications can use them directly. Desktop packages start the service
with `-usb-only`. Full-mode agents expose the built-in ESP CLI workflows without
external runtime setup.

The CLI exposes `anyusb list`, `share`, `unshare`, `connect`, `disconnect`,
`flash`, `monitor`, `reset`, and `doctor`. It calls the local agent so that the
CLI and UI share the same lease and backend behavior. `doctor` reports binary
and driver versions, module/service readiness, port listener state, network
scope, and corrective actions.

The initial distribution will use upstream Windows installers as separate
dependencies with a preview and explicit administrator consent. Display the
driver packages, services, firewall impact and reboot expectations before
installation. Linux installation will use the distro's USB/IP tools, configure
the host and virtual controller modules to load at boot, and install a systemd
unit. See [license and signature findings](test-report/m0.md#licenses-and-signatures).

Keep the requested `agent/`, `agent/platform/{linux,windows}/`, `agent/esp/`,
`cli/`, `web/`, `docs/`, and `scripts/` layout. Add implementation directories
when their milestones start. Later Android work can use the same documented
control API for ESP operations and the standard USB/IP protocol for a separate
Android host or optional rooted client.
