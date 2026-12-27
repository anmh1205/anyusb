# M2 lab plan — hai máy Windows thật + workload serial/PLC

**Mục tiêu:** chứng minh use case lõi của chủ — lập trình PLC qua cổng COM forward —
trên hai máy Windows thật: **SERVER** (máy cắm USB, vai trò host) và
**DESKTOP-1JEAMUN** (máy lập trình, vai trò client), nối bằng LAN hoặc Tailscale.
Kế hoạch này đi kèm [roadmap](../roadmap.md) M2.

## 0. Hiện trạng nền (đã có từ M1)

- DESKTOP-1JEAMUN: đã cài usbipd-win 5.3.0 + usbip-win2 0.9.8.1 + dịch vụ AnyUSB
  (log tại `C:\ProgramData\AnyUSB\logs\anyusbd.log`), Tailscale `100.107.227.13`.
- SERVER: Tailscale `100.83.47.41`, Windows; chưa cài AnyUSB.
- Cả hai đã ghép Tailscale, TCP 47443 phải tới được hai chiều (firewall rule
  `AnyUSB-Peer` của installer mặc định cho phép LocalSubnet + 100.64.0.0/10 +
  `fd7a:115c:a1e0::/48` — dải Tailscale).

## 1. Cài agent trên SERVER

Chạy trong PowerShell **elevated** trên SERVER (thư mục checkout anyusb mới nhất):

```powershell
git clone https://github.com/anmh1205/anyusb.git C:\anmh1205\anyusb   # hoặc dùng clone có sẵn, KHÔNG đụng E:\anmh1205\anyusb (đang dirty)
cd C:\anmh1205\anyusb
git checkout main
go build -trimpath -o dist\windows-amd64\anyusbd.exe ./agent/cmd/anyusbd
go build -trimpath -o dist\windows-amd64\anyusb.exe ./cli
.\scripts\install-windows.ps1 -BuildDirectory .\dist\windows-amd64 -DesktopInstaller
& "$env:ProgramFiles\AnyUSB\anyusb.exe" doctor          # kỳ vọng: all OK như DESKTOP
Get-Content "$env:ProgramData\AnyUSB\logs\anyusbd.log" -Tail 5
```

Go: cần Go ≥ 1.24 trên SERVER (nếu chưa có: tải `go1.27.5.windows-amd64.zip`,
giải nén `C:\anmh1205\go`, gọi bằng đường dẫn đầy đủ — không cần cài system).

Điểm kiểm: `sc query anyusbd` → RUNNING; `usbipd state` liệt kê thiết bị; tường lửa
chỉ mở 47443 (rule AnyUSB-Peer) và rule mặc định usbipd bị tắt.

## 2. Ghép cặp

Trên DESKTOP (UI hoặc CLI), bấm **Tạo mã mời 4 số**; trên SERVER:

```text
anyusb pair 100.107.227.13 <MÃ-4-SỐ>      # hoặc MagicDNS: desktop-1jeamun-1
anyusb peers                              # kỳ vọng: thấy DESKTOP-1JEAMUN
```

Điểm kiểm: `anyusb peers` hai bên đều thấy nhau; UI hiện "Trực tuyến · Tailscale".

## 3. Kịch bản serial/COM (thiết bị thật khi chủ cắm)

Chuẩn bị trước khi cắm (baseline trên cả hai máy):

```powershell
[System.IO.Ports.SerialPort]::GetPortNames()      # danh sách COM hiện có
Get-PnpDevice -PresentOnly -Class Ports           # hiện trạng Ports
```

Thứ tự chạy khi cắm USB-serial (CH340 / CP210x / FTDI) vào SERVER:

1. SERVER: `anyusb list --json` → ghi nhận thiết bị mới (VID/PID, busid, share_policy).
2. SERVER: `anyusb share --managed <DEVICE_ID>`.
3. DESKTOP: `anyusb connect --peer <PEER> <DEVICE_ID> --wait 60s` → kỳ vọng
   `state=attached readiness=ready` và **serial_ports** hiển thị COM mới.
4. DESKTOP: mở COM bằng công cụ thật — PowerShell:

   ```powershell
   $p = [System.IO.Ports.SerialPort]::new('COM<x>', 115200)
   $p.Open(); $p.WriteLine('*IDN?'); Start-Sleep -Milliseconds 300; $p.ReadExisting(); $p.Close()
   ```

   và bằng IDE thật: ESP-IDF/Arduino chọn đúng COM, nạp một sketch nhỏ.
5. **Reconnect**: rút cáp 10 giây, cắm lại (vẫn share) — đo bằng
   `anyusb wait --connection <ID> --for ready --timeout 120s`; ghi thời gian từ lúc
   cắm lại tới ready. Kỳ vọng tự nối lại, không cần lệnh mới.
6. **Ổn định COM**: so sánh số COM trước/sau reattach. Nếu đổi → ghi nhận và quyết
   UX báo "COM đã đổi" (roadmap M2 đã dự kiến mục này).
7. **PLC thật** (khi có): lặp lại bước 4 bằng phần mềm lập trình PLC của PLC đó
   (TIA Portal / CX-Programmer / …) ở chế độ upload/monitor — ghi nhận 1 run nạp
   chương trình thành công + thời gian.
8. Dọn: `anyusb disconnect --connection <ID>` + `anyusb unshare --managed <DEVICE_ID>`,
   kiểm tra adapter trở về Windows SERVER native (COM hiện lại trên SERVER).

## 4. Fallback khi chưa có thiết bị serial

Chưa có cable USB-serial: dùng mock `basic` (CDC ACM) đã có bằng chứng lifecycle
trên binary thật — **không tính là bằng chứng phần cứng**, chỉ là kiểm regression
hàng ngày. Bằng chứng PLC chờ chủ cắm adapter (mục 3 là checklist chờ điền).

## 5. Tiêu chí Done M2

- [ ] SERVER cài thật, doctor all OK, log file ghi nhận.
- [ ] Pair qua Tailscale thành công, UI hai bên "Trực tuyến".
- [ ] Serial adapter: share → connect → COM xuất hiện → mở/ghi/đọc qua COM thật.
- [ ] Unplug/replug 10 s → tự ready lại, ghi thời gian (≤ 30 s kỳ vọng).
- [ ] COM stability sau reattach: ghi nhận (giữ nguyên hoặc đổi — có dữ liệu).
- [ ] 1 lần nạp PLC thật thành công qua COM forward (khi có PLC).
