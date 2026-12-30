# AnyUSB · W00 · Reproduce the baseline

Pin the build environment, initial symptom, evidence and the exit checks for the first slice. Review the branch ledger.

## U100 · Create an offline reproducible baseline runner and fixture manifest

WAVE: W00
SAU: -
SUA: tools/refactor/baseline/**
HD: C1 C2 C3 C4 T1

Read [`AGENTS.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/AGENTS.md) · [`docs/architecture.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/architecture.md) · [`docs/adr`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/adr) · [`docs/audit-windows-m1.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/audit-windows-m1.md) · [`docs/roadmap.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/roadmap.md) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md).

Create an offline reproducible baseline runner and fixture manifest. Pin revisions and tools, inventory the selected boundary, compare a successful and interrupted user journey. Keep unavailable lanes explicit.

**Acceptance** · A second run on a fresh writable copy of old gives the same factual result or an explained variance. Confirm that the first targeted regression can fail.

Use the existing entry point where owned. When shared wiring belongs to G100, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## G100 · Integrate reproduce the baseline

WAVE: W00
SAU: U100
SUA: docs/refactor/evidence/** agent/mesh/tunnel.go
HD: C1 C2 C3 C4 T2

A one-time owner-approved W00 maintenance exception (2026-12-30 20:43:55 ICT) permits only the existing followLease race fix in agent/mesh/tunnel.go. The full gate and all required race tests remain mandatory. No feature or another product path is authorized by this exception.

Pin the build environment, initial symptom, evidence and the exit checks for the first slice. Review the branch ledger.

Check every acceptance case above. Write the measured baseline or integration ledger in the assigned evidence directory. Compare the last accepted revision and this exact build with the same inputs. Use 05-build-test.md and 14-coverage.md. Preserve unsupported labels. Keep reports with the final commit outside the tree to avoid a self-referencing hash.
