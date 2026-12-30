# W00 · Device inventory and importer readiness baseline

Measured on 2026-12-30, Debian 13 x86_64 cloud Linux, kernel 6.18.64, Go 1.26.0, Python 3.12.16, GCC 14.2.0. This is not a Windows or WSL result.

- Release reference: `f53916ec6f98aa301d60d0b197fa4088065d3832` (169 tracked paths, 28 Go test files).
- Planning base: `e062d889d2cb9823ad751777ce3a8a3f42793668`. There are no changes to agent, CLI, web or Go module files between the two pins. The prior branch ledger lists #33–49; none is imported by this baseline.
- Harness: `077a04d9ed459284a17dc903457f1d931fd00008`. U100 changes only the baseline harness; the G100 maintenance exception changes one product file and no dependencies. Fixture digest (SHA-256): `803d080d5a1b3fe73b62cb4537a9ea281170722ef4aeedcd6104c87fd3bdebf3`. Module contents verified by `go mod verify`.
- The scheduler validated 26 cards and five waves. All three scheduler self-tests passed. Those checks do not test AnyUSB.

## Selected observation boundary

Two serial devices expose equal VID, PID and serial but different bus locations and device IDs. Inventory rows alone do not prove the intended importer port is ready. The real CLI list handler and local API process both successful and interrupted observations; USB observations and HTTP transport are simulated. No daemon, driver or device operation is performed by this harness.

| Input/operation | Expected and observed |
|---|---|
| Cabinet pair; importer bound on second bus | Distinct inventory IDs; second bus `1-3`, readiness `ready`, port `ttyFIX1`. |
| Independently changed host topology, IDs and port | Second bus `2-7.2`; same assurance, port `ttyFIX9`. |
| Driver missing after successful binding | `driver_missing`; no serial port reported for either input. |
| Backend unavailable | CLI returns an error; no old ready row or partial output. |
| Inventory returns, only transport attachment known | `attached`; no fabricated driver/port readiness. |
| Negative control: assert an incorrect port | Both independent inputs failed specifically on port mismatch. |

Run `python3 tools/refactor/baseline/run.py PATH_TO_CHECKOUT` on two independent clean copies of the old revision, then the same command on the candidate. Both cases passed on both fresh old copies; earlier repetitions also passed on the planning and original U100 pins. Run with `--mutation-control` to assert exactly the two expected failures. Source copies remained clean. Protocol/build logs and the exact final gate revision belong in the external reports directory.

## Pre-existing lease race and scoped maintenance

The first local W00 stopped when the required race test reported a concurrent read of `le.ID` in the accept goroutine (tunnel.go:555) and replacement of `le` in the renewal loop (line 614). The same existing test reproduced the same race on the unmodified old revision; W00 was not completed, and no remote ref was moved. The owner approved a narrow baseline correction on 2026-12-30 20:43:55 ICT. The previous local bundle, state and evidence are retained, not rewritten. This independent recovery was opened normally from the still-current remote planning pin plus the exact authenticated metadata-only exception commit `5652343f1aa518ec9a12667ce80a8cce692a4b33`, and the writer fixture was rerun with two fresh copies.

G100 passes the initial lease ID by value at goroutine construction. This removes the concurrent read of the mutable renewed lease record; the listener is bound to its original lease ID, while the renewal, retry, rejection and cleanup logic remains otherwise unchanged. No lease authority, timer, or transport policy changed. The independently repeated pre-change control `go test -count=1 -race ./agent/mesh -run '^TestFollowLeaseKeepsImportThroughTemporaryRenewalFailure$'` failed with the race. On the edited tree, the same test with `-count=5` passed. Completion still requires all applicable checks against the exact final detached candidate, including both race packages; final results and immutable head are in the external G100 report.

## Limits and next boundary

A Go loopback TCP listener worked on this machine; creating a Unix listener returned `socket: operation not permitted`. The in-process result does not establish deployed CLI-to-daemon IPC. Linux and Windows USB sharing/import, WSL, opening any real COM/tty, RF/network recovery, dual-machine leases, throughput and timing, native driver/platform behavior, returned ownership, HID, debug probes, PLC and host jobs are UNVERIFIED. There was no installation, automatic reconnect, real traffic or USB write. The W01 gate must show explicit identity and preflight (including a missing driver) on separately labelled Linux/Windows inventories before sharing. Hardware/OS support and release claims require their own lab evidence.
