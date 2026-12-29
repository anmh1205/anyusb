# AnyUSB · W01 · Discovery and preflight

On mock Windows and Linux inventories, choose the correct unit, diagnose a missing prerequisite and show what would change before sharing.

## A101 · Separate physical identity, interface and current address

WAVE: W01
SAU: G100
SUA: agent/platform/device.go agent/platform/device_test.go agent/platform/classifier.go tests/refactor/A101/**
HD: C1 C2 C3 C4 T1

Read [`agent/platform/device.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/device.go) · [`agent/platform/classifier.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/classifier.go).

Separate physical identity, interface and current address. Report ambiguous twins with enough topology for deliberate selection.

**Acceptance** · Swap two serial-less units. No automatic reassignment by port or VID/PID.

Use the existing entry point where owned. When shared wiring belongs to G101, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A102 · Return structured inventory errors, driver and function binding details

WAVE: W01
SAU: G100
SUA: agent/platform/windows/** tests/refactor/A102/**
HD: C1 C2 C3 C4 T1

Read [`agent/platform/windows/adapter_windows.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/windows/adapter_windows.go).

Return structured inventory errors, driver and function binding details. Include the native tool version and localized hints.

**Acceptance** · Simulate failed enumeration, driver pending and success with a new COM. Only the third is ready.

Use the existing entry point where owned. When shared wiring belongs to G101, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A103 · Explain kernel support, virtual controller, permissions, imported bus and tty mapping independently

WAVE: W01
SAU: G100
SUA: agent/platform/linux/** tests/refactor/A103/**
HD: C1 C2 C3 C4 T1

Read [`agent/platform/linux/doctor.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/linux/doctor.go) · [`agent/platform/linux/imports.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/linux/imports.go).

Explain kernel support, virtual controller, permissions, imported bus and tty mapping independently.

**Acceptance** · A stale imported device and an inaccessible tty lead to different remedies. A non-serial device does not wait for tty.

Use the existing entry point where owned. When shared wiring belongs to G101, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A104 · Report host and importer prerequisites separately with read-only checks and effect preview

WAVE: W01
SAU: G100
SUA: cli/preflight.go cli/preflight_test.go tests/refactor/A104/**
HD: C1 C2 C3 C4 T1

Read [`cli/preflight.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/cli/preflight.go) · [`docs/test-report/m0-lab.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/test-report/m0-lab.md).

Report host and importer prerequisites separately with read-only checks and effect preview. Distinguish WSL from native Linux.

**Acceptance** · Missing tool on one end yields one named next step. Denied installation leaves both machines unchanged.

Use the existing entry point where owned. When shared wiring belongs to G101, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A105 · Describe CDC, HID, debug and vendor functions as children of one transferable unit

WAVE: W01
SAU: G100
SUA: agent/platform/functions/** tests/refactor/A105/**
HD: C1 C2 C3 C4 T1

Read [`agent/platform/probe.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/probe.go) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md).

Describe CDC, HID, debug and vendor functions as children of one transferable unit. Show capability and risk individually.

**Acceptance** · A CMSIS-DAP plus CDC unit shows both interfaces and cannot grant two partial leases.

Use the existing entry point where owned. When shared wiring belongs to G101, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## G101 · Integrate discovery and preflight

WAVE: W01
SAU: A101 A102 A103 A104 A105
SUA: agent/cmd/anyusbd/** agent/core/** agent/mesh/api.go agent/mesh/node.go cli/main.go web/static/app.js web/static/index.html web/static/style.css docs/test-report/** docs/roadmap.md CHANGELOG.md README.md agent/platform/platform.go docs/refactor/evidence/W01/** tests/refactor/integration/W01/**
HD: C1 C2 C3 C4 T2

On mock Windows and Linux inventories, choose the correct unit, diagnose a missing prerequisite and show what would change before sharing.

Check every acceptance case above. Write the measured baseline or integration ledger in the assigned evidence directory. Compare the last accepted revision and this exact build with the same inputs. Use 05-build-test.md and 14-coverage.md. Preserve unsupported labels. Keep reports with the final commit outside the tree to avoid a self-referencing hash.
