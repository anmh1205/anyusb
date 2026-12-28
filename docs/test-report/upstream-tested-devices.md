# Upstream tested devices — candidate list for AnyUSB

**Status: upstream evidence only, not AnyUSB evidence.** This page copies the
device lists published by the two upstream USB/IP projects so the AnyUSB lab
can pick candidates without inventing a hardware list. Every row remains
`UNVERIFIED` for AnyUSB until an AnyUSB run passes the workload in
[general-usb-support.md](../general-usb-support.md); a check mark below means
only that the upstream project reported the device working with its own
backend. Do not upgrade an AnyUSB matrix row from this page.

Sources retrieved 2026-12-28:

- usbipd-win wiki `Tested-Devices.md`, commit `a4eec20` (2026-10-05), 28 rows:
  25 `:heavy_check_mark:`, 2 `:heavy_exclamation_mark:`, 1 `❌`.
- usbip-win2 wiki `Home.md` "Known working devices": 8 categories, 19 entries
  (including one generic flash-drive entry).

## 1. usbipd-win wiki tested devices (28 rows)

| VID:PID | Device | USB | Upstream | Upstream note | AnyUSB candidate class | Suggested AnyUSB workload | AnyUSB status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `0403:6001` | Argolis Smartreader (FTDI) | 1.1 | ✓ | | serial (FTDI) | M2 serial open + binary exchange | `UNVERIFIED` |
| `0483:374b` | STMicroelectronics ST-LINK/V2.1 | 1.1 / 2.0 | ✓ | | debug-probe / stlink | M3 CubeProgrammer/OpenOCD enumerate, target connect/halt/resume, VCP separately | `UNVERIFIED` |
| `050d:0012` | Belkin F8T012 Bluetooth Adapter | 2.0 | ✓ | | network / Bluetooth | M4 experimental network: link, traffic, detach/recovery | `UNVERIFIED` |
| `0529:0620` | SafeNet Aladdin Token | 2.0 | ✓ | | security / smartcard | M4 middleware operation, unplug/replug, exclusivity | `UNVERIFIED` |
| `058f:6361` | Transcend TS-RDP8K (Alcor Micro card reader) | 2.0 | ✓ | | storage | M4 hash, controlled write/fsync/unmount, reconnect, fsck | `UNVERIFIED` |
| `064F:2AF9` | WIBU CmStick Dongle | 3.0 | ✓ | [discussion #1282](https://github.com/dorssel/usbipd-win/discussions/1282) | security / license dongle | M4 license middleware operation + replug | `UNVERIFIED` |
| `0718:0081` | Imation Flash Drive | 2.0 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `0781:5530` | SanDisk Cruzer | 1.1 / 2.0 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `0781:5581` | SanDisk Ultra | 3.0 | ⚠ | [#659](https://github.com/dorssel/usbipd-win/issues/659) works in debug mode | storage | M4 with USB2-port caveat | `UNVERIFIED` |
| `0781:5583` | SanDisk Ultra Fit | 3.1 | ❌ | [#167](https://github.com/dorssel/usbipd-win/issues/167) may work with a USB2 port | storage | M4 negative/port-caveat case | `UNVERIFIED` |
| `0781:5588` | SanDisk Corp. USB Extreme Pro | 3.0 / 3.1 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `0781:5591` | SanDisk Ultra Flair | 3.0 | ⚠ | [#659](https://github.com/dorssel/usbipd-win/issues/659), [#167](https://github.com/dorssel/usbipd-win/issues/167) USB2 port | storage | M4 with USB2-port caveat | `UNVERIFIED` |
| `090c:1000` | Samsung Flash Drive FIT | 3.0 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `0951:1666` | Kingston DataTraveler 100 | 3.0 / 3.1 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `0c45:6366` | Microdia USB Camera | 2.0 | ✓ | | video | M4 experimental video: sustained capture, loss/latency/recovery | `UNVERIFIED` |
| `1050:0407` | Yubikey 5 | 2.0 | ✓ | | security / HID | M4 FIDO2/PIV operation + HID low-latency check | `UNVERIFIED` |
| `10c4:ea60` | Silicon Labs CP210x UART Bridge | 1.1 | ✓ | WSL driver in kernel 5.10.102.1 | serial | M2 serial/PLC: open, binary exchange, replug, COM stability | `UNVERIFIED` |
| `14cd:1212` | CanaKit MicroSD Card Reader | 1.1 / 2.0 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `1845:0104` | Unknown Brand Flash Drive | 2.0 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `1915:7777` | Nordic Semiconductor ASA Crazyradio PA USB Dongle | 1.1 | ✓ | | vendor-specific | M4 vendor-specific enumeration + native tool operation | `UNVERIFIED` |
| `1b1c:1a04` | Corsair Survivor 3.0 | 3.0 | ✓ | | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| `1bcf:28a6` | DELL XPS Integrated Webcam | 2.0 | ✓ | | video | M4 experimental video workload | `UNVERIFIED` |
| `20a0:42b2` | Nitrokey 3 | | ✓ | | security | M4 security-key operation + replug | `UNVERIFIED` |
| `2207:0006` | Rockchip RV1126 | 2.0 | ✓ | ADB mode: [#807](https://github.com/dorssel/usbipd-win/issues/807) | vendor-specific / ADB | M4 vendor-specific / ADB workload | `UNVERIFIED` |
| `2357:0138` | TP-Link USB WiFi Adapter AC1300 | 3.0 | ✓ | [#1285](https://github.com/dorssel/usbipd-win/issues/1285) | network | M4 experimental network: link, traffic, recovery | `UNVERIFIED` |
| `2e04:c025` | HMD Global Nokia 9 PureView | 2.0 | ✓ | | vendor-specific / phone | M4 MTP/ADB workload | `UNVERIFIED` |
| `2e8a:0005` | Pimoroni pico lipo MicroPython Board in FS mode | 1.1 / 2.0 | ✓ | | serial (CDC) | M2 serial open + binary exchange | `UNVERIFIED` |
| `f055:9800` | MicroPython Pyboard Virtual Comm Port in FS Mode | 1.1 / 2.0 | ✓ | | serial (CDC) | M2 serial open + binary exchange | `UNVERIFIED` |

## 2. usbip-win2 wiki known-working devices (8 categories, 19 entries)

| Category | Device | AnyUSB candidate class | Suggested AnyUSB workload | AnyUSB status |
| --- | --- | --- | --- | --- |
| Audio devices | Meizu Lifeme HA02 HiFi Audio Headphones Amplifier Pro | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Audio devices | UGREEN External Stereo Sound Adapter (ALC4040) | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Audio devices | C-Media Electronics CM102S+ | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Audio devices | Apple EarPods USB-C (MTJY3ZM/A) | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Audio devices | Huawei CM33 | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Audio devices | Koss CS300 USB | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Audio devices | Microsoft LifeChat LX-6000 for Business | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Audio devices | Sennheiser ADAPT 160T USB-C II | audio | M4 experimental isochronous audio workload | `UNVERIFIED` |
| Cameras | AVerMedia Live Streamer CAM 513 - PW513 | video | M4 experimental video workload | `UNVERIFIED` |
| Cameras | Dell Alienware 17R3 built-in webcam | video | M4 experimental video workload | `UNVERIFIED` |
| Cameras | Hercules Deluxe Optical Glass | video | M4 experimental video workload | `UNVERIFIED` |
| Flash drives | USB 2.0/3.X flash drives (generic) | storage | M4 sacrificial-media workload | `UNVERIFIED` |
| Human Interface devices | 3Dconnexion SpaceMouse Enterprise | HID / input | M4 controlled HID workload + vendor-software conflict check | `UNVERIFIED` |
| Human Interface devices | Thrustmaster T150 Force Feedback | HID / input | M4 controlled HID workload + vendor-software conflict check | `UNVERIFIED` |
| Printers | Canon Pixma TS5151 | printer | M4 native driver install, representative job, cancel/replug | `UNVERIFIED` |
| Smartphones | Apple iPhone 7 | vendor-specific / phone | M4 MTP/ADB workload | `UNVERIFIED` |
| Smartphones | Apple iPhone 13 Pro (iOS 17.0.1) | vendor-specific / phone | M4 MTP/ADB workload | `UNVERIFIED` |
| Virtual Reality | Vive Ultimate Tracker | HID / vendor-specific | M4 vendor tool operation + replug | `UNVERIFIED` |
| Miscellaneous devices | Brother Industries Card Reader Writer (`04f9:2100`) | storage / printer | M4 card-reader workload | `UNVERIFIED` |

## 3. Suggested shortlist for the AnyUSB matrix

Pick rows that match the current milestone and the hardware available:

- **M2 serial/PLC first:** `10c4:ea60` CP210x UART Bridge, `2e8a:0005`
  Pimoroni Pico (MicroPython FS mode), `f055:9800` MicroPython Pyboard,
  `0403:6001` Argolis Smartreader (FTDI).
- **M3 debug probe:** `0483:374b` ST-LINK/V2.1 (debug + VCP separately).
- **M4 security keys/dongles:** `1050:0407` Yubikey 5, `20a0:42b2` Nitrokey 3,
  `064f:2af9` WIBU CmStick, `0529:0620` SafeNet Aladdin Token.
- **M4 HID/input:** 3Dconnexion SpaceMouse Enterprise, Thrustmaster T150
  (check the vendor-software conflict warning from `anyusb doctor` /
  `anyusb probe --connection ID hid`).
- **M4 experimental video/network:** `0c45:6366` Microdia USB Camera,
  `1bcf:28a6` DELL XPS Integrated Webcam, `2357:0138` TP-Link USB WiFi
  AC1300, `050d:0012` Belkin F8T012 Bluetooth.
- **Negative/port-caveat cases:** `0781:5581` SanDisk Ultra,
  `0781:5591` SanDisk Ultra Flair, `0781:5583` SanDisk Ultra Fit (upstream
  reports USB3/port issues; useful to test the USB2-port guidance).
- **Vendor-specific/radio:** `1915:7777` Crazyradio PA, `2207:0006` Rockchip
  RV1126 (ADB), `2e04:c025` Nokia 9 PureView.

## 4. How to turn a candidate into an AnyUSB row

1. Record the exact make/model, hardware revision, VID/PID, firmware and the
   host/client OS, kernel/build, architecture and USB topology.
2. Record the host/export and client/import backend versions, the client
   driver/service and native application version, and the AnyUSB commit/build.
3. Run the workload from [general-usb-support.md](../general-usb-support.md)
   (M2 serial/PLC, M3 debug probe, M4 storage/HID/security/audio/video) with
   the required replug/reset cycles and raw logs under `docs/test-report/`.
4. Update the matrix in [general-usb-support.md](../general-usb-support.md)
   with `VERIFIED`/`SUPPORTED` only after the AnyUSB run passes; otherwise keep
   `UNVERIFIED` and record the failure. Upstream results never upgrade a row.
5. For HID devices, run `anyusb doctor` and `anyusb probe --connection ID hid`
   first and record any vendor-software conflict warning.

## 5. Sources

- [usbipd-win wiki: Tested-Devices](https://github.com/dorssel/usbipd-win/wiki/Tested-Devices)
  (commit `a4eec20`, 2026-10-05; issues #659, #167, #807, #1285; discussion #1282)
- [usbip-win2 wiki: Home](https://github.com/vadimgrn/usbip-win2/wiki/Home)
  ("Known working devices", retrieved 2026-12-28)
- [General USB support plan](../general-usb-support.md) — status vocabulary and
  test matrix template.
