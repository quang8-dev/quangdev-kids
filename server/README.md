# Máy chủ cập nhật — QuangDev Kids

> **Trạng thái hiện nay: chưa có máy chủ, chưa thuê/đăng ký dịch vụ nào.**
> Cập nhật, gói quy tắc và thu hồi key dùng **file/USB là chính**. Thư mục
> này là máy chủ mẫu để triển khai sau khi Phùng có máy chủ + tên miền:
> điền URL vào phần mềm (mục Cập nhật & sao lưu mã hoá) là dùng.

## 1. Không cần máy chủ (luồng chính hiện nay)

Mọi gói đều **ký số Ed25519** bằng khóa quản trị; máy khách tự xác minh
chữ ký trước khi nạp, file bị sửa/giả bị từ chối.

Ở máy quản trị (đã đăng nhập quản trị gốc trong phần mềm):

1. **Gói quy tắc:** mục Cập nhật → nhập mật khẩu quản trị ở mục Bản quyền
   → **Xuất gói quy tắc ký số** → file `quangdev-kids-quy-tac-<bản>.json`.
2. **Danh sách thu hồi:** mục Bản quyền → **Xuất danh sách thu hồi ký số**
   → file `quangdev-kids-thu-hoi.json`.

Chép file vào USB hoặc gửi Zalo/email. Ở máy khách: mục Cập nhật →
**Nạp gói quy tắc ký số** / mục Bản quyền → **Nạp danh sách thu hồi**.

## 2. Khi có máy chủ

Máy chủ chỉ phát ba file JSON qua HTTPS:

| URL | File trong `public/` | Nội dung |
|---|---|---|
| `https://<tên-miền>/quangdev-kids/cap-nhat.json` | `cap-nhat.json` | Manifest bản mới |
| `https://<tên-miền>/quangdev-kids/thu-hoi.json` | `thu-hoi.json` | Danh sách thu hồi ký số |
| `https://<tên-miền>/quangdev-kids/quy-tac.json` | `quy-tac.json` | Gói quy tắc ký số |
| `https://<tên-miền>/healthz` | — | Kiểm tra máy chủ sống (`ok`) |

Manifest mẫu (`public/cap-nhat.example.json` — đổi tên thành
`cap-nhat.json` và sửa khi phát hành bản mới):

```json
{
  "version": "0.8.0",
  "download_url": "https://<tên-miền>/QuangDevKids-Setup-v0.8.exe",
  "note": "Mô tả ngắn bản mới",
  "released_at": "2027-01-15",
  "revocation_url": "https://<tên-miền>/quangdev-kids/thu-hoi.json",
  "rules_url": "https://<tên-miền>/quangdev-kids/quy-tac.json"
}
```

Trong phần mềm khách: mục **Cập nhật & sao lưu mã hoá** → điền URL
manifest → **Kiểm tra cập nhật ngay** (hoặc bật tự kiểm tra 24 giờ/lần).
Có bản mới phần mềm thông báo kèm link tải; danh sách thu hồi và gói
quy tắc trong manifest được xác minh chữ ký rồi áp dụng. URL để trống =
phần mềm không gọi mạng.

**Nguyên tắc an toàn:** không bao giờ đưa khóa riêng ký key/gói quy tắc
lên máy chủ. Máy chủ chỉ giữ file đã ký.

## 3. Triển khai máy chủ mẫu

Yêu cầu: VPS/máy Linux + tên miền (Phùng cấp sau). Go, không thư viện ngoài.

```bash
cd server/
go build -o quangdev-kids-server .
mkdir -p public
# Đặt ba file vào public/: cap-nhat.json, thu-hoi.json, quy-tac.json
sudo certbot certonly --standalone -d capnhat.example.vn
TLS_CERT=/etc/letsencrypt/live/capnhat.example.vn/fullchain.pem \
TLS_KEY=/etc/letsencrypt/live/capnhat.example.vn/privkey.pem \
ADDR=:443 DATA_DIR=./public ./quangdev-kids-server
```

Hoặc đặt sau Caddy/nginx reverse proxy tới `ADDR=:8080`.
