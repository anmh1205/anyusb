# Reference checks

Use these sources to design tests. They do not establish that this product supports the referenced behavior. Check the version used by the actual fixture.

- [docs.kernel.org](https://docs.kernel.org/usb/usbip_protocol.html) · Map export and import status to transport milestones. Verify driver and application separately.
- [learn.microsoft.com](https://learn.microsoft.com/en-us/windows/wsl/connect-usb) · Record WSL and Windows ownership transitions in a distinct lane.
- [github.com](https://github.com/dorssel/usbipd-win/wiki/WSL-support) · Pin tool version and attach prerequisites before comparing recovery.

## Internal evidence

[`AGENTS.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/AGENTS.md) · [`docs/architecture.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/architecture.md) · [`docs/adr`](https://github.com/anmh1205/anyusb/tree/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/adr) · [`docs/audit-windows-m1.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/audit-windows-m1.md) · [`docs/roadmap.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/roadmap.md) · [`docs/general-usb-support.md`](https://github.com/anmh1205/anyusb/blob/f53916ec6f98aa301d60d0b197fa4088065d3832/docs/general-usb-support.md)

The structure follows [UnLab planning material](https://github.com/anylabvn/unlab/tree/feat/plugin-core/docs/refactor). The architecture and test boundaries here belong to this repository.
