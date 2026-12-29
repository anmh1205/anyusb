# AnyUSB · W03 · Useful device profiles

Show the same readiness distinctions through CLI and API on serial, HID, debug and composite fixtures. Rehearse a failed host-side flash without writing hardware.

## A301 · Map unit to active COM or tty and application lock

WAVE: W03
SAU: G102
SUA: agent/profiles/serial/** tests/refactor/A301/**
HD: C1 C2 C3 C4 T1

Read [`agent/platform/windows`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/windows) · [`agent/platform/linux`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/linux).

Map unit to active COM or tty and application lock. Provide a non-writing port check, reconnect instructions and port change notice.

**Acceptance** · COM changes while an old handle persists. Name the new port and require the user to reopen the client.

Use the existing entry point where owned. When shared wiring belongs to G103, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A302 · Warn about exclusive input loss, required fallback and driver conflicts

WAVE: W03
SAU: G102
SUA: agent/profiles/hid/** tests/refactor/A302/**
HD: C1 C2 C3 C4 T1

Read [`agent/platform/classifier.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/classifier.go) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md).

Warn about exclusive input loss, required fallback and driver conflicts. Limit checks to device metadata.

**Acceptance** · A sole input device and a composite HID have different warnings. No key events are recorded.

Use the existing entry point where owned. When shared wiring belongs to G103, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A303 · Separate native probe, vendor driver, approved debug service and target readiness for ST-Link, J-Link and CMSIS-DAP candidates

WAVE: W03
SAU: G102
SUA: agent/profiles/debug/** tests/refactor/A303/**
HD: C1 C2 C3 C4 T1

Read [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md) · [`agent/platform/probe.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/probe.go).

Separate native probe, vendor driver, approved debug service and target readiness for ST-Link, J-Link and CMSIS-DAP candidates.

**Acceptance** · A driver-only success never confirms a target. Service-only mode cannot be reported as full USB.

Use the existing entry point where owned. When shared wiring belongs to G103, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A304 · Split manifest validation, target match, segment plan, progress, verification and post-boot checks

WAVE: W03
SAU: G102
SUA: agent/esp/flasher.go agent/esp/manifest.go agent/esp/targets.go tests/refactor/A304/**
HD: C1 C2 C3 C4 T1

Read [`agent/esp/flasher.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/esp/flasher.go) · [`agent/esp/manifest.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/esp/manifest.go).

Split manifest validation, target match, segment plan, progress, verification and post-boot checks. Mark uncertain writes and require inspection.

**Acceptance** · Reject overlap and chip mismatch before write. Drop the simulated link mid-segment. No automatic replay.

Use the existing entry point where owned. When shared wiring belongs to G103, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A305 · Separate observation from ownership

WAVE: W03
SAU: G102
SUA: agent/esp/monitor.go agent/esp/serial_windows.go agent/mesh/tap.go tests/refactor/A305/**
HD: C1 C2 C3 C4 T1

Read [`agent/esp/monitor.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/esp/monitor.go) · [`agent/mesh/tap.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/tap.go).

Separate observation from ownership. Release idle readers, bound buffers and synchronize close with outstanding reads.

**Acceptance** · Reconnect two viewers, close during a read and detach the last viewer. No stuck handle or unexpected reset.

Use the existing entry point where owned. When shared wiring belongs to G103, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## G103 · Integrate useful device profiles

WAVE: W03
SAU: A301 A302 A303 A304 A305
SUA: agent/cmd/anyusbd/** agent/core/** agent/mesh/api.go agent/mesh/node.go cli/main.go web/static/app.js web/static/index.html web/static/style.css docs/test-report/** docs/roadmap.md CHANGELOG.md README.md agent/esp/service.go agent/mesh/lease.go docs/refactor/evidence/W03/** tests/refactor/integration/W03/**
HD: C1 C2 C3 C4 T2

Show the same readiness distinctions through CLI and API on serial, HID, debug and composite fixtures. Rehearse a failed host-side flash without writing hardware.

Check every acceptance case above. Write the measured baseline or integration ledger in the assigned evidence directory. Compare the last accepted revision and this exact build with the same inputs. Use 05-build-test.md and 14-coverage.md. Preserve unsupported labels. Keep reports with the final commit outside the tree to avoid a self-referencing hash.
