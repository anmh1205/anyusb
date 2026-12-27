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

## Giai đoạn 2 — remote serial tap (đã làm)

`anyusb monitor` đọc trực tiếp cổng COM trên máy đang gắn thiết bị. Tình
huống giai đoạn 2: **máy host (cắm cable) muốn nhìn dữ liệu đang chảy cho
máy client đã attach** — ví dụ kỹ sư PLC trên DESKTOP attach adapter của
SERVER, người ngồi SERVER muốn xem traffic. Đã ship đúng như khuyến nghị:

- Tap tại tầng **managed tunnel** (`agent/mesh/tunnel.go`, relay phía host
  — stream USB/IP do mình giữ), không đụng driver. Decoder nhận dạng header
  URB submit/return của usbip và trích payload endpoint; dữ liệu không
  khớp framing (mock nói raw) thì stream thô có nhãn `raw`.
- Stream qua kênh pair TLS sẵn có: peer plane `GET /v1/tap/{device}`
  (websocket 47443), local API có `GET /v1/mesh/tap/{device}/stream` để xem
  tunnel máy mình và `GET /v1/mesh/peers/{peer}/tap/{device}` để xem máy kia.
- **Opt-in per device, mặc định TẮT**, lưu config của máy cắm thiết bị
  (`PUT /v1/mesh/tap/{device}`); tắt là mọi watcher bị gắn khỏi stream ngay.
  Stream chỉ sống khi có watcher và tunnel đang chạy; không watcher = không
  chụp gì.
- Nhãn nhạy cảm trong UI: hàng thiết bị máy cắm hiện cảnh báo khi tap bật;
  nút "Xem stream COM" ở view peer chỉ hiện khi máy cắm đã bật.
- CLI: `anyusb tap <PEER> <DEVICE>` (xem máy kia), `anyusb tap --device
  <DEVICE>` (xem tunnel máy mình), `--json` cho agent.
- Giới hạn đã kiểm chứng: e2e 2 instance mock (A share echo, B remote-tap
  đọc được frame out/in đúng byte burst; tắt tap là stream đứt; chưa bật =
  403) — **mock, không phải bằng chứng phần cứng**. Decoder URB theo layout
  usbip, chờ M2 verify trên silicon thật.
