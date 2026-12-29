# AnyUSB · W02 · Lease safety and recovery

Inject a lost renewal response, explicit expiry, daemon restart and simultaneous requests. Check one owner and full return of the device.

## A201 · Separate uncertain renewal from confirmed loss

WAVE: W02
SAU: G101
SUA: agent/mesh/lease.go agent/mesh/retry.go agent/mesh/retry_test.go tests/refactor/A201/**
HD: C1 C2 C3 C4 T1

Read [`agent/mesh/lease.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/lease.go).

Separate uncertain renewal from confirmed loss. Use bounded recovery within valid ownership and stop at the lease fence.

**Acceptance** · Drop one reply then confirm. A later expired generation cannot detach a new owner.

Use the existing entry point where owned. When shared wiring belongs to G102, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A202 · Show scoped owner, reason, requested duration and explicit return request

WAVE: W02
SAU: G101
SUA: agent/mesh/approval.go agent/mesh/pair.go agent/mesh/approval_test.go tests/refactor/A202/**
HD: C1 C2 C3 C4 T1

Read [`agent/mesh/approval.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/approval.go) · [`agent/mesh/pair.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/pair.go).

Show scoped owner, reason, requested duration and explicit return request. Keep permission and lease decisions separate.

**Acceptance** · Two claimants and a revoked peer produce a single valid owner. Denial has a readable reason.

Use the existing entry point where owned. When shared wiring belongs to G102, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A203 · Reconcile local identity and last confirmed importer after sleep, reboot or re-enumeration

WAVE: W02
SAU: G101
SUA: agent/mesh/recovery/** tests/refactor/A203/**
HD: C1 C2 C3 C4 T1

Read [`agent/mesh/lease.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/lease.go) · [`agent/mesh/discovery.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/discovery.go).

Reconcile local identity and last confirmed importer after sleep, reboot or re-enumeration. Require confirmation for changed descriptors.

**Acceptance** · Replug the same unit and a lookalike. Recovery offers only a confirmed match, never repeats an operation.

Use the existing entry point where owned. When shared wiring belongs to G102, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A204 · Record step timestamps and separate transport, function and client states

WAVE: W02
SAU: G101
SUA: agent/mesh/metrics.go agent/mesh/metrics_test.go tests/refactor/A204/**
HD: C1 C2 C3 C4 T1

Read [`agent/mesh/metrics.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/metrics.go) · [`agent/mesh/api.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/api.go).

Record step timestamps and separate transport, function and client states. Mask identifiers in exported timelines.

**Acceptance** · A slow driver eventually binds. An unavailable application remains unverified despite successful import.

Use the existing entry point where owned. When shared wiring belongs to G102, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## A205 · Reconcile detach, unexport, driver rebind and local availability as separate steps

WAVE: W02
SAU: G101
SUA: agent/mesh/returnpath/** tests/refactor/A205/**
HD: C1 C2 C3 C4 T1

Read [`agent/mesh/lease.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/mesh/lease.go) · [`agent/platform/usbip.go`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/agent/platform/usbip.go).

Reconcile detach, unexport, driver rebind and local availability as separate steps. Offer a bounded retry of the failed step.

**Acceptance** · Repeat release after importer disappearance. Do not unbind a new owner or claim recovery before a local check.

Use the existing entry point where owned. When shared wiring belongs to G102, name the exact caller, data and failure transition in NEXT. Add a regression in the owned tree with one changed input beyond the cited example. Record expected vs actual and protect the old path until the replacement passes.

## G102 · Integrate lease safety and recovery

WAVE: W02
SAU: A201 A202 A203 A204 A205
SUA: agent/cmd/anyusbd/** agent/core/** agent/mesh/api.go agent/mesh/node.go cli/main.go web/static/app.js web/static/index.html web/static/style.css docs/test-report/** docs/roadmap.md CHANGELOG.md README.md agent/mesh/state_test.go docs/refactor/evidence/W02/** tests/refactor/integration/W02/**
HD: C1 C2 C3 C4 T2

Inject a lost renewal response, explicit expiry, daemon restart and simultaneous requests. Check one owner and full return of the device.

Check every acceptance case above. Write the measured baseline or integration ledger in the assigned evidence directory. Compare the last accepted revision and this exact build with the same inputs. Use 05-build-test.md and 14-coverage.md. Preserve unsupported labels. Keep reports with the final commit outside the tree to avoid a self-referencing hash.
