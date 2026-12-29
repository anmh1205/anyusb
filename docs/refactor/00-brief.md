# AnyUSB · Product brief

## First complete journey

Select one of two identical USB serial adapters, share the whole device from one approved lab machine, locate the correct port on the importer, verify a non-writing serial session and return ownership after a disconnect.

## Preserve

168/169 blobs matched. Native USB/IP transfers a whole device under one lease. COM or tty is an importer observation. Host-side ESP operations and a scoped service tunnel have different owners and proof.

Review [`AGENTS.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/AGENTS.md) · [`docs/architecture.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/architecture.md) · [`docs/adr`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/adr) · [`docs/audit-windows-m1.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/audit-windows-m1.md) · [`docs/roadmap.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/roadmap.md) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md) before work. Existing repository rules apply. Compare prior work before committing to a replacement. Change one working slice at a time.

## Decision boundary

Go 1.24+. Race checks require cgo and a suitable compiler. Follow M0 and relevant ADRs. Record separate native Windows and Linux results. Explicit approval is required before driver installation, firewall or network changes. Use local fixtures and approved lab devices only. No active PLC operation or unattended reattach. Keep UNVERIFIED for missing hardware.

## Measure

Measure time to correct device, attach-to-function delay, recovery time, duplicate owners, dropped serial bytes, unexpected resets and local recovery by device and host/import pair. Report numerator, denominator, fixture version and conditions for each comparison. Use local evidence only. Do not invent a target from a single run.

## First observable increment

On mock Windows and Linux inventories, choose the correct unit, diagnose a missing prerequisite and show what would change before sharing. Review the [open risks](11-audit.md) at G100. The sequence prioritizes inconsistent or irreversible outcomes before additional convenience. A demonstration must use the same public action, check and failure path as a second, independently prepared input.
