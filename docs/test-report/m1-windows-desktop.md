# AnyUSB M1 Windows real-machine report

**2026-12-26 · AnyUSB 0.2.0 (head `ff0ae31` + M1 completion) · DESKTOP-1JEAMUN ·
Windows 11 Pro build 26200, i7-14700F · Go 1.27.5 portable · the person's own
desktop, used as both USB host and client on one machine.**

All elevated steps ran in PowerShell with `Start-Transcript` logs; the raw
transcripts are preserved in the Capy workspace under
`C:/Users/Admin/.capy/work/scratch/` (`anyusb-install2-log.txt`,
`anyusb-mock-e2e-log.txt`, `anyusb-m1-test-log.txt`). Commands and outcome
summaries are reproduced below.

## 1. Real installation of the full Windows driver stack

`scripts/install-windows.ps1 -BuildDirectory dist\windows-amd64 -DesktopInstaller`
inside an elevated PowerShell (transcript `anyusb-install2-log.txt`):

- Downloaded `usbipd-win_5.3.0_x64.msi` and `USBip-0.9.8.1-x64.exe` from the
  upstream GitHub releases, verified SHA-256 against the release digest and the
  Authenticode signature before running either installer. Both are the latest
  upstream releases as of 2026-12-26.
- Created the `AnyUSB-Peer` firewall rule (TCP 47443 from LocalSubnet +
  Tailscale CGNAT ranges), disabled the default usbipd inbound rule for managed
  mode, added the LAN discovery rule (UDP 5353, anyusbd.exe only), and
  installed the `anyusbd` service with auto-recovery actions.
- The installer exited `3010` (its reboot hint). We continued without a reboot;
  `doctor` proved the drivers were live, so the hint is advisory for this
  driver pair on this machine.
- Post-install `sc query anyusbd`: `RUNNING`. `anyusb doctor` (from the
  elevated transcript):

| Check | Result |
| --- | --- |
| usbipd-win | OK 5.3.0-54 |
| usbip-win2 | OK 0.9.8.1 |
| usbipd / VBoxUSBMon / usbip2_ude / usbip2_filter services | OK running |
| TCP 3240 loopback listener | OK |
| TCP 3240 peer isolation | OK (upstream rule disabled) |
| client USB bindings | OK (none active) |
| stlink / jlink / cmsis-dap profiles | OPTIONAL (tools not installed) |

## 2. Managed lifecycle end to end on the real binaries (mock backend)

Two real `anyusbd.exe` agents (dist/windows-amd64, built from this tree) ran
with development mock USB/IP scenarios and paired over a real TLS peer channel
on loopback ports (transcript `anyusb-mock-e2e-log.txt`). This is the AnyUSB
control-plane and connection-management path only; the USB payload is a
simulated device, so it is **not hardware compatibility evidence**.

- `pair invite` → `pair 127.0.0.1:48601 <code>`: paired both sides, peer pinned
  by certificate fingerprint.
- `share --managed` on the host; client listed the shared device, connected
  with `connect --peer … --wait 30s`; connection reached
  `state=attached phase=ready readiness=ready` in about 2 s with binding
  `serial:MOCK-COM1[ready]`.
- The `network-loss` scenario dropped the backend once; the connection
  re-attached automatically (`reconnect_count=1`, byte counters grew from
  40/593 B to 80/1186 B) with no operator action.
- `disconnect`, `unshare`, `revoke` on both sides left zero imports and zero
  shares.

## 3. Web dashboard in a real browser

Headless Chrome (puppeteer-core) loaded the authorized loopback URL produced by
`anyusb ui` (transcript-free; screenshots `anyusb-ui-local.png` and
`anyusb-ui-interact.png` in the workspace scratch):

- The dashboard rendered the agent name `DESKTOP-1JEAMUN`, the quick-start
  guide for a first run, and both real devices with correct profiles:
  "USB Input Device · HID" and "Intel(R) Wireless Bluetooth(R) · Mạng USB".
- Clicking **Kiểm tra dịch vụ và driver** ran doctor from the browser: all 12
  checks OK/optional, no console errors in either pass.

## 4. Real-run findings and the pending final validation

**Finding (fixed in this PR): Windows device-identity flap.** The first real
pairing attempt (service as USB host, a second side-by-side agent as the
managed client) paired successfully over the real TLS channel, but the managed
share failed with `device not found`. Cause: the stable device ID is hashed
from the ACPI location path
(`agent/platform/windows/adapter_windows.go`, `inventory` →
`sha256("anyusb-device-v1" + machineGuid + location)`), and the
`DEVPKEY_Device_LocationPaths` PnP read transiently returns nothing right
after a device is disabled and re-enabled. The adapter then fell back to
`instance:<InstanceId>` and minted a second identity for the same physical
port. Both PnP listing runs of this test reproduced the flap — the device
appeared as `bb0c22…` (ACPI path) and `b5b5af…` (`instance:` fallback)
minutes apart, which is exactly how an operator's saved share or connection
breaks with "device not found".

Fix: the adapter now remembers the last reported location per Windows
instance ID (`Adapter.mergeLocations`) and reuses the cached path when a fresh
read comes back empty, so one physical port keeps exactly one stable ID;
`TestAdapterLocationCacheKeepsOneIdentityAcrossEmptyReads` locks the behavior.
The installed service still ran the pre-fix binary during these attempts, so
the final loopback attach below also validates the fix in the running service.

**Remaining pending validation (one elevated run):** redeploy the fixed
binaries to the service (`install-windows.ps1 -DesktopInstaller -Upgrade`),
then: share → connect (`--confirm-risk`, policy `input`) on the onboard ITE
HID (`048d:5702`, vendor-defined — not a mouse or keyboard; the Bluetooth
radio is deliberately excluded to protect paired peripherals) → real
`usbip.exe` attach through the managed tunnel with the real `usbip2_ude`
driver → PnP/binding readiness → `pnputil /disable-device` + `/enable-device`
(the exact churn that triggered the flap) → automatic re-attach timing →
disconnect restores the native Windows stack. The side-by-side agent needs
`-ui-listen 127.0.0.1:0` because the installed service already owns the
default port — documented here as an operational note for lab setups.

## 5. Known limits of this run

- `go test -race` was not run on this machine: it needs cgo with a C compiler
  and no mingw-w64 gcc is installed. `go test ./...` and `go vet ./...` pass.
- The GitHub Actions workflow added in this PR cannot run yet (organization
  Actions billing is exhausted); it is not treated as a gate.
- The Ubuntu `.deb` from this tree was built and hashed
  (`anyusb_0.2.0_amd64.deb`) but not installed anywhere; Ubuntu clean-install
  acceptance stays in the roadmap (M3).
