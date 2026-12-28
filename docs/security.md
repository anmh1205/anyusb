# Security model

**Scope.** This page describes what AnyUSB protects, how, and what it does not
protect. It covers the managed mode on the current main branch: paired agents,
the TLS peer API, and the lease-authorized USB/IP tunnel. Stock USB/IP mode is
covered separately in [What AnyUSB does not protect](#5-what-anyusb-does-not-protect).

## 1. Summary

- **Managed mode:** the control plane and the USB/IP data plane between paired
  agents run inside TLS 1.3 with pinned Ed25519 identities. Pairing uses CPace
  with a 4-digit one-time code (5 minutes, 3 tries) or a desktop approval flow
  with a 4-digit comparison code. The USB/IP stream is relayed inside that
  authenticated channel: the client's native USB/IP client connects only to an
  ephemeral loopback listener, and the host forwards only to the loopback stock
  backend.
- **Local control:** an administrator/root-only named pipe or Unix socket; a
  loopback-only web UI with a 256-bit bearer token, Host/Origin checks and a
  strict CSP.
- **Not protected:** stock USB/IP on TCP 3240 (plaintext, unauthenticated), a
  paired peer is trusted for every shared device, local administrator/root
  compromise, local interactive users on desktop installs (the desktop pipe
  exposes the UI URL and token), device-level security (PIN, user presence),
  data at rest, network metadata, availability/DoS, and third-party
  drivers/installer supply chain.

## 2. Identities, pairing and trust

### 2.1 Agent identity

- On first start `mesh.New` creates `identity.pem` in the state directory
  (`agent/mesh/node.go:100`, `identity` at `agent/mesh/node.go:241-274`): an
  Ed25519 key pair and a self-signed X.509 certificate valid for 10 years with
  server and client auth extended key usage. The file is written atomically
  through a 0600 temporary file (`atomicWrite`, `agent/mesh/node.go:221-239`).
- The peer ID is the SHA-256 fingerprint of the DER certificate
  (`fingerprint`, `agent/mesh/node.go:276-279`), 64 hex characters.
- The state directory is created with mode 0700 (`agent/mesh/node.go:97`). On
  Windows the service state lives under `C:\ProgramData\AnyUSB`, whose
  directories are ACL-restricted to SYSTEM and Administrators
  (`scripts/install-windows.ps1:115-118`); on Linux the default state directory
  is `/var/lib/anyusb` and the agent runs as root
  (`agent/cmd/anyusbd/native_linux.go:17`, `23-30`).
- There is no CA or PKI: the certificate is self-signed and trusted only by
  pinned fingerprint after pairing. There is no certificate revocation list;
  revoking a peer removes it from the local peer store.

### 2.2 Pairing with a 4-digit code (CPace)

- An invite is minted only through the local API (`POST /v1/mesh/invite`,
  `agent/mesh/api.go:49`), i.e. the administrator/root control socket or an
  authorized UI token. The code is 4 digits from `crypto/rand` with a 5-minute
  TTL and 3 tries (`agent/mesh/pair.go:56-67`); minting a new invite clears
  pending sessions and flags `replaced_pending` (`agent/mesh/pair.go:63-65`).
- CPace (Ristretto255 via `filippo.io/cpace`) derives a shared key from the
  code and a context binding both agent IDs and the protocol label
  `anyusb-peer-pair-v1` (`agent/mesh/pair.go:69-71`, `96`, `147`).
  HMAC-SHA256 proofs bind the role (`server`/`client`) and session ID
  (`agent/mesh/pair.go:73-77`); both sides verify before persisting the peer
  (`agent/mesh/pair.go:113-125`, `157-163`). The session is consumed on success
  or exhaustion, and self-pairing is rejected (`agent/mesh/pair.go:80`,
  `144-146`).
- Online guessing: each invite allows 3 attempts; a wrong finish proof
  decrements the tries and clears pending sessions when exhausted
  (`agent/mesh/pair.go:113-118`). CPace prevents offline dictionary attacks
  from a recorded transcript, but the 4-digit code still has only 10,000
  possibilities; the 3-try/5-minute limits and local-only minting are the
  protection against online guessing.
- The pairing endpoints (`/v1/pair/*`) are reachable by any TLS client that
  presents a certificate (the pairing client sends its self-signed
  certificate; `agent/mesh/node.go:170` requests a client certificate and
  `agent/mesh/pair.go:80` rejects an empty peer ID), with no prior trust
  required (`agent/mesh/api.go:274-276` routes pair paths before the trust
  check). They require TLS and reject browser `Origin` headers
  (`agent/mesh/api.go:270-273`). Pairing request fields are bounded (name at
  most 128 bytes, share at most 256 bytes, `agent/mesh/pair.go:80`).

### 2.3 Desktop approval pairing

- The desktop flow adds an approval request alongside the code flow: the
  requester commits to a random nonce and both fingerprints
  (`approvalCommit`, `agent/mesh/approval.go:46-51`), the receiver generates its
  own nonce before the requester reveals its nonce
  (`agent/mesh/approval.go:71-116`), and both sides derive the same 4-digit
  comparison code (`approvalCode`, `agent/mesh/approval.go:53-59`). The user
  compares the displays and approves (`agent/mesh/approval.go:128-145`).
  Requests expire after 2 minutes, at most 24 are pending, and one peer can
  have only one pending request (`agent/mesh/approval.go:16-19`, `89-96`).
- The requester pins the receiver's fingerprint from discovery
  (`requestApproval`, `agent/mesh/approval.go:147-182`, uses
  `peerClient(fingerprint)`); the peer is persisted only after approval
  (`agent/mesh/approval.go:135-139`, `218`).
- Discovery (mDNS and Tailscale) supplies endpoint hints only. `discover`
  probes `/v1/pair/identity` over TLS and verifies that the certificate
  fingerprint matches the advertised peer ID before showing a result
  (`probePeer`, `agent/mesh/discovery.go:383-400`; `discover`,
  `agent/mesh/discovery.go:402-436`). mDNS advertises the `_anyusb._tcp` service
  with the agent ID and name on LAN interfaces
  (`agent/mesh/discovery.go:144-170`), so those hints are visible to the local
  network.

### 2.4 Transport and trust checks

- The peer listener requires TLS 1.3 minimum (`agent/mesh/node.go:170`); the
  client also requires TLS 1.3 (`agent/mesh/node.go:305-326`).
  `InsecureSkipVerify: true` is used only because verification happens in
  `VerifyConnection`: the peer certificate must exist, be within its validity
  window, and match the pinned fingerprint when an ID is known
  (`agent/mesh/node.go:309-319`). Pairing first pins the certificate fingerprint
  obtained from `/v1/pair/info` (`agent/mesh/pair.go:138-151`).
- The peer handler rejects non-TLS connections, browser `Origin` headers, and
  unpaired peers (`agent/mesh/api.go:269-287`): `peerID` reads the client
  certificate fingerprint (`agent/mesh/node.go:328-338`), `trusted` checks the
  peer store (`agent/mesh/api.go:290-295`), and an unpaired peer receives 401
  `unpaired peer`.
- Revocation (`DELETE /v1/mesh/peers/{peer}` → `revoke`,
  `agent/mesh/api.go:313-359`) removes the peer, its connection intents, pending
  approvals, idle leases, and cancels its connections. `watchTrust` checks trust
  every second and cancels active request contexts when a peer is revoked
  (`agent/mesh/api.go:297-311`), so open streams and tunnels end.
- The peer API surface (`agent/mesh/api.go:207-268`) exposes shared devices,
  events, doctor, tap (only when enabled), log tail, leases, tunnel, and ESP
  jobs/logs/monitor. Every route requires a paired peer certificate.

## 3. Lease and data plane

- **Exclusive lease per physical device:** `acquireWithPolicy`
  (`agent/mesh/lease.go:291-398`) checks peer trust, the force-release fence,
  existing lease ownership, the share record (VID/PID/serial descriptor match),
  and the risk policy (`validateManagedUSBPolicy`,
  `agent/mesh/lease.go:564-573`: hubs are blocked; storage, network, HID and
  audio/video require `confirm_risk`). The lease TTL is 30 seconds
  (`agent/mesh/lease.go:14`) and the client renews every second
  (`agent/mesh/tunnel.go:572-635`). Leases carry a generation/fencing token
  (`agent/mesh/lease.go:374-381`); force-release sets a 60-second fence
  (`agent/mesh/lease.go:15`, `586-620`).
- **Tunnel:** the client opens an ephemeral loopback listener on `127.0.0.1:0`
  (`agent/mesh/tunnel.go:444`), points the native `usbip.exe attach` at it, and
  bridges that TCP connection through a binary WebSocket to the host's
  `/v1/tunnel/{leaseID}` over the same pinned mTLS peer client
  (`agent/mesh/tunnel.go:503-535`, `agent/mesh/api.go:227`). The host's
  `serveTunnel` (`agent/mesh/tunnel.go:24-123`) accepts only when the lease
  matches the owner, mode `usbip`, is not closing, is online, is not expired,
  and has no active tunnel; it requires the `anyusb-usbip-v1` subprotocol, reads
  the 40-byte USB/IP import request, validates the opcode/version/status and
  that the busid equals the leased busid (`validImport`,
  `agent/mesh/tunnel.go:125-130`), then dials only the configured loopback
  backend (`agent/mesh/node.go:110-113` requires a loopback backend) and relays
  bytes. One tunnel per lease; the host closes it on lease close, revocation,
  expiry, or device loss.
- Managed mode therefore does not expose USB/IP on the LAN: the only network
  listener is the TLS peer API on TCP 47443. The client's native USB/IP client
  talks to loopback only.
- Raw/stock mode (`anyusb share` / `connect HOST BUSID` without `--managed`,
  `RawShare`, `agent/mesh/lease.go:178-201`) uses the stock USB/IP backend
  directly and is outside the managed tunnel; see section 5.

## 4. Local control plane and UI

- **Windows named pipe** `\\.\pipe\anyusb-control`: DACL
  `D:P(A;;GA;;;SY)(A;;GA;;;BA)` — SYSTEM and Administrators only
  (`agent/cmd/anyusbd/native_windows.go:28-41`); development mode adds the
  current user SID. A non-elevated CLI receives access denied and exits 4 with
  Vietnamese guidance (`cli/preflight.go:28-52`). The service runs as
  LocalSystem (`scripts/install-windows.ps1:144`).
- **Linux Unix socket** `/run/anyusb/control.sock` (or configured): the parent
  directory must be 0700 and root-owned (current user in development), the
  socket is chmod 0600, and stale-socket handling refuses non-socket files
  (`agent/cmd/anyusbd/socket_linux.go:14-86`). The agent requires root
  (`agent/cmd/anyusbd/native_linux.go:23-30`).
- **Core handler** requires `Host: anyusb` and an empty `Origin`
  (`agent/core/service.go:140-144`), bounds mutation bodies to 4 KiB
  (`agent/core/service.go:170-180`), serializes mutations
  (`agent/core/service.go:155-168`), and applies a 35-second call timeout
  (`agent/core/service.go:25`, `149-151`).
- **Web UI** listens only on `127.0.0.1` (`agent/cmd/anyusbd/main.go:153-166`),
  uses a random 256-bit bearer token in the URL fragment (`web/web.go:25-34`),
  compares it in constant time (`web/web.go:53`), checks Host and Origin
  (`web/web.go:41-44`), and sets
  `Content-Security-Policy: default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; connect-src 'self' ws://...`,
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and
  `Cache-Control: no-store` (`web/web.go:37-40`). WebSocket auth accepts the
  token query parameter only for upgrade requests (`web/web.go:50-52`). The
  token is stripped before forwarding to the core handler (`web/web.go:58-62`).
- **Desktop pipe** `\\.\pipe\anyusb-desktop` (only with `-desktop`): its DACL
  grants read (`GR`) to Interactive Users (`agent/cmd/anyusbd/native_windows.go:43-65`)
  and sends the authorized UI URL (including the token) to any local
  interactive user. **Tradeoff:** this is what lets a non-admin user open the
  dashboard without UAC; it also means any local interactive user on that
  machine can read the token and perform local UI operations (share/unshare,
  connect/disconnect, pair invite, revoke, tap toggle, ESP jobs) through the
  loopback UI. The admin-only control pipe is not exposed. On multi-user
  machines, restrict local users or avoid `-desktop`. This is a deliberate
  contrast with usbipd-win, which keeps bind/attach admin-only
  ([usbipd-win #1315](https://github.com/dorssel/usbipd-win/issues/1315)).
- The desktop Electron app loads the dashboard URL from the desktop pipe and
  restricts navigation to the dashboard origin (`desktop/main.cjs`).

## 5. What AnyUSB does not protect

### 5.1 Stock USB/IP on TCP 3240

- Standard USB/IP has no authentication or encryption. The usbipd-win
  maintainers confirm the protocol is "as is": once bound, any machine that can
  reach TCP 3240 can attach any bound device
  ([usbipd-win #887](https://github.com/dorssel/usbipd-win/issues/887));
  bind/unbind is admin-only
  ([usbipd-win #1315](https://github.com/dorssel/usbipd-win/issues/1315)).
- AnyUSB managed mode requires TCP 3240 to be reachable only on loopback and
  blocked from peers (see the TCP 3240 table in
  [architecture](architecture.md#tcp-3240-access-by-backend)). The Windows
  installer disables the default `usbipd` firewall rule and adds
  `AnyUSB-Peer` scoped to `LocalSubnet`, `100.64.0.0/10`, and
  `fd7a:115c:a1e0::/48` by default for desktop installs
  (`scripts/install-windows.ps1:31-33`, `97-108`). `anyusb doctor` checks
  `TCP 3240 peer isolation` on Windows
  (`agent/platform/windows/adapter_windows.go:778-792`) and the systemd unit's
  loopback IP restrictions on Linux (`agent/platform/linux/doctor.go:57-67`).
  If you re-enable the usbipd rule, use raw `share`/`connect HOST BUSID`, or
  open 3240 to peers, that traffic is plaintext and unauthenticated.
- The doctor check is a local heuristic; verify from another machine that 3240
  is unreachable.

### 5.2 Paired peers are trusted

- Pairing is all-or-nothing per peer: a paired peer can list shared devices,
  request a lease for any shared device (subject to risk confirmation for
  storage/network/HID/audio/video), run ESP jobs and the monitor on shared
  devices, read the doctor verdict and log tail (`remote health` /
  `remote log`), and watch the serial tap for devices where the owner enabled
  it (the tap is off by default per device, `agent/mesh/tap.go:182-215`).
  There is no per-device ACL per peer and no per-peer role. Revoke unused peers
  (`anyusb revoke PEER`).
- A paired peer can flash firmware to a shared ESP device and use a shared
  security key or dongle as if it were plugged in. Share only devices you
  trust the peer to use.

### 5.3 Local privilege and multi-user machines

- A local Administrator, SYSTEM, or root can control the service, read
  `identity.pem`, `state.json`, and logs, replace binaries or drivers, or attach
  a debugger. AnyUSB does not defend against a compromised admin/root account.
- On Windows desktop installs, the desktop pipe tradeoff in section 4 lets any
  local interactive user obtain the UI token and operate the dashboard. The
  control pipe remains admin-only.
- The web UI token is in the URL fragment; it is not sent in HTTP requests (the
  app sends it as `Authorization: Bearer`), and `Referrer-Policy: no-referrer`
  is set. However, local malware, browser extensions, or anyone who sees the
  URL printed by `anyusb ui` can use it while the agent runs. The token is
  regenerated on each agent start (`web.New`).

### 5.4 Physical device and application security

- AnyUSB forwards the whole USB device. Device-level protections (PIN,
  user-presence button, smartcard PIN, license dongle checks) remain the
  device's and middleware's responsibility; AnyUSB does not emulate or enforce
  user presence.
- Sharing a security key, smartcard reader, license dongle, or HID input device
  grants the paired peer full use of that device while leased. HID input can
  control the importing machine's keyboard and mouse; storage can be modified;
  network adapters can change connectivity. Risk confirmation is required for
  those classes (`agent/platform/device.go:59-74`), but it is a warning, not a
  sandbox.
- USB hubs are blocked as share targets (`ShareBlock`,
  `agent/platform/device.go:63-64`); host controllers and platform-critical
  devices are outside the lease boundary.

### 5.5 Data at rest and logs

- `identity.pem`, `state.json`, `metrics.json`, logs, and diagnostics are stored
  unencrypted on the host. Windows `ProgramData\AnyUSB` is ACL-restricted to
  SYSTEM and Administrators (`scripts/install-windows.ps1:115-118`); the Linux
  state directory is 0700 root (`agent/mesh/node.go:97`,
  `agent/cmd/anyusbd/native_linux.go:17`). Backups, diagnostic bundles, and logs
  can contain device names, serials, peer names/IDs, and command output; treat
  them as sensitive. `anyusb diagnostics` redacts connection failure messages
  (`agent/mesh/lease.go:119-123`) but includes doctor checks and recent native
  command diagnostics (`agent/core/service.go:117-135`).
- There is no tamper-evident audit log or remote log shipping; the service log
  rotates locally.

### 5.6 Network metadata and availability

- TLS 1.3 hides content and authenticates peers, but IP addresses, ports,
  timing, and traffic volume remain visible to the network path. mDNS
  advertises `_anyusb._tcp` with the agent ID and name on LAN interfaces
  (`agent/mesh/discovery.go:144-170`); UDP 5353 is opened to LocalSubnet by the
  desktop installer (`scripts/install-windows.ps1:129-133`). Tailscale is
  optional and adds its own layer.
- There is no rate limiting on the peer API beyond pairing attempts. A paired
  peer, or a network attacker able to reach TCP 47443, can consume CPU and
  memory (TLS handshakes, requests, uploads up to 128 MiB for ESP manifests,
  `agent/esp/manifest.go:20`). There is no protection against DoS or service
  restart.
- The peer listener binds all interfaces (`-peer-listen` defaults to `:47443`,
  `agent/cmd/anyusbd/main.go:40`); firewall scope is the operator's
  responsibility (the Windows installer default is LocalSubnet plus Tailscale
  ranges; AnyUSB does not configure a Linux firewall).

### 5.7 Supply chain and third-party components

- usbipd-win (GPL-3.0) and usbip-win2 (BSD-2-Clause) are third-party kernel
  drivers and services; AnyUSB does not audit their code. The Windows installer
  downloads pinned releases and verifies SHA-256 and Authenticode before
  running them (`scripts/install-windows.ps1:70-91`), but the AnyUSB installer
  itself is unsigned (`docs/desktop-packaging.md:8-9`) — verify the hash and
  source.
- The opt-in usbip-win2 reattach preset (`docs/usbip-win2-tuning.md`) changes
  third-party driver registry values only when explicitly applied; it is not a
  security control.
- ESP firmware images uploaded by a paired peer are not signature-verified by
  AnyUSB; they are written to the shared ESP device on the host.

### 5.8 Pairing human factors

- The 4-digit code and the 4-digit comparison code are short by design
  (usability). CPace, the 3-try/5-minute limits, and local-only minting protect
  the online exchange, but a user who approves a pairing request without
  comparing the displayed code, or who shares the code with the wrong person,
  grants trust. Revoke immediately if a pairing was not intended.

## 6. Operator checklist

- Keep TCP 3240 blocked from peers; verify from another machine
  (`Test-NetConnection <host> -Port 3240` should fail; `anyusb doctor` should
  show `TCP 3240 peer isolation` OK).
- Use Tailscale or a trusted LAN; scope `-PeerSources` narrowly; on Linux
  configure the host firewall for TCP 47443.
- Revoke peers you no longer use; review `anyusb peers`.
- On multi-user Windows machines, avoid `-desktop` or restrict local
  interactive users.
- Protect `C:\ProgramData\AnyUSB` / `/var/lib/anyusb` and diagnostic bundles;
  do not post them publicly without review.
- Compare the 4-digit code on both screens before approving; never approve an
  unexpected pairing request.
- Keep usbipd-win and usbip-win2 updated through the pinned installer; verify
  the AnyUSB installer hash.
- Share security keys, dongles, and ESP devices only with peers you trust to
  use or flash them.

## 7. References

- Code: `agent/mesh/node.go`, `pair.go`, `approval.go`, `api.go`, `tunnel.go`,
  `lease.go`, `tap.go`, `discovery.go`; `agent/core/service.go`; `web/web.go`;
  `agent/cmd/anyusbd/{main.go,native_windows.go,native_linux.go,socket_linux.go}`;
  `scripts/install-windows.ps1`;
  `agent/platform/{device.go,windows/adapter_windows.go,linux/doctor.go}`.
- ADRs: [control plane](adr/0002-control-plane.md),
  [managed USB/IP tunnel](adr/0005-managed-usbip-tunnel.md).
- [Architecture](architecture.md) (TCP 3240 access by backend),
  [anti-patterns](anti-patterns.md), [desktop packaging](desktop-packaging.md).
- External: [usbipd-win #887](https://github.com/dorssel/usbipd-win/issues/887)
  (protocol as-is), [usbipd-win #1315](https://github.com/dorssel/usbipd-win/issues/1315)
  (admin-only bind/unbind), [usbip-win2 #187](https://github.com/vadimgrn/usbip-win2/issues/187)
  (low-latency receive mode), [filippo.io/cpace](https://filippo.io/cpace).
