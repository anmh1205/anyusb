# Baseline review · 2026-12-30

[anmh1205/anyusb · f53916ec6f98aa301d60d0b197fa4088065d3832](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832). File counts indicate Git blob comparisons on the inspected snapshot. They do not indicate runtime coverage. Findings from inspection and executed checks are separated from the proposed remedies in [13](13-support.md). No user frequency is inferred.

1. 168/169 blobs matched. Native USB/IP transfers a whole device under one lease. COM or tty is an importer observation. Host-side ESP operations and a scoped service tunnel have different owners and proof.

2. agent/mesh/lease.go spans 901 lines. It distinguishes asynchronous attach from serial jobs. Compare renewal uncertainty with confirmed loss before changing teardown. Inspect #34.

3. agent/platform/windows/adapter_windows.go has 841 lines. A missing inventory entry, tool failure and missing vendor driver require different remedies. Compare #37, #38 and #42.

4. agent/esp/flasher.go has 1161 lines and web/static/app.js has 1021. Split target planning from effects and display lease state independently from device readiness.

5. 28 Go test files located. Existing reports under docs/test-report include physical and virtual cases. This review did not rerun Go, install drivers, attach hardware or measure latency.

## Primary files

[`AGENTS.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/AGENTS.md) · [`docs/architecture.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/architecture.md) · [`docs/adr`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/adr) · [`docs/audit-windows-m1.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/audit-windows-m1.md) · [`docs/roadmap.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/roadmap.md) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md)

[Detailed paths per behavior](02-cay-thu-muc.md) · [prior work](07-nhanh-cu-dang-doc.md)
