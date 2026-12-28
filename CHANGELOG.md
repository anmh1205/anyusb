# Changelog

## Unreleased

- Debug relay / service tunnel (B2 Phase 1): relay one allowlisted loopback
  TCP service on the host — pyOCD remote probe (5555), OpenOCD/GDB RSP
  (3333), J-Link Remote Server (19020), RFC 2217 (4000) or a custom
  loopback port — to a paired peer over the existing mutual-TLS peer plane.
  The host keeps an explicit allowlist (`PUT /v1/mesh/services/{name}`,
  `GET /v1/mesh/services`, `DELETE /v1/mesh/services/{name}`; loopback
  targets only, never a LAN address). A peer acquires a lease in mode
  `service` for a shared device (`POST /v1/leases` with `mode: "service"`,
  `service: "pyocd"`), which withdraws any USB/IP export so the host-side
  tool can own the probe and blocks USB/IP leases while it is active, then
  opens `GET /v1/service/{leaseID}` (WebSocket subprotocol
  `anyusb-service-v1`). Client side: `anyusb forward --peer PEER --device
  DEVICE --service NAME [--local-port N]` opens a loopback listener, renews
  the lease, relays each local connection and prints the tool hint (for
  example `pyocd gdbserver -uremote:127.0.0.1:5555`). Host allowlist is
  managed with `anyusb service list|allow|remove`. Service leases and
  tunnels are audited (`service.allow`, `service.remove`,
  `service.tunnel.open`, `service.tunnel.close`, `service.forward.start`,
  `service.forward.stop`) and gated by the `service` peer capability; doctor
  reports optional pyOCD/OpenOCD/J-Link Remote Server tools. Mock e2e only —
  real probe timing and vendor tools stay pending hardware (M4).
- Durable audit log: every security-relevant action — lease acquire/release/
  force-release, tunnel attach/reattach/close, connection connect/disconnect/
  attach, ESP job start/finish and monitor, tap toggle/watch, pairing, peer
  revoke/address, share/unshare, profile probe, ACL denials — appends one JSON
  line to `audit.jsonl` in the agent state directory (0600, fsync per record,
  rotated at 5 MB keeping two backups). The log survives restarts and is read
  through `GET /v1/mesh/audit?since=&limit=&peer=&device=&action=` (local API)
  or `anyusb audit [--since 24h] [--peer PEER] [--device DEVICE] [--action
  ACTION] [--limit N]`. Audit write failures are logged and never fail the
  audited operation.
- Per-peer ACL: `PUT /v1/mesh/peers/{peer}/policy` stores `{caps, devices}`
  for one paired peer (persisted in `state.json`, dropped on revoke);
  `GET /v1/mesh/peer-policies` lists them and `DELETE
  /v1/mesh/peers/{peer}/policy` restores full access. Capabilities are
  `view`, `connect`, `esp`, `monitor`, `tap`, `doctor`, `log` and `service`;
  an empty list on one axis means no restriction on that axis, and a peer
  without a policy keeps the pre-ACL behavior. The peer plane enforces the
  policy on shared-device listing, events, leases, tunnels, ESP jobs/logs/
  monitor, tap, doctor and log-tail; denials answer 403 `acl_denied` and are
  audited. CLI `anyusb peer-policy [PEER --caps … --devices … | --clear]`.
- Usage metrics for the dashboard: the agent now accumulates real usage
  counters from its own event stream — device attach/reattach/disconnect
  counts per local day, how long each device stayed attached, and
  per-peer lease counts and seconds — persisted to metrics.json in the
  state dir (throttled flush, survives restarts) and served at
  `GET /v1/mesh/metrics`. The UI grows a "Hoạt động & số liệu" panel with
  the day table, the hot-device leaderboard, and per-peer usage.
- Remote serial tap (the remote monitor's phase 2): the machine that owns
  the device can opt in per shared device — off by default, persisted — to
  let a paired machine watch the byte stream of its managed tunnel. The
  host-side relay decoder extracts USB/IP URB endpoint payloads and falls
  back to direction-tagged raw chunks for traffic that is not USB/IP. The
  stream rides the existing pair TLS channel (`GET /v1/tap/{device}` on the
  peer plane, `GET /v1/mesh/tap/{device}/stream` locally, forwarded for
  peers), a watcher that falls behind is dropped rather than slowing the
  relay, and turning the opt-in off detaches every watcher at once. CLI
  `anyusb tap PEER DEVICE | tap --device DEVICE`, UI toggle plus a "Xem
  stream COM" viewer with the monitored-data label. Mock e2e: paired
  instances exchange burst frames both directions, 403 while disabled,
  stream dies with the opt-in — mock evidence, URB layout pending M2
  hardware verification.
- CLI doctor tables (both `anyusb doctor` and `anyusb remote health`) label a
  failed mandatory check FAIL instead of the meaningless CHECK; the two
  tables now share one status renderer. The console-only log-tail error is
  Vietnamese like every other operator-facing message.
- The client now reattaches the import after its tunnel dies: when the
  relay reports the tunnel ended, the next maintenance pass detaches every
  import that dialed through that lease's listener and attaches a fresh one,
  instead of keeping the dead connection and reporting "attached" forever.
  Found by the tunnel soak — reattach storms recovered uptime from 69% to
  99.6% in a 2-minute echo-storm run; regression test
  `TestClientReattachesAfterTunnelDrop` pins the contract.
- Tunnel relay teardown is deterministic on Windows: when one pump finishes
  (peer close, EOF, or cancellation) the relay now closes BOTH connections
  instead of deadline-tricking them — a pump parked in a deadline-less read
  on Windows IOCP only unblocks on Close — and it waits at most 2 s for the
  second pump before returning. New relay tests pin half-close teardown,
  cancellation mid-copy, and backpressure without deadlock (`go test -race`
  clean).
- Load harnesses for the layer that needs no hardware (mock scenarios, not
  hardware evidence): the mock adapter grows `echo` and `echo-storm`
  backends — echo every byte back; the storm drops each connection after
  20–90 s — plus `ConnForSoak`/`EnableSoakDriver` so a soak driver can own
  the live import connection instead of the idle-drain monitor.
  `agent/mesh/soak_test.go` runs a ≥2 h tunnel soak (uptime %, reattach
  count, burst latency p50/p95/p99, throughput) with
  `go test -tags soak -run TestSoakTunnel -timeout 3h ./agent/mesh/`.
- Throughput benches (`go test -bench` in `agent/mesh`): the full-tunnel
  echo round trip moves 48–192 MB/s and the relay alone 71–693 MB/s at 4/16/
  64 KiB chunks on the dev desktop — two to three orders of magnitude above
  the 400 KB/s USB-serial ceiling the tunnel must stay wider than.
- Fuzz targets for the parsers that read data produced outside our control:
  `FuzzUSBIPEndpoint` and `FuzzRemoteList` (usbip CLI output) and
  `FuzzImportRequestHeader` (the 40-byte usbip import request) — 45 s each,
  no findings.

- Remote monitor (the "look through the peers" layer): the peer plane now
  exposes the agent's doctor verdict (`GET /v1/doctor`) and its service log
  tail (`GET /v1/log-tail`, last 400 lines / 64 KiB, injected by the anyusbd
  process; console-only agents answer 501 with an explanation). The local
  API forwards both under `/v1/mesh/peers/{peer}/…`, the CLI grows
  `anyusb remote health <peer>` and `anyusb remote log <peer> [--lines N]`
  (plus `remote list` as the explicit form of `list --peer`), and the web UI
  adds a "Giám sát máy kia" block with a remote doctor run and log viewer.
  The peer channel stays the paired TLS identity; no new port or credential.
  The serial data tap on the host side is documented as phase 2 in
  `docs/remote-monitor.md` (decision recorded, not implemented).
- Verified end to end without elevation: two local mock instances paired
  over loopback — mint → pair → share → `remote list` → `remote health`
  (doctor table of the peer) → attach (state=attached readiness=ready
  ports=MOCK-COM1) → `remote log` returns the peer's real log lines and
  its file path → disconnect clean. Label: mock instances, not hardware
  evidence.
- Peer API surface documented: `/v1/doctor` and `/v1/log-tail` in
  `docs/api/openapi.json` with the HealthCheck and LogTail schemas.

- CLI preflight: every control-pipe command now explains the two operator
  mistakes in Vietnamese instead of a raw pipe error — service not
  installed ("Chưa cài dịch vụ AnyUSB trên máy này…", exit code 3, the
  failure that silently wasted three pairing codes on 2026-12-27) and
  non-elevated clients ("…Run as administrator…", exit code 4). Verified
  live on the real machine: non-elevated `anyusb list` exits 4 with the
  Vietnamese guidance plus the original detail line.
- Minting a new invite while one is still pending now flags
  `replaced_pending` in the response; the UI warns that the previous code
  is dead, and pairing attempts with a mismatched/expired code map to a
  Vietnamese "mint a new code on the sharing machine" message.
- Draft release notes for v0.2.1 (`docs/release-notes/0.2.1.md`) plus the
  locally built artifacts (four archives + `checksums.txt`, `dist/release-
  v0.2.1/`) so publishing is a single step once the owner approves it.
- README gains a Vietnamese CLI quickstart (install → doctor → pair →
  share → connect) with the current commands and exit-code behavior.

- Roadmap gains a dated progress block (2026-12-27): what merged and holds
  real evidence (identity persistence across three service restarts, the
  Vietnamese UI error pipeline, the update flow, the release script, the
  service health loop, the two-machine troubleshooting runbook) and what is
  genuinely blocked (owner UAC for the SERVER combo install, the physical
  USB-serial adapter, bare-metal Ubuntu for M3, publishing the first
  release, installer signing).

- New field-lessons catalog (`docs/anti-patterns.md`): every real trap hit
  while bringing the product up on two machines — stale dist deploys, a
  preinstalled usbipd masking a missing service, the Tailscale APIPA state,
  invite minting clearing the pending code, pipe elevation, MSYS quoting,
  the service-held-binary copy retry, ProgramData ACLs, exit codes masked
  by pipelines, and the mock-versus-hardware evidence rule. Linked from the
  README.

- Test-only fix: the health loop unit test counted doctor passes with an
  unsynchronized field read from two goroutines; the counter is now
  mutex-protected so the race detector stays clean.

- The service records its own health in the rotating log: a background loop
  runs the adapter's doctor suite every five minutes and logs only state
  changes (first pass logs the full verdict, later lines appear when a check
  flips, optional checks are never logged). This gives operators a failure
  history in the log itself — for example the exact moment the Tailscale
  adapter loses its address — instead of only a point-in-time doctor run.

- The web UI also translates HTTP status fallbacks ("Gateway Timeout",
  "Service Unavailable", "Bad Gateway", "Forbidden", "Unauthorized",
  "Not Found") into Vietnamese sentences instead of raw English statuses.

- `anyusb doctor` on Windows now checks the Tailscale tunnel adapter's
  address: it warns when the adapter exists but only holds an
  autoconfiguration (169.254.x.x) address, which is the real failure seen on
  2026-12-27 (tailscaled still connected, no remote machine could reach the
  peer endpoint on TCP 47443) and the exact case the new M2 runbook
  troubleshooting section 2.1 fixes. The PowerShell probe itself was
  verified live on the affected machine (returns `ready` after the fix).

- Version bumped to 0.2.1 for the next release draft: the tree now carries
  identity-cache persistence, the lease fast path, the dpkg directory fix,
  Vietnamese error translation in the UI, the update flow
  (check + apply), five-minute invites, and the release packaging script.

- `scripts/release.ps1` builds every supported target, packages the archives
  the updater consumes (`anyusb-vX.Y.Z-<os>-<arch>.zip` with the two binaries
  and the Windows installer script, `.tar.gz` on Linux, plus
  `checksums.txt`), and creates a draft GitHub release with `gh`; verified
  locally end to end with `-NoUpload` (all four archives + checksums built
  and the version injection confirmed inside the built binary).

- Pairing invite codes now stay valid for five minutes instead of two,
  because pairing two machines over Tailscale needs one elevated prompt on
  each side and the old window expired while the second machine waited for
  UAC. Attempt limits are unchanged (three tries per code).

- `anyusb update` now applies an update, not just checks it: it downloads the
  release's platform archive (`anyusb-vX.Y.Z-<os>-<arch>.zip` or `.tar.gz`)
  and `checksums.txt`, verifies the SHA-256, extracts the two binaries, and
  replaces the installed copies after stopping the service (Windows waits for
  `Stopped` with the proven retry loop and restarts via the service manager;
  Linux restarts `anyusbd` and `anyusb-usbipd` with systemctl). It refuses to
  run without elevation and without `--yes`, because applying restarts the
  local service. Unit tests cover the checksum, zip, tar.gz, and truncated
  download paths; the live apply run waits for the first GitHub release.

- `anyusb version` and `anyusb update --check`: both binaries now carry a
  build-time version (injected by `scripts/build.ps1` from
  `desktop/package.json`, the single source of truth; the agent logs it at
  startup), and the CLI can compare it against the latest GitHub release
  feed. The apply flow lands in a later change once a release exists.
  Verified live: `anyusb update --check` against GitHub returns a clean
  "no release published yet" verdict today.

- The local web UI translates the backend's English diagnostics into
  Vietnamese sentences at the four places an operator actually sees them
  (HTTP error notices, connection failure details, probe results, and the
  local read error); unmapped or machine codes still pass through, and the
  technical detail keeps its original text in the tech-details section.
  Verified in a real browser against a development instance: mapped strings
  render in Vietnamese, unmapped errors pass through, and the page has zero
  console errors.

- The Windows stable device ID now survives agent restarts with a failed
  first PnP read: the per-instance location cache persists to the agent
  state directory (`usbip-locations.json`) and reloads at startup. Observed
  live twice: right after a service start the location read returned empty
  and the device briefly carried a second identity.

- Moved the managed `usbip` lease grant off the host lock: the agent now
  validates against the reconcile loop's one-second inventory cache and lets
  the reconcile perform the export, so a lease request can no longer sit
  behind Windows PnP snapshots while a UI or CLI polls. A cache miss falls
  back to one authoritative synchronous snapshot with the full policy
  re-check. The esp path keeps the synchronous export dance because a flash
  job must own the serial port before it opens it. Found as multi-second
  lease timeouts during the Windows↔WSL2 cross-platform attach test.
- The Ubuntu data archive now contains every parent directory entry (the
  Electron payload lists files without theirs and the package's own paths
  needed them too), so `dpkg -i` no longer fails on a clean system;
  verified by a real install into a fresh Ubuntu 24.04 (WSL2) instance.
- Windows service logs persist with rotation (see 0.2.0 notes below for the
  first cut; this run verified the live log path end to end).

## 0.2.0 — 2026-12-26

- Fixed the Windows `-Upgrade` path of `scripts/install-windows.ps1`: the
  `sc.exe config` invocation lost the quoted service binary path under Windows
  PowerShell 5.1 argument passing, so a live upgrade failed to update the
  service. The script now changes the service path through the CIM
  `Win32_Service.Change` method. Found by the first live upgrade run on
  DESKTOP-1JEAMUN.
- Fixed a Windows device-identity flap found by the real-machine M1 run: when
  the transient PnP read of `DEVPKEY_Device_LocationPaths` returned nothing
  (observed right after a device disable/enable cycle), the adapter minted a
  second stable ID for the same physical port, so saved shares and connections
  failed with "device not found". The adapter now keeps the last reported
  location path per Windows instance ID, and a regression test locks the
  identity across empty reads.
- Completed the Windows M1 core loop end to end on real hardware and documented
  the remaining acceptance path: the current state audit
  ([audit](docs/audit-windows-m1.md)) and the milestone plan to
  "install the app and use the device" ([roadmap](docs/roadmap.md), serial/COM
  for PLC programming first, Android host later).
- Added the GitHub Actions workflow (Windows + Ubuntu test, four-target
  cross-build). The organization's Actions billing is currently exhausted, so
  CI is not a gate; local `go build/vet/test` remains the acceptance command.
- Real-machine Windows evidence lives in
  [docs/test-report/m1-windows-desktop.md](docs/test-report/m1-windows-desktop.md).
- Reviewed UI/UX, installation, and core reliability across host and client workflows:
  - Fixed `agent/mesh` lock contention (`hostMu` vs `mu` and per-connection `statsMu`) so live USB/IP relay traffic never stalls behind Windows PnP/PowerShell or Linux inventory/export calls.
  - Fixed zombie-tunnel reconnect deadlocks during NAT route flips by adding WebSocket ping keepalives, immediate tunnel-loss wakeup in `followLease`, and superseding stale same-owner tunnels in `acquireWithPolicy`.
  - Fixed `devicesFromDiscovery` preference (preferring Tailscale IPv4 over IPv6 and syncing peer names), added dynamic mDNS interface monitoring (`MaintainAdvertise`), suppressed healthy poll clutter in `CommandDiagnostics`, and waited for host serial port re-enumeration in `BeginESP`.
  - Fixed Windows `Doctor()` to verify `RUNNING` state rather than SCM registration alone, distinguished peer 401 revocations from local UI token expiry, added peer name/prefix resolution, flexible CLI flag ordering, and human-readable CLI tables/summaries.
  - Enhanced Windows/Linux installers (`-Upgrade`/`--upgrade`, `-Desktop`, Windows service auto-recovery, `apt-get -y`, `linux-modules-extra` fallback, UFW hint) and Desktop auto-retry/re-auth on service restarts.
  - Refined the Web/Desktop UI for simple two-sided setup and daily operation: automatic health/reboot alerts, quick-start 2-side guide, copyable local IP/Tailscale addresses, peer unpair & endpoint editing, holder peer names on shared USBs, copyable COM/tty ports, and collapsible technical telemetry.
- Replaced host-side Python/`esptool` subprocesses and `pyserial` monitor scripts
  with a pure-Go ESP ROM SLIP bootloader and serial engine (`agent/esp`),
  removing runtime Python dependencies from Linux and Windows installs while
  preserving ESP-IDF `flasher_args.json` manifest compatibility. Verified on
  Linux host `anmh1205` against a physical ESP32-S3 C28P (`303a:1001`) over
  Tailscale (`chip-id`, `verify`, `flash --baud 460800`, `monitor`, `reset`) and
  on Windows `COM11` forwarded via Managed USB/IP (`usbip-win2`); also tuned
  Windows `resetSequence` in `agent/esp/flasher.go` to prefer `usb-jtag` before
  `classic` for USB-capable targets, cutting `COM11` `chip-id` time from
  `47.08s` to `0.90s`. Local non-`usbip-win2` Windows hosts and non-ESP32-S3
  chips remain `UNVERIFIED`.
- Updated `scripts/systemd/anyusbd.service` to wait for `network-online.target`
  and `tailscaled.service` with `RestartSec=2` so Tailscale-bound agents do
  not fail on boot before interface IP assignment.
- Simplified CPace pairing invites and interactive TLS approval codes from 8
  digits to 4 digits, tightened invite start attempts to 3 tries per 2-minute
  window, and cleared exhausted invites on final proof failure.
- Fixed USB CDC classification so ACM control/data pairs remain serial while
  ECM, EEM, NCM and MBIM functions are treated as network devices. Unknown or
  unmatched CDC data interfaces are no longer guessed to be serial, and
  whole-device risk policy remains authoritative for composite devices.
- Added typed managed-connection failures, explicit controller phases,
  bounded exponential retry with jitter, relay byte/progress statistics and
  persisted force-release fences. The CLI and desktop UI now expose retry
  state, force release, and downloadable diagnostics.
- Added a bounded native-command runner, versioned state migration with
  corrupt-state preservation, and development-only mock USB/IP scenarios for
  deterministic CDC, composite, driver, busy, duplicate and network tests.
- Added readiness-aware CLI waits for managed connections. `connect --wait`
  and `wait --connection` can distinguish a native USB/IP attachment from an
  aggregate ready OS driver binding and return the final connection as JSON.
- Fixed Windows import discovery on current usbip-win2 drivers by recognizing
  the `usbip2_ude` root controller and batching PnP property reads. Physical
  ESP32-S3 validation now maps virtual port 1 to `COM11` without timing out.
- Update tunnel byte counters and last-progress timestamps while a relay is
  still open, rather than only when it disconnects.
- Use CDC Union/IAD membership on Linux and compatible-ID descriptors on
  Windows to classify CDC devices before drivers bind. Report actual network
  interfaces and count a CDC control/data pair as one OS binding.
- Back off on failed native imports and bound pending relay writes. Export
  timestamped retry events with sensitive inventory details removed.
- Exercise enumeration, independently addressed identical devices and failure
  recovery through isolated mock agents and the normal managed connection API.
- Fixed managed USB safety and readiness edge cases: hub blocking now remains
  authoritative for composite and previously saved shares, active leases
  re-check changed device profiles, connection metadata follows lease renewal,
  Linux waits for local device nodes, and Windows no longer treats a healthy
  zero problem code, an enumerator parent, or an ambiguous VID/PID fallback as
  a failed or ready application binding.
- Added general USB functions, client-local bindings and readiness reporting
  for Linux and Windows, including composite and non-serial devices. Added
  explicit ST-Link, J-Link and CMSIS-DAP native-tool probes, class-aware risk
  confirmation, hub rejection, USB-neutral CLI/UI guidance, schemas and the
  hardware-evidence plan. Physical probe compatibility remains `UNVERIFIED`
  until the recorded hardware matrix is run.
- Added a desktop UI and Windows and Ubuntu package builders. The desktop app
  discovers peers, approves pairing, and attaches shared USB devices using
  native USB/IP.
- Display the detected local COM or tty port for use in VS Code and other IDEs.
  Desktop installations run in USB forwarding mode.
- Remember requested USB attachments across service restarts and keep retrying
  until the remote machine and device return or the operator disconnects it.
- Map Windows COM ports through the exact usbip-win2 virtual hub port, including
  multiple imported devices with the same VID and PID.
- Upgrade the Windows desktop package in place while preserving pairing,
  sharing, and requested connection state.

- Kept active managed USB/IP imports through brief lease-renewal interruptions.
  A new import still requires a confirmed lease and current bus ID.
- Fixed intermittent Linux attach failures when `usbip port` cannot yet read
  the new VHCI import, and a Windows PowerShell PnP inventory error with a
  single device ID.
- Added the Windows service and usbipd-win and usbip-win2 adapters.
- Added TLS peer identity, code pairing, LAN discovery, managed USB/IP
  leases, tunnel authorization, and reconnection.
- Added host-side ESP jobs, firmware upload, live logs, and serial monitoring.
- Added the loopback UI, build script, and driver-aware installation scripts.

- Added the Linux USB/IP agent and CLI with sysfs inventory, share and unshare,
  remote listing, attach and detach, a local hotplug stream, and diagnostics.
- Added a Linux systemd unit and build instructions for the agent and CLI.
- Documented the proposed AnyUSB architecture and four M0 design decisions.
- Recorded host prerequisites, Windows release-package checks, the open hardware
  matrix, and a reproducible lab procedure for both USB/IP directions.
