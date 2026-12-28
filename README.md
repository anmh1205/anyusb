# AnyUSB

Share USB devices between Windows and Linux over LAN or Tailscale. AnyUSB
uses the operating system's USB/IP driver to attach a remote device locally.

## Status and roadmap

- Current state, verified evidence and open gaps: [state audit](docs/audit-windows-m1.md).
- Milestones to "install the app and use the device", with serial/COM for PLC
  programming first and the non-rooted Android host later:
  [roadmap](docs/roadmap.md).
- End-user guide in Vietnamese: [hướng dẫn sử dụng](docs/huong-dan-su-dung.md).
- Field anti-patterns to re-check before deploying or debugging:
  [anti-patterns](docs/anti-patterns.md).
- GitHub Actions runs the test suite on Windows and Ubuntu, but the
  organization's Actions billing is currently exhausted, so treat local
  `go build ./... && go vet ./... && go test ./...` as the acceptance gate.

## Bắt đầu nhanh bằng dòng lệnh (tiếng Việt)

Cả hai máy chạy PowerShell **Run as administrator** (dịch vụ pipe từ chối
client không nâng quyền — `anyusb` sẽ báo rõ kèm exit code nếu thiếu):

```powershell
# 1) Cài (một lần, mỗi máy) — từ thư mục checkout:
.\scripts\install-windows.ps1 -BuildDirectory .\dist\windows-amd64 -DesktopInstaller
#    Ubuntu:  sudo apt install ./anyusb_<phiên-b>_amd64.deb

# 2) Kiểm dịch vụ + driver (kỳ vọng mọi dòng OK; có cả check địa chỉ Tailscale):
anyusb doctor

# 3) Ghép cặp — máy A tạo mã, máy B nhập (mã sống 5 phút, dùng sai 3 lần thì vô hiệu):
anyusb pair invite                       # trên máy A → in "Invite code: <4 số>"
anyusb pair <IP-máy-A> <MÃ-4-SỐ>         # trên máy B
anyusb peers                             # hai bên cùng thấy tên nhau

# 4) Chia sẻ thiết bị (máy cắm USB):
anyusb list                              # xem busid/ID thiết bị
anyusb share --managed <DEVICE_ID>

# 5) Dùng thiết bị (máy lập trình):
anyusb list --peer <PEER>                # thiết bị của máy kia
anyusb connect --peer <PEER> <DEVICE_ID> --wait 60s
anyusb list --imports                    # COM/tty mới trên máy này

# 6) Giám sát máy kia (remote monitor):
anyusb remote health <PEER>              # doctor của máy kia
anyusb remote log <PEER> --lines 50      # 50 dòng cuối log dịch vụ máy kia
anyusb remote list <PEER>                # = anyusb list --peer <PEER>

# 7) Xem dữ liệu COM chảy qua tunnel (tap — máy cắm thiết bị phải bật trước
#    bằng nút "Cho phép giám sát COM" trong UI; mặc định TẮT):
anyusb tap <PEER> <DEVICE_ID>            # xem tunnel máy kia
anyusb tap --device <DEVICE_ID>          # xem tunnel máy mình

# 8) Nhật ký kiểm toán + phân quyền theo máy đã ghép cặp:
anyusb audit --since 24h                 # ai đã làm gì, lúc nào (JSONL bền trong thư mục dữ liệu agent)
anyusb peer-policy                       # xem chính sách từng peer (mặc định: toàn quyền)
anyusb peer-policy <PEER> --caps view,connect --devices <DEVICE_ID>   # giới hạn cap/thiết bị
anyusb peer-policy <PEER> --clear        # bỏ giới hạn

# 9) Debug relay (service tunnel) — đưa dịch vụ debug loopback của máy cắm
#    probe qua kênh mTLS đã ghép cặp (pyOCD remote probe, GDB RSP, J-Link
#    Remote Server, RFC 2217):
anyusb service allow pyocd               # trên máy cắm probe: cho phép 127.0.0.1:5555
anyusb service list                      # xem allowlist + lease đang dùng
anyusb forward --peer <PEER> --device <DEVICE_ID> --service pyocd   # trên máy debug
#    → in ra địa chỉ 127.0.0.1:<port> + gợi ý lệnh, ví dụ:
#      pyocd gdbserver -uremote:127.0.0.1:<port>

# Ngắt: anyusb disconnect --connection <ID>  rồi  anyusb unshare --managed <DEVICE_ID>
```

Lỗi thường gặp in thẳng bằng tiếng Việt: chưa cài dịch vụ (exit 3) hoặc cần
nâng quyền (exit 4); khi pair sai/hết hạn mã, UI/CLI chỉ dẫn mint lại phía
máy chia sẻ. Chi tiết đầy đủ: [hướng dẫn sử dụng](docs/huong-dan-su-dung.md).

## Desktop app

Install AnyUSB on both computers and open it from the Start menu or Ubuntu's
application menu. The x64 Windows installer and Ubuntu 24.04 amd64 package
are generated in `dist/desktop/`.

1. Pick the other computer from **Máy tìm thấy**. Discovery uses the LAN
   and the machines visible to an already signed-in Tailscale client.
2. On the receiving computer, check that the displayed code matches and
   click **Mã trùng, đồng ý**. Pairing is saved on both computers.
3. On the machine with the USB cable, click **Cho phép dùng** on the device.
   On the machine running your IDE, pick the paired machine and click
   **Kết nối**. AnyUSB attaches the complete USB device to that computer. For a
   USB serial function, **Cổng trên máy này** shows its local COM or
   `/dev/tty*`. Debug probes, HID, storage and other devices instead show their
   OS driver/binding state and use their native driver without requiring a COM
   port when that binding is ready.
4. For a serial function, select that port in your usual tool. In VS Code with
   ESP-IDF, run
   **ESP-IDF: Select Port to Use**, then flash or open the monitor in VS Code.
   In Arduino IDE, select the board and port and use **Upload** as usual.
   [ESP-IDF port selection](https://docs.espressif.com/projects/vscode-esp-idf-extension/en/latest/connectdevice.html) · [Arduino IDE port selection](https://docs.arduino.cc/software/ide-v2/tutorials/getting-started/ide-v2-uploading-a-sketch/)

The selected connection is remembered. AnyUSB automatically reattaches it after
an agent restart and when the remote computer, network, or USB device returns.
Click **Ngắt kết nối** to stop retrying and forget that connection.

The Windows installer prepares the service and signed upstream USB drivers;
Windows may request a reboot. The Ubuntu package installs the app launcher,
agent and backend services. Desktop access is reserved for interactive local
users. Administrators can also use the CLI and script paths below.

To build the installers, first build the Go binaries below, then run
`python scripts/package-desktop.py --help` for the required Electron archives,
release checksum list, and NSIS compiler. See [desktop packaging](docs/desktop-packaging.md).

## Build

Use Go 1.24 or newer.

```powershell
.\scripts\build.ps1
```

The script builds `anyusbd` and `anyusb` for Linux and Windows on amd64 and arm64
under `dist/`. On Linux, build the current architecture with:

```sh
mkdir -p dist
go build -trimpath -o dist/anyusbd ./agent/cmd/anyusbd
go build -trimpath -o dist/anyusb ./cli
```

## Install on Linux

```sh
sudo sh scripts/install-linux.sh dist/linux-amd64
sudo anyusb doctor
```

Ubuntu needs USB/IP utilities and modules matching its running kernel. Debian
uses the `usbip` package. The installer offers a separate loopback-restricted
stock `usbipd` service and enables the agent without requiring Python or
external ESP tooling. Add `--client-only` to skip the host module and daemon.

## Install on Windows

Run an elevated PowerShell.

```powershell
.\scripts\install-windows.ps1 -BuildDirectory .\dist\windows-amd64
& "$env:ProgramFiles\AnyUSB\anyusb.exe" doctor
```

The script previews the driver packages and prompts for consent before launching
the signed upstream installers. Reboot if requested. Remote ESP operations use
the built-in pure-Go bootloader and serial engine inside `anyusbd`, so no Python
environment or `esptool` install is required. Use `-PeerSources`
to enable an inbound Windows Firewall rule scoped to the intended peer addresses.

## Pair and share

Use an elevated terminal on Windows or `sudo` on Linux. On the host, list
physical devices, choose one, and generate a one-time code.

```text
anyusb list
anyusb share --managed DEVICE
anyusb pair invite
```

On the client, pair by LAN or Tailscale address or run `anyusb discover` on the
LAN. Use the peer ID from `anyusb peers` and the device ID from the remote list.

```text
anyusb pair HOST CODE
anyusb peers
anyusb list --peer PEER
anyusb connect --peer PEER DEVICE --wait 30s
anyusb list --connections
anyusb diagnostics
anyusb force-release --device DEVICE
anyusb disconnect --connection CONNECTION
```

`--wait 30s` waits for aggregate OS driver readiness before returning. Use
`--wait-for attached` when a vendor-specific or unknown device only needs a
confirmed native USB/IP import, or wait for an existing persistent connection
with `anyusb wait --connection CONNECTION --for ready --timeout 30s`.

`anyusb diagnostics` exports the current doctor checks, recent native-command
results and managed-controller state as JSON. On the USB host,
`force-release --device DEVICE` invalidates the active lease and briefly fences
the same peer so a stuck client cannot immediately reacquire it.

`anyusb audit [--since 24h] [--peer PEER] [--device DEVICE] [--action ACTION]
[--limit N]` reads the durable JSONL audit log (`audit.jsonl` in the agent
state directory, rotated at 5 MB with two backups). `anyusb peer-policy` lists
per-peer ACLs; `anyusb peer-policy PEER --caps view,connect --devices DEVICE`
restricts one paired peer to the listed capabilities (`view`, `connect`, `esp`,
`monitor`, `tap`, `doctor`, `log`, `service`) and devices, and `--clear`
restores full access. A peer without a policy keeps full access, and denials
answer 403 `acl_denied`.

Debug relay (service tunnel): the host allowlists loopback debug services with
`anyusb service allow pyocd` (presets: `pyocd` 5555, `openocd-gdb` 3333,
`jlink-remote` 19020, `rfc2217` 4000; `--port N` for another loopback port),
lists them with `anyusb service list` and removes them with `anyusb service
remove NAME`. On the client, `anyusb forward --peer PEER --device DEVICE
--service NAME [--local-port N]` opens a loopback listener, acquires a lease in
mode `service` for the shared device (which withdraws any USB/IP export so the
host-side tool can own the probe), relays each local connection through the
paired TLS channel and prints the tool hint, for example `pyocd gdbserver
-uremote:127.0.0.1:5555` or `gdb -ex "target remote 127.0.0.1:3333"`. Only
loopback targets are accepted; the `service` capability gates the relay for
restricted peers.

For development without USB hardware, start an isolated mock agent. For example,
on Windows PowerShell:

```powershell
anyusbd -dev-scenario cdc-ncm -data "$env:LOCALAPPDATA\AnyUSB-Lab\ncm" -socket '\\.\pipe\anyusb-lab-ncm' -peer-listen 127.0.0.1:48543
anyusb -socket '\\.\pipe\anyusb-lab-ncm' list
```

Use a second terminal for the CLI. On Linux, use a private directory you own
and an absolute socket path under it. Pair two mock agents on distinct
loopback ports to test the managed lifecycle. See the
[mock scenario and diagnostic notes](docs/api/local-usb-model.md#recovery-and-diagnostics)
for the available scenarios and failure cases.

For a connected ST-Link, J-Link or CMSIS-DAP device, explicitly run the
read-only native-tool enumeration probe when you want application-level
evidence. Vendor tools are optional and probes never run in the background:

```text
anyusb probe --connection CONNECTION stlink
anyusb probe --connection CONNECTION jlink
anyusb probe --connection CONNECTION cmsis-dap
```

Storage, input, network and real-time audio/video profiles require explicit
risk acceptance (`--confirm-risk`) for a managed connection. USB hubs are not
valid whole-device share targets. See the [general USB support and evidence
plan](docs/general-usb-support.md) for the exact support vocabulary; an
attached device is not automatically a hardware compatibility claim.

Keep TCP 47443 reachable only by the intended networks. Stock USB/IP on TCP
3240 runs separately. Managed exports require that TCP 3240 be accessible to
the agent on loopback and blocked from peer machines. Allow TCP 3240 on a
designated test network for stock-tool interoperability. The original raw
`list --remote`, `share`, `connect HOST BUSID` and `disconnect VHCI_PORT`
commands remain available for that workflow.

Foreground options include `-socket`, `-data`, `-usbip`, `-usbipd`,
`-peer-listen`, `-advertise`, `-usb-only`, and `-backend`. `-advertise` accepts
a MagicDNS name or host address for pairing in both directions. Local control
uses a root-only Unix socket or administrator-only named pipe. Run `anyusb ui`
and open the authorized loopback URL in a browser.

## Remote ESP

The following CLI workflow runs on agents started with Remote ESP enabled
(default when `-usb-only` is not set), with no Python or external `esptool`
installation required. The desktop installers configure USB forwarding for IDEs.

Use a managed shared ESP device. Disconnect its USB/IP lease before starting
an ESP operation. The host opens the serial port directly using AnyUSB's
built-in ROM SLIP bootloader and serial engine.

```text
anyusb chip-id PEER DEVICE
anyusb flash PEER DEVICE --idf build/flasher_args.json
anyusb flash PEER DEVICE 0x0=bootloader.bin 0x10000=app.bin
anyusb verify PEER DEVICE --idf build/flasher_args.json
anyusb reset PEER DEVICE
anyusb monitor PEER DEVICE --baud 115200
```

Use `--port` for a board with multiple host serial interfaces. The web UI
supports firmware selection, flash progress, serial input, baud, DTR and RTS.
The host reserves the device until a running ESP operation finishes.

See the [architecture](docs/architecture.md), [peer API](docs/api/openapi.json),
[software verification](docs/test-report/phase1-software.md), and
[hardware matrix](docs/test-report/m0.md). Phase 1 hardware acceptance
requires the Linux and Windows backends plus both physical ESP32-S3 interfaces.
