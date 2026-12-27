# Remote monitor — nhìn xuyên qua các peer

Trạng thái (2026-12-27): phần giám sát từ xa **đã có trong sản phẩm** qua
kênh pair TLS; kịch bản "tap dữ liệu COM trên máy host" là giai đoạn 2.

## Những gì đã có (nay hợp nhất thành `remote`)

Nền tảng peer plane (HTTPS 47443, chỉ trả lời máy đã ghép cặp — 401 nếu
chưa pair) từ trước đã phục vụ:

- `GET /v1/shared` — thiết bị máy kia đang chia sẻ (thấy free/shared).
- `GET /v1/events` — SSE trạng thái live (attach/reattach/lease…).
- ESP engine monitor (stream đọc-ghi serial của chip trên máy peer).

Bổ sung trong bản này:

- `GET /v1/doctor` trên peer plane — tóm tắt doctor của máy kia (service,
  driver, TCP 3240, Tailscale address…).
- `GET /v1/log-tail` trên peer plane — 400 dòng cuối log dịch vụ của máy
  kia (chỉ khi máy kia có file log; agent console-only trả lời rõ). Provider
  được inject từ tiến trình anyusbd: service đọc log ProgramData, dev run
  đọc log cạnh state dir. Không cấu hình, không credential — dùng đúng cặp
  khóa pair TLS sẵn có.
- CLI: `anyusb remote list <peer>` (alias của `list --peer`),
  `anyusb remote health <peer>`, `anyusb remote log <peer> [--lines N]`.
- UI: khối **Giám sát máy kia** trong view peer — chạy doctor máy kia, xem
  log; thiết bị đã hiển thị sẵn kèm trạng thái live.

Luồng ủy quyền: UI/CLI → agent cục bộ (Bearer cục bộ) → agent cục bộ
forward qua mesh TLS đến agent máy kia (identity pair) → máy kia chỉ trả
lời nếu đã pair. Không mở thêm cổng, không thêm credential.

## Giai đoạn 2 — remote serial tap (quyết định: để sau)

`anyusb monitor` hiện đọc trực tiếp cổng COM trên máy đang gắn thiết bị.
Tình huống còn thiếu: **máy host (cắm cable) muốn nhìn dữ liệu đang chảy
cho máy client đã attach** — ví dụ kỹ sư PLC trên DESKTOP attach adapter
của SERVER, người ngồi SERVER muốn xem traffic.

Khuyến nghị khi làm (chưa làm trong bản này):

- Tap tại tầng **managed tunnel** (agent/core/tunnel.go — stream USB/IP do
  mình giữ), giải mã URB tới/đi của endpoint serial, không đụng driver.
- Phát stream qua kênh peer đã có (SSE/upgrade trên 47443), opt-in per
  connection, tự tắt khi connection đóng.
- Nội dung nhạy: log dữ liệu người dùng — bật/tắt bằng cấu hình, mặc định
  TẮT; ghi nhãn rõ trong UI "dữ liệu COM đang bị giám sát".
- Ưu tiên làm sau khi M2 có bằng chứng phần cứng thật (độ ổn định COM trước,
  monitor sau) — đúng thứ tự giá trị của roadmap.
