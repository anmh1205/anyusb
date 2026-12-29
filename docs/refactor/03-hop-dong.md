# AnyUSB · Proposed contracts

Reconciling a conflict with a shipped format requires a recorded decision before integration. Preserve old readers and fail visibly on unsupported versions.

## C1 · Identity

Represent a physical unit, observation time, host, topology, interface list and current importer separately. VID/PID and port alone are insufficient. An ambiguous replacement pauses recovery. One composite unit has one lease.

## C2 · Lifecycle

Observe → request → approve → export → import → bind → verify function → release → verify local recovery. Every change checks the lease generation. Unknown renewal, explicit denial and confirmed expiry require distinct transitions.

## C3 · Readiness

Keep transport, OS driver, expected interface and application readiness separate. A silent device needs a stated proof method. No generic probing that writes a PLC, toggles reset lines or captures private keystrokes.

## C4 · Authority

Respect peer permissions and actual operator approval. Service access never grants USB access. Conceal private network identifiers in exported reports. No automatic elevation, host configuration or device writes.
