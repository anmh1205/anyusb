# M3 lab report — Ubuntu 24.04 (WSL2) clean-install package test

**2026-12-27 · AnyUSB 0.2.0 (post-#2 tree) · DESKTOP-1JEAMUN · WSL2 distro
`Ubuntu-24.04` created fresh for this test (kernel
`6.18.58.1-microsoft-standard-WSL2`, systemd enabled) · transcripts:
`anyusb-m3-round2-log.txt` (Windows host side), the distro's
`/var/log/anyusb-client.log` and this report's quoted outputs.**

## 1. Packaging bug found and fixed: `dpkg -i` failed on a clean system

The first `dpkg -i anyusb_0.2.0_amd64.deb` on the fresh distro failed:

```
dpkg: error processing archive /tmp/anyusb_0.2.0_amd64.deb (--install):
 unable to create '/opt/anyusb/desktop/locales/en-GB.pak.dpkg-new'
 (while processing 'opt/anyusb/desktop/locales/en-GB.pak'): No such file or directory
```

Root cause: `scripts/package-desktop.py` wrote file entries into `data.tar`
without their parent directory entries; the Electron payload lists files
without directories, and the package's own paths (`usr/bin`, `lib/systemd/…`,
`usr/share/…`) needed them as well. `dpkg-deb -x` (the earlier inspection
method) tolerates missing parents, which is why the 0.1.x inspection missed
it; `dpkg -i` does not. The packager now emits every parent directory entry
before the files. The rebuilt `.deb` installed cleanly:

```
Preparing to unpack /root/anyusb.deb ...
Unpacking anyusb (0.2.0) ...
Setting up anyusb (0.2.0) ...
AnyUSB: usbip tool not found for kernel 6.18.58.1-microsoft-standard-WSL2.
Created symlink /etc/systemd/system/multi-user.target.wants/anyusb-usbipd.service
Created symlink /etc/systemd/system/multi-user.target.wants/anyusbd.service
```

The postinst behaved exactly as designed on a machine without matching USB/IP
userspace: it warned (did not fail) and enabled both services.

## 2. Services and doctor under systemd

- `anyusbd.service`: **active (running)** immediately after enable, clean
  startup, `-usb-only` args from the packaged unit.
- `anyusb-usbipd.service` (stock usbipd backend): failed with exit 2 —
  honest, because the WSL2 kernel's userspace tools do not match
  (`usbipd not found for kernel …`), and a WSL2 instance has no USB host
  controller to export from anyway.
- `anyusb doctor` after mapping the distro's `linux-tools-6.8.0-163` binaries
  onto `/usr/local/bin` (the kernel-version wrapper refuses to run on the
  Microsoft kernel; see operational note below): usbip OK, usbipd OK,
  `usbip-host` OK, `vhci-hcd` OK — **the WSL2 6.18 kernel ships both USB/IP
  modules**, only the userspace wrapper mismatched.

## 3. Cross-platform attach with real hardware — Windows host → Linux client

With the DESKTOP-1JEAMUN Windows service as USB host (sharing the onboard ITE
HID `048d:5702`) and the WSL2 agent as the managed client (paired over the WSL
gateway address `172.23.128.1:47443`, TLS pinned):

```
Connection a620c46e…: state=attached phase=ready readiness=ready
bindings=hid:/dev/hidraw0, usb:/dev/bus/usb/001/002[enumerated]
```

```
anyusb list --imports:
0  127.0.0.1  1-5  ready  hid:/dev/hidraw0, usb:/dev/bus/usb/001/002[enumerated]
   Integrated Technology Express, Inc. : RGB LED Controller (048d:5702)

dmesg:
  vhci_hcd vhci_hcd.0: devid(65541) speed(2) speed_str(full-speed)
  vhci_hcd vhci_hcd.0: Device attached
  usb 1-1: new full-speed USB device number 2 using vhci_hcd
  hid-generic 0003:048D:5702.0001: hiddev96,hidraw0: USB HID v1.12 Device
    [ITE Tech. Inc. ITE Device] on usb-vhci_hcd.0-1/input0
```

The Windows-side lease was granted (`M3R2-LEASED True` in the host
transcript) and the Linux side bound the real `hid-generic` driver and created
`/dev/hidraw0`. Disconnect restored both sides (imports empty, `/dev/hidraw0`
gone, peer revoked, usbipd unbound).

This is the project's first **Windows-host → Linux-client attach on real
hardware**, and it also validated the lease fast-path fix live: the same
connect that timed out repeatedly before the fix returned
`state=attached … readiness=ready` immediately after the fix.

## 4. Operational notes discovered

- **WSL2 loopback and mirrored networking**: inside the distro,
  `127.0.0.1:47443` hits the distro's own agent, not the Windows service;
  reach the Windows service through the WSL gateway address
  (`172.23.128.1` here). Pairing with self is rejected by design
  (`fingerprint == n.id`).
- **Kernel-matched usbip userspace**: Ubuntu's `linux-tools-common` wrapper
  refuses to run on the Microsoft kernel. Mapping the distro's
  `/usr/lib/linux-tools-<ver>/usbip(usbipd)` onto `/usr/local/bin` worked
  because the USB/IP userspace is kernel-protocol-compatible. A bare-metal
  Ubuntu M3 run (roadmap) will not need this.
- **`/run/anyusb` permissions**: the agent refuses a world-readable control
  directory (`must be a private directory (mode 0700)`) — systemd creates it
  correctly via `RuntimeDirectoryMode=0700`; manual lab setups must
  `chmod 700`.

## 5. What stays open for M3

- Bare-metal Ubuntu 24.04 clean-install (the WSL2 run covers the package and
  the agent, not a real USB host controller path on Linux, and WSL2 has no
  USB controller to export from).
- The Linux desktop app (Electron deb payload) itself — only the package
  integrity and agent services were exercised here; the Ubuntu
  application-menu launch through polkit remains `UNVERIFIED`
  (docs/test-report/desktop.md).
