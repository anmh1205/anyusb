# Audit hiện trạng anyusb — mục tiêu hoàn thiện M1 trên Windows

**Ngày:** 2026-12-26 · **Nguồn:** HEAD `ff0ae31` (main) · **Máy kiểm tra:** DESKTOP-1JEAMUN
(Windows 11 Pro 26200, i7-14700F) · **Công cụ:** Go 1.27.5 portable, git 2.56, gh 2.106.

Nguyên tắc: đây **không phải** một repo rác. Trước khi đọc, có thể tưởng tượng đây là
skeleton; thực tế sau khi đọc toàn bộ phần lõi, đây là một hệ thống USB/IP forwarding
hoàn chỉnh về mặt phần mềm, đã có bằng chứng chạy thật một phần, còn thiếu dần bằng
chứng Windows thật và các mốc sản phẩm phía sau. Audit dưới đây nêu rõ cái gì đã xong,
cái gì thật, cái gì chưa có bằng chứng, để định hình roadmap.

## 1. Kiến trúc hiện tại là gì

Kênh dữ liệu là **USB/IP toàn thiết bị (whole-device forwarding)**, không phải driver
riêng, không phải forwarding serial-only. Hai vai trò máy:

| Vai trò | Windows | Linux |
| --- | --- | --- |
| Host (máy cắm USB) | `usbipd-win` 5.3.0 — `usbipd bind/unbind` (agent/platform/windows/adapter_windows.go:349-387) | `usbip-host` / `usbipd` |
| Client (máy nhận) | `usbip-win2` 0.9.8.1 UDE — `usbip.exe list/attach/detach` (adapter_windows.go:393-428, 670-685) | `vhci_hcd` + `usbip` |

Các thành phần Go (`agent/`, `cli/`, `web/`, `desktop/`, `packaging/`, `scripts/`):

- **`anyusbd`** — agent chạy như Windows service / systemd (`agent/cmd/anyusbd/main.go:98-209`).
  Cùng một agent vừa host vừa client; `-usb-only` cho bản desktop, `-dev-scenario` cho
  mock lab (`main.go:54-91`, `agent/platform/mock/adapter.go:80-99`).
- **Control plane** — HTTPS TLS 1.3 giữa hai agent, ghép cặp CPace với mã 4 số, pin
  certificate theo fingerprint (`agent/mesh/node.go:297-318`, `agent/mesh/pair.go:123-164`).
  Endpoint `:47443`; mDNS + Tailscale discovery (`agent/mesh/discovery.go`).
- **Lease** — host cấp lease độc quyền có generation/fencing token, đóng/tái xuất khi
  thiết bị rút/cắm, force-release có fence 60 s ghi bền (`agent/mesh/lease.go:276-505, 439`).
- **Tunnel dữ liệu** — WebSocket binary chuyển tiếp thẳng luồng USB/IP: client mở
  listener loopback tạm, `usbip.exe attach --remote 127.0.0.1:<port>`, tunnel bơm bytes
  sang host agent, host agent bơm sang backend `usbipd` trên `127.0.0.1:3240`
  (`agent/mesh/tunnel.go:24-105`, `tunnel.go:465-498`). Không có USB/IP nào ra LAN.
- **Reconnect** — ý định kết nối ghi bền trong `state.json`
  (`agent/mesh/tunnel.go:293-362`), khôi phục khi agent khởi động lại
  (`tunnel.go:341-350`), retry lũy thừa có jitter (`agent/mesh/retry.go:29-58`), phân
  loại lỗi có mã (`retry.go:101-140`), gia hạn lease 1 s/lần, không tạo import mới khi
  gia hạn chưa xác nhận (tránh treo thiết bị) (`tunnel.go:569-594`); host-side reconcile
  mỗi 1 s tái xuất khi thiết bị trở lại (`agent/mesh/lease.go:548-713`).
- **Inventory & binding** — Windows PnP đọc theo lô bằng 1 script PowerShell
  (`adapter_windows.go:97-237`), ánh xạ COM theo virtual port của usbip-win2 để hai
  thiết bị trùng VID/PID vẫn ra cổng COM riêng (`adapter_windows.go:453-509`), trạng
  thái sẵn sàng driver phân loại rõ: `ready / enumerating / driver_missing / error`
  (`adapter_windows.go:511-535`).
- **ESP engine** — bootloader ROM SLIP + serial thuần Go tích hợp sẵn trong `anyusbd`
  (`agent/esp/*`), flash/verify/monitor host-local, không cần Python/esptool. Chỉ chạy
  trên máy host, không liên quan use case PLC/COM forwarding.
- **UI web** — nhúng trong nhị phân, loopback + token 64 hex trong URL hash, CSP chặt
  (`web/web.go:16-63`), tiếng Việt (`web/static/index.html`, `web/static/app.js`).
  **Desktop** — Electron mỏng chỉ load dashboard URL từ desktop pipe, origin-lock
  (`desktop/main.cjs:16-89`).
- **CLI** — mọi lệnh qua agent socket để dùng chung lease/behavior
  (`cli/main.go`, `cli/managed.go`), có bảng dễ đọc, `--wait`, `force-release`,
  `diagnostics`.
- **Cài Windows** — script cài đặt tải driver thượng nguồn, kiểm SHA-256 +
  Authenticode trước khi chạy (`scripts/install-windows.ps1:70-91`), tạo service có
  tự phục hồi lỗi (`:143`), tắt rule mặc định của usbipd và mở rule peer 47443 có scope
  (`:97-108`).

Không tìm thấy TODO/FIXME/stub trong code sản phẩm (`grep -riE "TODO|FIXME|stub"` chỉ
ra tham số `no-reset-stub` của ESP và nhãn `UNVERIFIED` trong docs).

## 2. Cái gì build/run được trên Windows (bằng chứng ngày 2026-12-26)

Trên máy DESKTOP-1JEAMUN:

- `go build ./...` — PASS (Go 1.27.5, bản 1.24.0 trong go.mod vẫn hợp lệ).
- `go vet ./...` — PASS.
- `go test ./...` — PASS toàn bộ 10 package (agent/esp, agent/mesh 21 s, agent/platform,
  agent/platform/linux, agent/platform/mock, agent/platform/windows, cli, web).
- `scripts/build.ps1` — PASS 4 mục tiêu: windows-amd64, windows-arm64, linux-amd64,
  linux-arm64 (dist/).

Bằng chứng đã có sẵn trong repo (ngày 2026-11, xem docs/test-report/):

- Linux↔Linux ảo với mạng phá hoại thật (netem): attach lần đầu 6,7–18,5 s; mất gói
  3 s không đứt import; mất mạng 12 s → `lost` → tự tái attach; mất mạng 40 s vẫn giữ
  intent `reconnecting` và tự khôi phục không cần bấm lại
  (docs/test-report/desktop-usb-forwarding.md:14-35).
- Windows PnP mapping hai thiết bị trùng VID/PID `303a:1001` ra `COM8`/`COM11` đúng
  virtual port 3/4 (desktop-usb-forwarding.md:49-51).
- ESP32-S3 thật: flash/verify qua Windows `COM11` forward bằng Managed USB/IP
  (docs/test-report/esp32-c28p-builtin-go-2026-11-26.md; `chip-id` giảm 47 s → 0,9 s).
- Desktop Electron live run: share → ghép cặp → connect → thấy `COM7` → disconnect
  (desktop-usb-forwarding.md:54-57).
- Bản cài 0.1.2 build ra và giải nén kiểm tra xong (desktop-usb-forwarding.md:59-75).

## 3. Cái gì còn thiếu / chưa có bằng chứng

1. **Không có CI nào** (`ls .github` → không tồn tại). Org Actions đang đỏ billing →
   không gate theo CI, nhưng file workflow phải có sẵn.
2. **Windows thật trên máy sạch chưa có bằng chứng**: cài privileged sạch, COM thật của
   thiết bị serial, VS Code/Arduino flash qua COM — vẫn `UNVERIFIED`
   (desktop-usb-forwarding.md:82-88; desktop.md:63-66).
3. **Các lớp thiết bị khác** (HID, storage, debug probe ST-Link/J-Link/CMSIS-DAP,
   CDC-NCM) chỉ có fixture phần mềm, ma trận phần cứng `UNVERIFIED`
   (docs/general-usb-support.md:461-466).
4. **Chưa cắt phiên bản 0.2.0** dù changelog "Unreleased" đã dày: `desktop/package.json:4`
   và `scripts/package-desktop.py:168` vẫn 0.1.2.
5. **Attach loopback cùng máy trên Windows** (usbipd nhận client 127.0.0.1) chưa từng
   được thử — sẽ kiểm trực tiếp trong M1 (WSL mirrored mode chứng tỏ usbipd-win chấp
   nhận kết nối loopback, nhưng cần bằng chứng của chính mình).
6. **Ổn định số COM sau khi reattach** với adapter không có serial (CH340…): driver
   UDE tạo lại PDO → Windows có thể cấp số COM mới. Code đã hiển thị COM hiện hành
   (`app.js:578-584`) nhưng chưa ghi nhận hành vi/độ ổn định bằng thiết bị thật — mục
   kiểm nhận M2 (cần cable USB-serial/PLC thật).
7. **Cài đặt cho người dùng cuối**: NSIS installer yêu cầu UAC + có thể yêu cầu khởi
   động lại; trải nghiệm sạch-100% cần kiểm trên máy sạch (roadmap M2).

## 4. Khoảng cách tới product goal

Product goal (memory của chủ): "người dùng cuối chỉ cần cài app và dùng thiết bị bình
thường". Hiện trạng so với goal:

- **Đã đạt (phần mềm)**: cài installer → service + 2 driver tự cài, UI tự chạy, ghép
  cặp 4 số, chia sẻ/nhận, tự reconnect, báo lỗi rõ, doctor/diagnostics.
- **Thiếu bằng chứng**: Windows thật (mục 3.2, 3.5), serial/PLC thật (3.6), các lớp
  thiết bị khác (3.3), cài sạch (3.7).
- **Chưa làm hẳn**: Android host (chỉ là mục tiêu dài hạn trong docs/architecture.md:174-177),
  installer ký số, auto-update.

Kết luận M1 (theo brief): hoàn thiện phần lõi end-to-end trên Windows = cài thật +
chạy thật thiết bị thật trên máy này + CI + cắt bản 0.2.0 + hoàn thiện tài liệu; những
gì không làm được vì thiếu thiết bị → định nghĩa kịch bản kiểm nhận rõ trong roadmap.
