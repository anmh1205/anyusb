# AnyUSB · W04 · Support and delivery

Install into a clean disposable profile, compare CLI and desktop, export a redacted support case and verify the original host remains usable after exit.

## A401 · Present only valid modes with owner, effect, current readiness, safe stop and one recommended recovery action

WAVE: W04
SAU: G103
SUA: web/static/device/** tests/refactor/A401/**
HD: C1 C2 C3 C4 T1

Read [`web/static/app.js`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/web/static/app.js).

Present only valid modes with owner, effect, current readiness, safe stop and one recommended recovery action.

**Acceptance** · Pick serial-only and whole-device examples. Incompatible mode cannot silently fall through.

Use the existing entry point where owned. When shared wiring belongs to G699, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A402 · Report startup phase, matched agent version, busy local endpoint and retry with a local diagnostic preview

WAVE: W04
SAU: G103
SUA: desktop/** tests/refactor/A402/**
HD: C1 C2 C3 C4 T1

Read [`desktop/main.cjs`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/desktop/main.cjs) · [`desktop/startup.js`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/desktop/startup.js).

Report startup phase, matched agent version, busy local endpoint and retry with a local diagnostic preview.

**Acceptance** · Stop the daemon and start a mismatched one. Show a targeted recovery without spawning duplicates.

Use the existing entry point where owned. When shared wiring belongs to G699, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A403 · Generate an opt-in case file with role, OS, versions, step timings, native error and actions already tried

WAVE: W04
SAU: G103
SUA: cli/support/** tests/refactor/A403/**
HD: C1 C2 C3 C4 T1

Read [`cli/managed.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/cli/managed.go) · [`agent/mesh/metrics.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/metrics.go).

Generate an opt-in case file with role, OS, versions, step timings, native error and actions already tried. Preview redactions.

**Acceptance** · Two distinct failures remain diagnosable. No keys, personal peer names, payload or full serial in export.

Use the existing entry point where owned. When shared wiring belongs to G699, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A404 · Inventory shipped helpers per OS and architecture

WAVE: W04
SAU: G103
SUA: packaging/** tests/refactor/A404/**
HD: C1 C2 C3 C4 T1

Read [`scripts/build.ps1`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/scripts/build.ps1) · [`scripts/release.ps1`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/scripts/release.ps1) · [`docs/desktop-packaging.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/desktop-packaging.md).

Inventory shipped helpers per OS and architecture. Preserve user configuration and show migration or rollback on mismatch.

**Acceptance** · Check both amd64 and arm64 package manifests. A missing advertised helper fails packaging.

Use the existing entry point where owned. When shared wiring belongs to G699, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A405 · Create a versioned compatibility ledger with stock-tool control, reconnect trials, function result and hardware evidence link

WAVE: W04
SAU: G103
SUA: scripts/lab/** tests/refactor/A405/**
HD: C1 C2 C3 C4 T1

Read [`docs/test-report/m0-lab.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/test-report/m0-lab.md) · [`docs/test-report/general-usb-lab.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/test-report/general-usb-lab.md).

Create a versioned compatibility ledger with stock-tool control, reconnect trials, function result and hardware evidence link.

**Acceptance** · Simulated, upstream candidate and physical results stay separate. An old driver row cannot promote another OS.

Use the existing entry point where owned. When shared wiring belongs to G699, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## G699 · Integrate support and delivery

WAVE: W04
SAU: A401 A402 A403 A404 A405
SUA: agent/cmd/anyusbd/** agent/core/** agent/mesh/api.go agent/mesh/node.go cli/main.go web/static/app.js web/static/index.html web/static/style.css docs/test-report/** docs/roadmap.md CHANGELOG.md README.md scripts/** docs/huong-dan-su-dung.md docs/refactor/evidence/W04/** tests/refactor/integration/W04/**
HD: C1 C2 C3 C4 T2

Install into a clean disposable profile, compare CLI and desktop, export a redacted support case and verify the original host remains usable after exit.

Check every acceptance case above. Write the measured baseline or integration ledger in the assigned evidence directory. Compare the last accepted revision and this exact build with the same inputs. Use 05-build-test.md and 14-coverage.md. Preserve unsupported labels. Keep reports with the final commit outside the tree to avoid a self-referencing hash.

Repeat the end-to-end journey. Select one of two identical USB serial adapters, share the whole device from one approved lab machine, locate the correct port on the importer, verify a non-writing serial session and return ownership after a disconnect. Review every open lane, compatibility, rollback and support claim. Produce a release recommendation with unresolved blockers. No release or merge.
