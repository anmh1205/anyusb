# usbip-win2 tuning: reattach preset and low-latency receive mode

AnyUSB's Windows client uses the third-party [usbip-win2](https://github.com/vadimgrn/usbip-win2)
driver (`usbip2_ude`) and CLI (`usbip.exe`). Two upstream behaviors matter for
long-running connections and HID devices. The registry change below is
**opt-in** and is never applied automatically.

## 1. Automatic reattach: the driver gives up after about two hours

The usbip-win2 wiki
[How automatic reattachment works](https://github.com/vadimgrn/usbip-win2/wiki/How-automatic-reattachment-works)
documents the defaults:

| Value | Default | Meaning |
| --- | --- | --- |
| `ReattachFirstDelay` | 30 s | first retry delay; each next delay is ×1.5 |
| `ReattachMaxDelay` | 480 s | delay stops growing at this value |
| `ReattachMaxAttempts` | 20 | stop retrying after this many attempts; `0` disables reattach |

With those defaults the driver makes 20 attempts over 7,194 s (1 h 59 min 54 s)
and then stops trying. The v0.9.8.1 driver source confirms the mechanism:
`drivers/ude/vhci.cpp` (`init_constants`) reads the three `REG_DWORD` values
from `HKLM\SYSTEM\CurrentControlSet\Services\usbip2_ude\Parameters`, clamps
delays to 1 s–1 h, swaps them if the first delay exceeds the max delay, and
clamps `ReattachMaxAttempts` to the number of attempts that fit in the 72-hour
total-delay ceiling. `drivers/ude/persistent.cpp` applies the backoff. After an
established connection drops, the driver starts its own reattach loop
(`device::async_detach_and_delete(device, true)` → `start_attach_attempts`);
the first wait after a disconnect is fixed at 30 s (`DELAY = 30` in
`start_attach_attempts`), then retries use `ReattachFirstDelay` and grow ×1.5
up to `ReattachMaxDelay`. `usbip.exe attach --once` only suppresses background
attempts when the initial attach fails.

[Longcable](https://github.com/Sapd/longcable/blob/main/scripts/setup-windows.ps1)
works around the two-hour limit by setting `ReattachMaxAttempts=1000` and
`ReattachFirstDelay=5` in the same key.

### Opt-in preset in AnyUSB

`scripts/usbip-win2-preset.ps1` manages the same two values:

```powershell
# Read-only: show the current values and whether the preset is applied.
.\scripts\usbip-win2-preset.ps1 -Action status

# Opt-in: requires an elevated PowerShell. Saves the previous values first.
.\scripts\usbip-win2-preset.ps1 -Action apply

# Restore the saved values (or remove the two values if no backup exists).
.\scripts\usbip-win2-preset.ps1 -Action revert
```

- `apply` writes `ReattachFirstDelay=5` and `ReattachMaxAttempts=1000` under
  `HKLM\SYSTEM\CurrentControlSet\Services\usbip2_ude\Parameters` and stores the
  previous values in `C:\ProgramData\AnyUSB\usbip-win2-preset-backup.json`.
  `ReattachMaxDelay` is left at the upstream default (480 s).
- With a 5 s first delay and a 480 s max delay, the driver clamps 1000 attempts
  to 549 attempts over 258,856 s (about 71.9 hours) because of the 72-hour
  total-delay ceiling. After a disconnect the first wait is still the driver's
  fixed 30 s; subsequent retries start at 5 s and grow ×1.5 to 480 s.
- A driver reload or Windows reboot is required for the driver to read the new
  values.
- The manual installer exposes the same opt-in as a switch (default off):

  ```powershell
  .\scripts\install-windows.ps1 -BuildDirectory .\dist\windows-amd64 -UsbipWin2ReattachPreset
  ```

  The desktop installer does not pass this switch and never changes the
  registry on its own.
- `anyusb doctor` includes an optional informational check,
  `usbip-win2 reattach preset`, showing the current values and whether the
  preset is active.

**Warning:** this changes the behavior of a third-party kernel driver. It is
opt-in, backed up, and reversible; test it on your machine and revert if you
see unexpected reattach behavior.

## 2. Low-latency receive mode for HID

`usbip.exe attach --receive-mode=low-latency` selects WSK event callbacks
instead of the upstream default `zero-copy` receive path. In
[usbip-win2 issue #187](https://github.com/vadimgrn/usbip-win2/issues/187)
(EOVERFLOW on interrupt IN endpoints), the maintainer's recommendation is
"Use low-latency receive mode for this device"; Longcable also passes
`--receive-mode=low-latency` on attach.

AnyUSB passes `--receive-mode=low-latency` when the leased device has the
`hid` profile (an HID class interface, such as a mouse, keyboard, consumer
control or HID smartcard reader). Other devices keep the upstream default
`zero-copy`. This is a per-attach CLI option, not a registry change, and it
does not modify the machine.

- Requires usbip-win2 0.9.8.1 (the version pinned by
  `scripts/install-windows.ps1`); `usbip.exe attach --help` lists
  `--receive-mode TEXT:{zero-copy,low-latency} [zero-copy]`.
- Code: `agent/platform/platform.go` (`AttachOptions`,
  `AttachOptionsAdapter`), `agent/platform/windows/adapter_windows.go`
  (`AttachWithOptions`, `attachArgs`), `agent/mesh/tunnel.go`
  (`attachOptionsFor`, `attachImport`).

## 3. What AnyUSB does not change

- No automatic registry edits, driver reinstalls, or changes to
  `ReattachMaxDelay`.
- Stock USB/IP mode (`anyusb share` / `connect HOST BUSID`) is unaffected.
- AnyUSB's managed reconnect logic (`docs/adr/0004-reconnect.md`) still owns
  the lease and tunnel; the driver reattach settings extend the driver's own
  background attempts while the peer or network is unavailable.

## Sources

- usbip-win2 wiki: `How-automatic-reattachment-works.md` (retrieved 2026-12-28)
- usbip-win2 v0.9.8.1 source: `drivers/ude/vhci.cpp`,
  `drivers/ude/persistent.cpp`, `drivers/ude/usbip2_ude.inf`,
  `drivers/ude/device_ioctl.cpp`, `userspace/usbip/usbip.cpp`
- usbip-win2 issue #187 (comments, including the maintainer recommendation)
- Longcable `scripts/setup-windows.ps1` (registry values and
  `--receive-mode=low-latency`)
- Local check on DESKTOP-1JEAMUN: `usbip.exe attach --help` (0.9.8.1) lists
  `--receive-mode TEXT:{zero-copy,low-latency} [zero-copy]`; `reg query
  HKLM\SYSTEM\CurrentControlSet\Services\usbip2_ude\Parameters` shows the
  defaults `ReattachFirstDelay=30`, `ReattachMaxAttempts=20`,
  `ReattachMaxDelay=480`.
