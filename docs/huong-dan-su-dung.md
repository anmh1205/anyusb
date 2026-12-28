# AnyUSB — hướng dẫn sử dụng cho người dùng cuối

Tài liệu này dành cho người chỉ muốn **cài app rồi dùng thiết bị bình thường**.
Toàn bộ thao tác quản trị (dịch vụ, driver) AnyUSB đã lo; bạn chỉ cần làm theo
các bước dưới đây.

## 1. Cài đặt

**Windows 10/11 (x64):**

1. Mở file `AnyUSB-0.2.0-Windows-x64.exe` và làm theo hướng dẫn (cần quyền
   admin để cài driver — Windows có thể yêu cầu khởi động lại máy).
2. AnyUSB tự cài: dịch vụ AnyUSB Agent, driver usbipd-win (chia sẻ) và
   usbip-win2 (nhận), 2 rule tường lửa chỉ mở đúng cổng cần thiết.
3. Mở **AnyUSB** từ menu Start. Màn hình "Đang mở…" sẽ tự vào bảng điều khiển.

**Ubuntu 24.04 LTS (amd64):**

1. Mở file `anyusb_0.2.0_amd64.deb` bằng trình cài gói, hoặc:
   `sudo apt install ./anyusb_0.2.0_amd64.deb`.
2. Ubuntu sẽ tự cài các gói hệ thống cần thiết (usbip khớp kernel, module).
3. Mở **AnyUSB** từ danh sách ứng dụng.

Cả hai máy (máy cắm USB và máy dùng) phải cài AnyUSB.

## 2. Ghép cặp hai máy (làm 1 lần)

1. Mở AnyUSB trên **cả hai máy**, đảm bảo cùng mạng LAN hoặc cả hai đã bật
   Tailscale.
2. Trên một máy: bấm **Quét lại** ở mục **Máy tìm thấy**, chọn máy kia, đối
   chiếu **mã 4 số** hiển thị trên hai máy.
3. Trên máy còn lại bấm **Mã trùng, đồng ý**. Hoặc dùng **Ghép cặp bằng địa
   chỉ**: nhập IP của máy kia + mã 4 số.

Ghép cặp xong được lưu lại; các lần mở sau không cần ghép lại.

Mã 4 số có hiệu lực **5 phút** — nếu máy kia chưa kịp nhập (ví dụ chờ UAC),
bấm **Tạo mã mời 4 số** lần nữa để lấy mã mới.

## 3. Chia sẻ thiết bị (máy cắm USB)

1. Trên máy **cắm cáp USB**, chọn **Máy này**.
2. Bấm **Cho phép dùng** trên thiết bị muốn chia sẻ. Thiết bị HID (bàn phím,
   chuột, điều khiển) hoặc lưu trữ sẽ hỏi xác nhận rủi ro — đọc rồi bấm đồng ý.
3. Thiết bị giờ "Đang chia sẻ (chờ kết nối)". Rút cắm rồi cắm lại cũng không
   mất trạng thái chia sẻ.

## 4. Dùng thiết bị (máy lập trình / máy nhận)

1. Trên máy nhận, chọn tên máy kia ở **Máy đã ghép cặp**.
2. Bấm **Kết nối** trên thiết bị. AnyUSB tự mở tunnel, gắn thiết bị về máy bạn.
3. Khi hiện **Cổng trên máy này: COMx** (hoặc `/dev/ttyACM0`), chọn cổng đó
   trong VS Code/ESP-IDF, Arduino IDE hoặc phần mềm lập trình PLC như bình
   thường. Thiết bị HID sẽ hoạt động như cắm trực tiếp (chuột/phím/desklet),
   USB storage hiện ổ đĩa, debug probe dùng tool của nhà sản xuất.
4. Trạng thái đọc được ngay trên thẻ thiết bị:
   - **Driver sẵn sàng** — dùng được.
   - **Thiếu driver** — cài driver USB của nhà sản xuất trên máy nhận.
   - **Đang tự nối lại** — mạng/thiết bị tạm mất; AnyUSB tự khôi phục, không
     cần bấm lại.
5. Bấm **Ngắt kết nối** để trả thiết bị về máy gốc.

## 5. Xử lý sự cố thường gặp

| Hiện tượng | Nguyên nhân & cách xử |
| --- | --- |
| Banner đỏ "Cần kiểm tra dịch vụ hoặc driver" | Bấm **Kiểm tra lại**; nếu vừa cài, khởi động lại máy theo gợi ý |
| Máy kia hiện "Không liên hệ được" | Kiểm tra cùng mạng/Tailscale; bấm **Đổi địa chỉ** để nhập IP mới |
| Kết nối bị "Cần bạn xử lý" | Đọc thông báo trên thẻ thiết bị — thường là cần xác nhận rủi ro hoặc máy bên kia đã ghép lại |
| COM đổi số sau khi tự nối lại | COM được hiển thị lại trên thẻ thiết bị; chọn lại trong IDE (số COM có thể đổi với adapter không có serial) |
| Muốn dừng chia sẻ ngay khi máy khác đang dùng | Bấm **Buộc nhả** trên máy chia sẻ (máy kia bị khóa 60 giây) |
| Cần báo lỗi kỹ thuật | **Chẩn đoán → Xuất gói chẩn đoán** rồi gửi file JSON đó kèm mô tả |

Windows lưu log dịch vụ tại `C:\ProgramData\AnyUSB\logs\anyusbd.log`
(tự xoay vòng, cần quyền admin để đọc).

## 6. Cập nhật AnyUSB

Trong cửa sổ PowerShell (chế độ **Run as administrator**):

```text
anyusb update --check   # so sánh với bản phát hành mới nhất trên GitHub
anyusb update --yes     # tải về, kiểm tra SHA-256 rồi tự cài; dịch vụ khởi động lại
```

`anyusb update` chỉ làm việc khi có bản phát hành trên GitHub của dự án; nếu
chưa có, lệnh báo "no release published on GitHub yet" và không đổi gì trên
máy. Cách cập nhật thay thế: tải installer mới từ trang phát hành và chạy
lại (installer tự nâng cấp, giữ nguyên ghép cặp).

## 7. Tinh chỉnh usbip-win2 (tùy chọn, không bắt buộc)

Mặc định driver usbip-win2 tự thử nối lại thiết bị khoảng 20 lần trong ~2 giờ
rồi dừng. Nếu máy nhận cần tự nối lại lâu hơn (ví dụ máy kia tắt qua đêm), có
thể bật preset **tùy chọn** — thao tác này đổi registry của driver bên thứ ba
`usbip2_ude` và chỉ chạy khi bạn tự gõ lệnh (installer desktop không tự đổi;
script cài thủ công chỉ đổi khi thêm `-UsbipWin2ReattachPreset`):

```powershell
# Xem giá trị hiện tại (chỉ đọc)
.\scripts\usbip-win2-preset.ps1 -Action status
# Bật preset (cần PowerShell Run as administrator; tự lưu giá trị cũ để hoàn tác)
.\scripts\usbip-win2-preset.ps1 -Action apply
# Hoàn tác về giá trị cũ
.\scripts\usbip-win2-preset.ps1 -Action revert
```

Preset đặt `ReattachFirstDelay=5`, `ReattachMaxAttempts=1000`; cần khởi động
lại Windows (hoặc nạp lại driver) để có hiệu lực. Với thiết bị HID, AnyUSB tự
dùng chế độ nhận `low-latency` của usbip-win2 khi gắn thiết bị (không đổi
registry). Chi tiết và nguồn đối chiếu: [usbip-win2 tuning](usbip-win2-tuning.md).

## 8. Giới hạn đã biết

- Chưa test toàn bộ thiết bị: ST-Link/J-Link/CMSIS-DAP, CDC-NCM, mạng USB,
  âm thanh/video vẫn ở trạng thái "chưa xác minh" — dùng được nhưng chưa có
  bằng chứng từng mẫu.
- Android (chỉ làm host) và trình cài ký số nằm trong roadmap
  (`docs/roadmap.md`), chưa có trong bản này.
