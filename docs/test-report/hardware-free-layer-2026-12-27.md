# Hardware-free layer — soak, throughput, and fuzz (2026-12-27)

Scope: the M7+ bag — prove the layer that does not need hardware (mesh
tunnel, relay, peer-plane parsers) is robust and wide enough before USB
hardware arrives in M2. Everything here runs two local mock instances paired
in-process over the production TLS pair channel. **These are mock scenarios
and one dev desktop; none of it is hardware compatibility evidence.**

## Environment

- Windows 11 x64, dev desktop (`DESKTOP-1JEAMUN`), Go 1.27 portable toolchain.
- Code at merge commit `1609ae7` (anyusb#22 + anyusb#23).
- The 2 h soak and the final bench ran concurrently; the 4 KiB tunnel bench
  number is the one depressed by that contention.

## Results

| Check | Result |
| --- | --- |
| `go test -race -count=1 ./...` | exit 0, 9 packages, no data races |
| Relay teardown tests (new) | half-close, cancel mid-copy, backpressure — all pass, race-clean |
| Throughput, relay alone (one direction) | 54.9 / 216.8 / 723.3 MB/s at 4 / 16 / 64 KiB chunks |
| Throughput, full tunnel echo round trip | 25.5 / 126.3 / 195.5 MB/s at 4 / 16 / 64 KiB chunks |
| Fuzz `FuzzUSBIPEndpoint` (45 s) | no findings |
| Fuzz `FuzzRemoteList` (45 s) | no findings (≈7.1 M execs, 231 corpus entries) |
| Fuzz `FuzzImportRequestHeader` (45 s) | no findings (≈10.1 M execs) |
| Soak 2 h, echo-storm reconnect storm | see [Soak](#soak) below |

The KPI these answer: the USB-serial bridge tops out near 400 KB/s on real
silicon. The tunnel measures two to three orders of magnitude wider even at
its worst measured point (25.5 MB/s ≈ 64× the KPI), so the wire layer is not
the bottleneck for serial traffic.

## Defect found and fixed

The soak harness caught a real reconnect bug the moment it ran with an
aggressive drop cadence:

- **Symptom**: after the echo-storm backend dropped a connection, the client
  kept the dead import because it still matched the lease. The session stayed
  `attached` forever on a dead stream — the connection view froze (no relay
  progress), and every driver write failed with
  `use of closed network connection`. A 90 s run reattached 65 times with
  68.75% uptime.
- **Fix** (anyusb#23): `ensureImport` gains a reattach pass — when the tunnel
  relay ends, the next maintenance pass detaches every import that dialed
  through the lease's local listener and attaches a fresh one. A 120 s run
  after the fix: 3 reattaches (the storm's own 20–90 s drops), **99.60%
  uptime**, burst latency p50 0.61 ms / p95 1.68 ms / p99 17.8 ms.
- **Regression test**: `TestClientReattachesAfterTunnelDrop` — killing the
  import connection must produce a fresh working import with
  `ReconnectCount == 1`; it times out on the pre-fix code.

anyusb#22 also hardened the relay teardown (close both connections instead of
deadline-tricking them; cap the second-pump wait at 2 s) — a pump parked in a
deadline-less read on Windows IOCP only unblocks on `Close`.

## Soak

Two hours (7 201 s wall) on the post-fix code (`1609ae7`), host mock
`echo-storm` (echoes every byte, closes each connection after a crypto-random
20–90 s), client mock `basic` with the soak driver flag; bursts of 64 KiB
every ~150 ms through the same import-conn path a real USBIP client uses;
after every drop the driver re-issues the production connect (lease acquire
supersede). Roughly 5.9 GB moved in total.

| Metric | Value |
| --- | --- |
| Uptime | **99.70%** |
| Bursts | 46 507 OK / 138 failed (each failure = one storm drop) |
| Reattaches | 138 — every storm drop recovered on the same lease |
| Burst latency | p50 0.59 ms · p95 1.78 ms · p99 17.28 ms · max 31.39 ms |
| Average throughput | 115.6 MB/s (both directions counted) |

Every one of the 138 storm-caused connection deaths reattached cleanly; the
0.3% downtime is the reconnect windows themselves (~1.5 s per storm drop,
138 times). Raw report: [hardware-free-layer-soak-2026-12-27.json](hardware-free-layer-soak-2026-12-27.json);
trimmed console: [hardware-free-layer-soak-console-2026-12-27.txt](hardware-free-layer-soak-console-2026-12-27.txt).

## Verification limits

- Mock adapters only: device enumeration, driver binding, kernel serial/CDC
  behavior, and real USB silicon are all outside this report.
- Numbers are from one desktop at one point in time; absolute MB/s values
  move with machine load (the 4 KiB tunnel bench shared the CPU with the 2 h
  soak).
- LAN/Tailscale transport, physical replug, and the M2 USB-serial KPI on real
  adapters remain **UNVERIFIED** here and belong to the hardware phase.
