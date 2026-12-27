# Roadmap hoàn thiện AnyUSB tới "cài app là dùng được"

**Định hướng (không thay đổi):** AnyUSB là nền tảng chia sẻ USB cho điện tử /
embedded / robotics — mouse, keyboard, PLC programming, COM port, chip/debugger,
module — kể cả thiết bị nhạy thời gian. Người dùng cuối **chỉ cần cài app và dùng
thiết bị bình thường**; công cụ cần thiết do app tự cài. Nền tảng: Windows, Linux,
Android không root (Android chỉ làm host). Các use case cốt lõi xếp trước theo giá
trị: **serial/COM ổn định (PLC programming) → HID → thiết bị khác**.

Kiến trúc giữ nguyên: forwarding USB/IP toàn thiết bị qua control plane đã ghép cặp
(xem [audit](audit-windows-m1.md)). Roadmap này là thứ tự mốc; mỗi mốc có tiêu chí
kiểm nhận bằng chứng thật, không có nhãn PASS từ fixture/mock.

## M1 — Windows dùng được thật (PR này)

Phạm vi: hoàn thiện phần lõi end-to-end **trên Windows** như brief M1; không Android,
không đụng driver-level nặng.

- Cài thật trên DESKTOP-1JEAMUN: usbipd-win 5.3.0 + usbip-win2 0.9.8.1 + service AnyUSB
  theo đúng `scripts/install-windows.ps1` (bằng chứng transcript).
- Kịch bản thật khi có thiết bị: share → connect → readiness → đọc/ghi dữ liệu →
  unplug/replug tự nối lại → disconnect (thiết bị nào cắm được: USB stick / ESP32 /
  USB-serial). Nếu không có thiết bị serial: ghi nhận rõ "chờ thiết bị" và chuyển
  kịch bản COM sang M2.
- CI workflow GitHub Actions (Windows + Ubuntu) — org billing đang đỏ, **không gate
  theo CI**, chỉ để sau này bật.
- Cắt phiên bản **0.2.0**: bump version, changelog phát hành, build installer Windows
  x64 + deb Ubuntu 24.04 trên máy này nếu đủ công cụ (Electron zip + NSIS), иначе ghi
  rõ bước còn thiếu.
- README/AGENTS/CHANGELOG chuẩn kỹ sư + roadmap này.

Tiêu chí Done M1: mọi lệnh cài/chạy có log thật trong `docs/test-report/`; PR lớn vào
main; merge theo chuẩn (test local pass + self-review diff + `--match-head-commit`).

## M2 — Serial/COM cho PLC programming (ưu tiên cao nhất sau M1)

Use case chính của chủ: lập trình PLC qua USB-serial trên máy không cắm cable trực
tiếp. Cần **hai máy Windows thật** (hoặc Windows host ↔ Linux client):

- Cắm adapter USB-serial thật (CH340 / CP210x / FTDI) → thiết bị cuối: PLC hoặc
  vi điều khiển.
- Kiểm nhận: flash/nạp phần mềm qua cổng COM forward; đo độ trễ và tỷ lệ lỗi
  truyền; thời gian reattach sau mất mạng/ngủ-thức; **số COM có đổi sau reattach
  không** (adapter không serial) — nếu đổi, quyết định UX: thông báo "COM đã đổi"
  trong UI + CLI; nếu cần, gợi ý quy tắc đặt tên cổng theo thiết bị.
- Ngủ/thức Windows: kết nối phải tự khôi phục sau resume, đo thời gian.
- Kịch bản "IDE đang mở cổng COM khi thiết bị reattach": cổng phải biến mất/xuất
  hiện sạch, không treo handle ở phía ứng dụng.

## M3 — Linux desktop sạch (Ubuntu 24.04)

- Cài deb trên máy Ubuntu sạch (QEMU hoặc máy thật), chạy qua toàn bộ luồng: ghép
  cặp, share, connect, serial.
- Bổ sung module `usbip` khớp kernel (đã có fallback `linux-modules-extra`) — kiểm
  thật.
- Ứng dụng menu + polkit (`desktop.md` còn `UNVERIFIED` mục này).

## M4 — HID + debug probe (ST-Link / J-Link / CMSIS-DAP)

- Điền ma trận `UNVERIFIED` trong `docs/general-usb-support.md:461-466` bằng thiết bị
  thật: mouse/keyboard (HID), probe + OpenOCD/pyOCD/CubeProgrammer.
- HID là thiết bị nhạy thời gian: đo input latency và độ ổn định keepalive.

## M5 — Android host (không root) — ghi rõ: làm sau M1

- Android chỉ làm host (máy cắm thiết bị). Client không chạy trên Android.
- Giai đoạn 1: chỉ control plane — Android gọi API peer đã có (`docs/api/openapi.json`)
  để chia sẻ thiết bị của nó cho máy tính (ESP flash qua built-in engine là trường
  hợp đầu).
- Giai đoạn 2 (nếu cần): forwarding USB/IP host qua adb/TCP từ thiết bị Android sang
  máy tính — thiết kế riêng, không đụng contract hiện có.
- Không hứa root, không client vhci trên Android.

## M6 — Phân phối

- Ký số installer Windows (hiện chưa ký — desktop-packaging.md:8-9) + in-app update.
- Tạo release GitHub kèm checksum.

## Ranh giới rõ ràng

- Không thu hẹp model/contract về một demo hay một board.
- Không dựng driver riêng ngoài hợp đồng adapter chung (`agent/platform/`).
- Driver-level nặng (UDE riêng, filter driver) — chỉ cân nhắc nếu M2/M4 chứng minh
  usbip-win2 không đủ; thời điểm đó ghi lý do và báo trước.

## Tiến độ 2026-12-27 (PR #4–#18)

Đã merge và có bằng chứng thật:

- **M1 bền vững hơn**: cache định vị thiết bị ghi ra đĩa và nạp lại lúc khởi động —
  ID thiết bị giữ nguyên qua 3 lượt restart dịch vụ (bb0c2267… bất đổi); `doctor`
  có check địa chỉ Tailscale (bẫy APIPA thật).
- **M4 phần UI**: UI dịch lỗi backend sang tiếng Việt tại 4 mặt hiển thị + status
  fallback; verify bằng Chrome thật trên instance thật và instance dev, 0 console
  error. Hướng dẫn người dùng cập nhật (mã mời 5 phút, `anyusb update`).
- **M6 phần phân phối** (chưa phát hành): `anyusb version`, `anyusb update
  --check` và `anyusb update --yes` (tải + SHA-256 + tự thay binary + restart
  dịch vụ, chờ elevation + `--yes`), `scripts/release.ps1` tạo 4 archive +
  `checksums.txt` + release nháp bằng `gh`, version 0.2.1 chờ draft. Lượt apply
  thật chờ release đầu tiên được publish.
- **Hardening dịch vụ**: log xoay vòng (đã chạy thật), failure recovery SCM,
  health loop ghi log khi trạng thái doctor đổi mỗi 5 phút.
- **Vận hành 2 máy**: runbook M2 có mục khắc phục 47443 (listener → firewall →
  APIPA Tailscale → `sc query anyusbd`), script host/client cho adapter
  USB-serial sẵn sàng chạy khi cắm thiết bị.

Nghiên cứu xong, quyết định KHÔNG làm bây giờ:

- **tsnet (Tailscale nhúng)**: PoC chạy được trên Windows không admin
  (headscale local + 2 node userspace WireGuard — enroll 0,32s, handshake
  0,51ms, throughput 29/60/79 MB/s ở 4/16/64 KiB — ~200 lần trên KPI USB-
  serial), nhưng **không nhúng bây giờ**: trùng lớp giá trị với tailscaled
  mà sản phẩm đã dùng như overlay tuỳ chọn; +31 MB binary và ~70–95 MB RAM
  mỗi node; thêm hệ identity thứ hai (enroll node) cạnh pair-TLS. Số liệu +
  điều kiện làm lại + thiết kế phác: [docs/tsnet.md](tsnet.md).

- **Relay 3 máy (A chia sẻ cho B qua C)**: đã khảo sát các giải pháp chuẩn
  (usbipd-win dùng SSH -R; relay chỉ thấy ciphertext kiểu ws_usb_linux;
  hub-and-spoke). Kết luận: **ghi roadmap, chưa xây** — (1) bài toán kết nối
  A↔B đã có lớp phủ chuẩn: Tailscale là overlay chính của sản phẩm (doctor
  check adapter, discovery dùng nó) và SSH -R là phương án tay của cộng đồng
  usbip khi không có Tailscale; (2) relay thật cần introducer trong luồng pair
  (mã mời kèm "đi qua C"), forwarding L4 giữ nguyên mTLS đầu-cuối-đầu, một
  role máy thứ ba + tài liệu + test ma trận — feature nhiều PR cho một
  trường hợp lớp overlay đã phủ; (3) chờ bằng chứng thực địa M2/M3: nếu có
  người dùng không có LAN chung lẫn Tailscale mới tính. Thiết kế phác khi
  cần làm: C chạy role "junction" — pair cả với A lẫn B, advertise endpoint
  A cho B qua pair channel, forward stream TCP/TLS không giải mã (identity
  E2E giữ nguyên), giới hạn bandwidth + timeout.

Còn chờ (không thể tự làm thêm):

- **M2 thật**: chủ bấm UAC combo trên SERVER (script nằm sẵn `C:/anmh1205/
  combo-anyusb.ps1`: install → doctor → pair → peers) rồi cắm adapter
  USB-serial; checklist mục 3 runbook chờ điền bằng chứng.
- **M3**: Ubuntu bare-metal/VM thật (polkit/menu còn UNVERIFIED ngoài WSL2).
- **M6**: publish release đầu (khi đó `anyusb update` chạy thật end-to-end) +
  ký số installer (cần chứng chỉ của chủ).
- Cold-boot auto-start verify ở dịp reboot tự nhiên.
