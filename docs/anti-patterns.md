# Anti-patterns đã gặp thật (kiểm tra trước khi triển khai)

Danh mục này ghi các sai lầm đã xảy ra thật trong quá trình đưa AnyUSB vào
dùng (M1–M2, DESKTOP-1JEAMUN ↔ SERVER) — mỗi mục là một bẫy đã cắn ít nhất
một lần. Kiểm toàn bộ danh mục trước khi kết luận "lỗi code" hay "đã xong".

## 1. Deploy binary cũ

Lần deploy 08:32 ngày 27/12 đã copy binary `dist` build lúc 08:14 — trước
commit persistence — rồi kết luận sai rằng code mới không hoạt động, trong
khi mã nguồn đúng. **Quy tắc: build ngay trước mỗi deploy; so mtime
`dist/windows-amd64/*` với sha merge của main trước khi copy.**

## 2. TCP "listen" ≠ dịch vụ đã cài

usbipd-win cài sẵn mở TCP 47443? Không — usbipd mở 3240; nhưng TCP
47443 trên SERVER vẫn "listen True" khi AnyUSB chưa cài (lỗi nhận định làm
3 mã mời chết vô ích ngày 27/12). **Quy tắc: trước khi pair, `sc query
anyusbd` phải `STATE 4 RUNNING`; exit 1060 nghĩa là chưa cài.**

## 3. `tailscale status` Online ≠ adapter có địa chỉ

tailscaled vẫn kết nối được trong khi adapter chỉ còn APIPA 169.254.x.x —
không máy nào gọi tới được IP 100.x dù mọi lệnh Tailscale "bình thường".
**Quy tắc: `ipconfig` adapter Tailscale phải có IPv4 100.64/10 + ULA
IPv6; thiếu thì `tailscale down && tailscale up`. Bây giờ `anyusb doctor`
kiểm hộp này.**

## 4. Mint mã mới xóa mã cũ đang chờ

`Node.newInvite` clears pending — mint mã thứ hai làm chết mã thứ nhất một
cách âm thầm; phía kia chạy pair với mã "vẫn còn hạn" và nhận invalid code.
**Quy tắc: chỉ mint khi bên pair xác nhận đúng mã nó sắp dùng; script nhận
mã qua biến môi trường (`PAIR_CODE`), không nhúng cứng mã.**

## 5. Windows: pipe điều khiển cần elevated

CLI `anyusb` gọi `\\.\pipe\anyusb-control` bị chặn khi không elevated
(Access is denied) — mọi lệnh list/pair/doctor từ script tự động phải chạy
trong cửa sổ elevated. Ngoại lệ duy nhất: pipe `anyusb-desktop` cho
Interactive Users quyền READ — đó là đường đọc authorized UI URL mà không
cần UAC.

## 6. Quoting qua MSYS/bash trên máy Windows

- `\\.\pipe\...` truyền qua bash bị rút bớt backslash (cả khi qua
  powershell -Command lồng nhau): đặt lệnh vào file `.ps1` rồi chạy bằng
  `-File`.
- `$env:ProgramFiles` trong chuỗi bash kép bị bash ăn biến thành rỗng.
- Go flag không nhận `-mdns:$false` (PS chuyển thành `-mdns:False`); phải
  truyền token nguyên vẹn `'-mdns=false'`.
- `sc.exe config` với path có quote bị PS 5.1 chẻ argument — dùng CIM
  `Win32_Service.Change`.

## 7. Copy binary khi dịch vụ đang giữ file

Copy-Item vào `Program Files\AnyUSB` luôn fail nếu dịch vụ/agent cũ còn
chạy. **Quy tắc: `sc stop` → `WaitForStatus('Stopped')` → copy có retry →
`sc start` → `WaitForStatus('Running')`.**

## 8. ACL ProgramData chặn đọc phi-elevated

`C:\ProgramData\AnyUSB` (state, logs) khóa theo LocalSystem; mọi kiểm tra
nội dung (cache `usbip-locations.json`, log xoay vòng) phải nằm trong script
elevated có transcript, không đọc trực tiếp.

## 9. Exit code bị che bởi pipeline

`go test -race ./... 2>&1 | grep -v ...` làm exit code của test thành exit
của grep — PR đã merge trong khi race detector báo lỗi ở file test. **Quy
tắc: trước khi merge, kiểm exit code thật (`go test -race ./...` không qua
pipe, hoặc `set -o pipefail`).**

## 10. Mock không phải bằng chứng phần cứng

Mock scenario (`-dev-scenario`) chứng minh logic state và UI, không chứng
minh tương thích thiết bị. Mọi báo cáo gắn nhãn rõ "not hardware
compatibility evidence"; chỉ test trên thiết bị thật mới đóng mục ma trận.

## 11. Phần mềm hãng claim thiết bị HID (Logitech + G HUB)

MouseBridge ghi nhận: thiết bị HID dùng VID/PID của hãng có phần mềm chạy trên
host (ví dụ Logitech `046d` với G HUB) có thể enumerate nhưng endpoint không bao
giờ được poll — vendor driver claim thiết bị, vendor request không được trả lời,
`hidwrite_probe` báo NOT polling. **Quy tắc: khi chia sẻ HID, kiểm `anyusb doctor`
(check `vendor driver conflict`) và `anyusb probe --connection <ID> hid`; nếu có
xung đột, đóng/tắt phần mềm hãng (G HUB, Logi Options+, Gaming Software,
SetPoint) hoặc thử thiết bị không dùng VID/PID bị phần mềm hãng kiểm soát.**
