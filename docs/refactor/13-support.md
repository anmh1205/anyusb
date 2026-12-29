# Support playbook

These are scenarios to reproduce, not measured incident counts. Identify the failed step, check the named source, expose a reversible response, then verify the outcome below. When the evidence disagrees, keep the case unresolved and collect only the missing facts with consent.

## W01 · Discovery and preflight

**A101** · Separate physical identity, interface and current address. Report ambiguous twins with enough topology for deliberate selection.

Check [`agent/platform/device.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/device.go) · [`agent/platform/classifier.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/classifier.go). Swap two serial-less units. No automatic reassignment by port or VID/PID.

**A102** · Return structured inventory errors, driver and function binding details. Include the native tool version and localized hints.

Check [`agent/platform/windows/adapter_windows.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/windows/adapter_windows.go). Simulate failed enumeration, driver pending and success with a new COM. Only the third is ready.

**A103** · Explain kernel support, virtual controller, permissions, imported bus and tty mapping independently.

Check [`agent/platform/linux/doctor.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/linux/doctor.go) · [`agent/platform/linux/imports.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/linux/imports.go). A stale imported device and an inaccessible tty lead to different remedies. A non-serial device does not wait for tty.

**A104** · Report host and importer prerequisites separately with read-only checks and effect preview. Distinguish WSL from native Linux.

Check [`cli/preflight.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/cli/preflight.go) · [`docs/test-report/m0-lab.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/test-report/m0-lab.md). Missing tool on one end yields one named next step. Denied installation leaves both machines unchanged.

**A105** · Describe CDC, HID, debug and vendor functions as children of one transferable unit. Show capability and risk individually.

Check [`agent/platform/probe.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/probe.go) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md). A CMSIS-DAP plus CDC unit shows both interfaces and cannot grant two partial leases.

## W02 · Lease safety and recovery

**A201** · Separate uncertain renewal from confirmed loss. Use bounded recovery within valid ownership and stop at the lease fence.

Check [`agent/mesh/lease.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/lease.go). Drop one reply then confirm. A later expired generation cannot detach a new owner.

**A202** · Show scoped owner, reason, requested duration and explicit return request. Keep permission and lease decisions separate.

Check [`agent/mesh/approval.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/approval.go) · [`agent/mesh/pair.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/pair.go). Two claimants and a revoked peer produce a single valid owner. Denial has a readable reason.

**A203** · Reconcile local identity and last confirmed importer after sleep, reboot or re-enumeration. Require confirmation for changed descriptors.

Check [`agent/mesh/lease.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/lease.go) · [`agent/mesh/discovery.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/discovery.go). Replug the same unit and a lookalike. Recovery offers only a confirmed match, never repeats an operation.

**A204** · Record step timestamps and separate transport, function and client states. Mask identifiers in exported timelines.

Check [`agent/mesh/metrics.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/metrics.go) · [`agent/mesh/api.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/api.go). A slow driver eventually binds. An unavailable application remains unverified despite successful import.

**A205** · Reconcile detach, unexport, driver rebind and local availability as separate steps. Offer a bounded retry of the failed step.

Check [`agent/mesh/lease.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/lease.go) · [`agent/platform/usbip.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/usbip.go). Repeat release after importer disappearance. Do not unbind a new owner or claim recovery before a local check.

## W03 · Useful device profiles

**A301** · Map unit to active COM or tty and application lock. Provide a non-writing port check, reconnect instructions and port change notice.

Check [`agent/platform/windows`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/windows) · [`agent/platform/linux`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/linux). COM changes while an old handle persists. Name the new port and require the user to reopen the client.

**A302** · Warn about exclusive input loss, required fallback and driver conflicts. Limit checks to device metadata.

Check [`agent/platform/classifier.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/classifier.go) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md). A sole input device and a composite HID have different warnings. No key events are recorded.

**A303** · Separate native probe, vendor driver, approved debug service and target readiness for ST-Link, J-Link and CMSIS-DAP candidates.

Check [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md) · [`agent/platform/probe.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/probe.go). A driver-only success never confirms a target. Service-only mode cannot be reported as full USB.

**A304** · Split manifest validation, target match, segment plan, progress, verification and post-boot checks. Mark uncertain writes and require inspection.

Check [`agent/esp/flasher.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/esp/flasher.go) · [`agent/esp/manifest.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/esp/manifest.go). Reject overlap and chip mismatch before write. Drop the simulated link mid-segment. No automatic replay.

**A305** · Separate observation from ownership. Release idle readers, bound buffers and synchronize close with outstanding reads.

Check [`agent/esp/monitor.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/esp/monitor.go) · [`agent/mesh/tap.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/tap.go). Reconnect two viewers, close during a read and detach the last viewer. No stuck handle or unexpected reset.

## W04 · Support and delivery

**A401** · Present only valid modes with owner, effect, current readiness, safe stop and one recommended recovery action.

Check [`web/static/app.js`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/web/static/app.js). Pick serial-only and whole-device examples. Incompatible mode cannot silently fall through.

**A402** · Report startup phase, matched agent version, busy local endpoint and retry with a local diagnostic preview.

Check [`desktop/main.cjs`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/desktop/main.cjs) · [`desktop/startup.js`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/desktop/startup.js). Stop the daemon and start a mismatched one. Show a targeted recovery without spawning duplicates.

**A403** · Generate an opt-in case file with role, OS, versions, step timings, native error and actions already tried. Preview redactions.

Check [`cli/managed.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/cli/managed.go) · [`agent/mesh/metrics.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/metrics.go). Two distinct failures remain diagnosable. No keys, personal peer names, payload or full serial in export.

**A404** · Inventory shipped helpers per OS and architecture. Preserve user configuration and show migration or rollback on mismatch.

Check [`scripts/build.ps1`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/scripts/build.ps1) · [`scripts/release.ps1`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/scripts/release.ps1) · [`docs/desktop-packaging.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/desktop-packaging.md). Check both amd64 and arm64 package manifests. A missing advertised helper fails packaging.

**A405** · Create a versioned compatibility ledger with stock-tool control, reconnect trials, function result and hardware evidence link.

Check [`docs/test-report/m0-lab.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/test-report/m0-lab.md) · [`docs/test-report/general-usb-lab.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/test-report/general-usb-lab.md). Simulated, upstream candidate and physical results stay separate. An old driver row cannot promote another OS.
