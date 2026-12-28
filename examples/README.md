# Ví dụ chạy thật: hai agent AnyUSB trên một máy (loopback)

Ví dụ này chạy được thật, không cần USB phần cứng, không cần quyền admin và
không gọi mạng ngoài loopback: hai tiến trình `anyusbd` thật (`ExampleHost` và
`ExampleClient`) chạy trên `127.0.0.1` với backend USB giả lập dành riêng cho
phát triển (`-dev-scenario basic`), được ghép cặp thật bằng mã mời 4 số, chia
sẻ thiết bị qua lease, gắn thiết bị (mock attach), xem audit/ACL, và chuyển
tiếp một dịch vụ debug (pyOCD) qua tunnel dịch vụ tới `examples/mock-pyocd`.

## Chạy lại

Yêu cầu: Windows 10/11, Go (phiên bản trong `go.mod`), PowerShell 5.1+.

```powershell
powershell -ExecutionPolicy Bypass -File examples\run-demo.ps1
```

| Tham số | Ý nghĩa |
| --- | --- |
| `-Go <lệnh>` | Lệnh Go dùng để build (mặc định `go`) |
| `-HoldSeconds <N>` | Giữ hai agent + mock probe chạy thêm N giây sau khi in URL dashboard (tạo `<RunDir>\stop` để dừng sớm) |
| `-RunDir <thư mục>` | Thư mục chạy (mặc định `%TEMP%\anyusb-example-<pid>`) |
| `-Keep` | Giữ lại thư mục chạy (binary, dữ liệu agent, log) sau khi xong |

Script tự build `anyusbd.exe`, `anyusb.exe`, `mock-pyocd.exe`, chọn cổng
loopback trống, rồi chạy lần lượt:

1. `anyusb doctor` trên host (backend mock + các check tùy chọn).
2. `anyusb list` → `anyusb share --managed mock-port-1`.
3. `anyusb pair invite` trên host → `anyusb pair 127.0.0.1:<port> <mã>` trên
   client → `anyusb peers` ở cả hai bên.
4. `anyusb list --peer <PEER>` → `anyusb connect --peer <PEER> mock-port-1 --wait 30s`
   → `anyusb list --imports` và `anyusb list --connections`.
5. `anyusb remote health <PEER>` và `anyusb remote log <PEER> --lines 4`.
6. `anyusb audit --limit 12` trên host.
7. `anyusb peer-policy <PEER> --caps view` → client `list --peer` vẫn được,
   `remote health` bị từ chối (`acl_denied`, ghi audit) → `anyusb peer-policy <PEER> --clear`.
8. `anyusb disconnect --connection <ID>` → `anyusb service allow pyocd --port <port>`
   → `anyusb forward --peer <PEER> --device mock-port-1 --service pyocd --local-port <port>`
   → gửi một dòng JSON qua relay tới `examples/mock-pyocd` → dừng forward bằng
   `DELETE /v1/mesh/forwards/<id>` qua local API (named pipe).
9. `anyusb audit` trên host và client sau relay.
10. `anyusb connect ... --wait 30s` lại cho dashboard, in URL dashboard có token
    của hai agent (`anyusb ui`).

Lệnh CLI tương đương trên Linux (cùng binary, socket Unix thay named pipe; đợt
này chỉ chạy thử bản Windows):

```bash
go build -o bin/anyusbd ./agent/cmd/anyusbd
go build -o bin/anyusb ./cli
go build -o bin/mock-pyocd ./examples/mock-pyocd
./bin/anyusbd -dev-scenario basic -data /tmp/anyusb-host -socket /tmp/anyusb-host.sock \
  -peer-listen 127.0.0.1:48543 -ui-listen 127.0.0.1:48540 -advertise 127.0.0.1:48543 -name ExampleHost &
./bin/anyusbd -dev-scenario basic -data /tmp/anyusb-client -socket /tmp/anyusb-client.sock \
  -peer-listen 127.0.0.1:48544 -ui-listen 127.0.0.1:48541 -advertise 127.0.0.1:48544 -name ExampleClient &
./bin/mock-pyocd -listen 127.0.0.1:48555 &
./bin/anyusb -socket /tmp/anyusb-host.sock doctor
./bin/anyusb -socket /tmp/anyusb-host.sock share --managed mock-port-1
./bin/anyusb -socket /tmp/anyusb-host.sock pair invite
./bin/anyusb -socket /tmp/anyusb-client.sock pair 127.0.0.1:48543 <MÃ-4-SỐ>
./bin/anyusb -socket /tmp/anyusb-client.sock connect --peer <PEER> mock-port-1 --wait 30s
./bin/anyusb -socket /tmp/anyusb-host.sock service allow pyocd --port 48555
./bin/anyusb -socket /tmp/anyusb-client.sock forward --peer <PEER> --device mock-port-1 --service pyocd --local-port 48556
# dừng forward trên Linux: curl --unix-socket /tmp/anyusb-client.sock -X DELETE -H 'Host: anyusb' http://anyusb/v1/mesh/forwards/<ID>
```

## Cái gì thật, cái gì mock, cái gì bị chặn

| Phần | Trạng thái | Ghi chú |
| --- | --- | --- |
| Hai agent `anyusbd`, ghép cặp TLS + PAKE, lease, tunnel, CLI, local API, dashboard web, audit JSONL, ACL, service allowlist + forward | **THẬT** | Chạy trong script này; ảnh/clip lấy từ phiên chạy thật |
| Thiết bị USB (`mock-port-1`, `MOCK-COM1`/`MOCK-COM2`) | **MOCK** | `agent/platform/mock/adapter.go` qua `-dev-scenario basic`; không phải bằng chứng tương thích phần cứng |
| Máy chủ probe pyOCD | **MOCK** | `examples/mock-pyocd/main.go`: TCP loopback, in một dòng JSON chào rồi echo từng dòng; không nói giao thức probe |
| Gắn USB/IP thật qua usbip-win2/vhci | **BLOCKED** (thiếu phần cứng) | Bước `anyusb connect --peer ...` trên thiết bị thật; mã: `agent/platform/windows/adapter_windows.go` (`Attach` gọi `usbip attach`), `agent/platform/linux/adapter.go` (`Attach` ghi vào vhci). Hành vi hiện tại: chỉ chạy được với mock; sửa: chạy trên máy có usbip-win2/vhci và thiết bị USB thật được chia sẻ |
| Nạp/giám sát ESP thật | **BLOCKED** (thiếu phần cứng) | Bước `anyusb flash/verify/monitor`; mã: `agent/esp/flasher.go`; `-dev-scenario` buộc `-usb-only` nên engine ESP không chạy trong ví dụ này. Sửa: chạy agent thật (không `-dev-scenario`) với board ESP cắm cổng COM |
| Đo thời gian probe thật (pyOCD/OpenOCD/J-Link qua relay) | **BLOCKED** (thiếu phần cứng) | Bước `anyusb forward ... --service pyocd` rồi `pyocd gdbserver -uremote:...`; mã: `agent/mesh/service.go` (relay) + `cli/forward.go`; cần probe CMSIS-DAP/J-Link và target thật |
| Dashboard web có panel audit/ACL/service | **CHƯA CÓ** | Dashboard hiện có thiết bị, máy ghép cặp, kết nối, giám sát máy kia, hoạt động & số liệu, chẩn đoán; audit/ACL/service chỉ qua CLI/API (`web/static/index.html`) |

Ảnh chụp terminal/dashboard và clip ngắn của phiên chạy thật được đính kèm
trong PR với tên `that-anyusb-*`.
