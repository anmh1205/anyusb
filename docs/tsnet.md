# tsnet (Tailscale nhúng) — nghiên cứu và PoC

Trạng thái (2026-12-28): **nghiên cứu xong, PoC chạy được, quyết định KHÔNG
nhúng vào agent ở giai đoạn này** — lý do và số liệu dưới đây. Tài liệu này
giữ mọi số liệu để quyết định lại khi có dấu hiệu thực địa.

## tsnet là gì

[`tailscale.com/tsnet`](https://pkg.go.dev/tailscale.com/tsnet) nhúng một
node Tailscale hoàn chỉnh vào tiến trình Go: userspace TCP/IP stack (gVisor),
WireGuard userspace — **không cần tailscaled, không cần MSI/TUN driver,
không cần admin**. `Server.Listen`/`Server.Dial` trả `net.Listener`/
`net.Conn` chuẩn, cắm thẳng vào code HTTP/net hiện có. License **BSD-3-
Clause** (cùng repo tailscale) — không rào cản pháp lý. `Server.ControlURL`
cho phép dùng control server tự host (headscale) thay cho controlplane của
Tailscale — sản phẩm có thể chọn một trong hai mô hình vận hành.

## PoC đã chạy (máy dev DESKTOP-1JEAMUN, Windows, không admin)

Mô hình: **headscale v0.29.9 (build từ source, chạy Windows local, port
48080) + hai tsnet node trong cùng một harness** enroll bằng preauthkey
của headscale — tức là toàn bộ "control plane + 2 node wireguard userspace"
chạy cục bộ, không đụng tailnet thật của chủ. Harness: 2 mode server/client,
echo qua `Server.Listen`/`Server.Dial`, đo cùng kiểu với bench tunnel của
agent. Harness nằm ở scratch (`anyusb-tsnet/` trên máy dev), không import
vào repo.

| Chỉ số | tsnet (userspace WireGuard) | TCP loopback thuần (baseline) |
| --- | --- | --- |
| Enroll → sẵn sàng | **0,32 s** | — |
| Handshake (dial đầu + 1 RTT echo) | **0,51 ms** | — |
| Throughput echo 4 KiB | 28,8 MB/s | 201,3 MB/s |
| Throughput echo 16 KiB | 59,6 MB/s | 688,5 MB/s |
| Throughput echo 64 KiB | **79,0 MB/s** | 1 732,6 MB/s |
| RAM (1 node, idle) | ~94 MB working set / ~69 MB private | — |
| Kích thước binary thêm vào | **+31 MB** (hello 1,9 MB → 33,1 MB) | — |

Đối chiếu với tầng mesh hiện có của sản phẩm (bench #24, TLS+wss loopback,
echo round-trip): 25,5 / 126,3 / 195,5 MB/s ở 4/16/64 KiB — tức là tsnet
chậm hơn ~1,5–2,5 lần tầng mesh hiện tại nhưng vẫn **~200 lần trên KPI
400 KB/s** của USB-serial. Handshake 0,51 ms nhanh hơn hẳn chuỗi lease +
tunnel hiện tại (hàng giây) — nhưng chuỗi đó là identity/product logic,
không phải chi phí mạng thuần.

## Vì sao KHÔNG nhúng bây giờ

1. **Trùng lớp giá trị**: sản phẩm đã dùng Tailscale như overlay tuỳ chọn
   (doctor check adapter, discovery, runbook khắc phục). Với máy ĐÃ cài
   tailscaled, tsnet không thêm đường truyền nào — chỉ thêm một node nữa
   trên tailnet (mỗi lần cài agent = thêm device cần quản lý/dọn).
2. **Chi phí thật**: +31 MB binary (agent ~15 MB → ~46 MB), ~70–95 MB RAM
   mỗi node, và **một hệ identity thứ hai** — enroll node (authkey hoặc
   URL login) đứng cạnh hệ pair-TLS + mã mời 4 số của sản phẩm. Deployment
   story phức tạp hơn cho ích lợi hẹp.
3. **Trường hợp cần nó là trường hợp hiếm**: máy muốn connectivity tailnet
   nhưng không cài được tailscaled — chưa có bằng chứng thực địa nào (M2/M3
   chưa chạy phần cứng).

## Điều kiện làm lại (revisit triggers)

- M2/M3 cho thấy người dùng cần tailnet nhưng không cài được tailscaled
  (Windows Server headless, máy bị khóa MSI).
- Muốn bán chế độ "self-hosted control plane" (headscale) cho khách doanh
  nghiệp — tsnet + `ControlURL` là đường ngắn nhất.

## Thiết kế khi làm (phác thảo đã nghiệm qua PoC)

- Flag `--embedded-tailscale` trên anyusbd: tạo `tsnet.Server` với
  `Dir` = state dir riêng, `Hostname` = tên máy, authkey từ config/env
  (`TS_AUTHKEY`) hoặc in URL login vào log. Ephemeral=false để node sống
  qua restart.
- tsnet chỉ là **transport**: pair-TLS và hệ mời của sản phẩm giữ nguyên làm
  identity; peer plane dial qua `Server.Dial` thay vì TCP khi flag bật.
  `Server.WhoIs` có thể dùng để xác nhận peer đã ghép cặp (lớp bảo vệ thêm,
  không thay thế).
- Bài học PoC: headscale chạy được trên Windows từ source (`go install`);
  embedded DERP cần HTTPS cho server_url, không bật khi PoC loopback;
  `preauthkeys --reusable` cho phép enroll nhiều node.

Mock evidence: mọi số liệu trên máy dev, không có bằng chứng phần cứng.
