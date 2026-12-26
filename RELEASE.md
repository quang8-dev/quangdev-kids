# QuangDev Kids — checklist phát hành chính thức

Tài liệu chuẩn bị sẵn quy trình phát hành. **Chưa có gì trong đây được
chốt thay Phùng**: giá bán chính thức, mật khẩu quản trị thật, chứng thư
ký số và máy chủ cập nhật đều chờ Phùng quyết định/cung cấp qua kênh bảo
mật. Bản v0.7 vẫn là bản DEV (khóa ký DEV, mật khẩu quản trị mặc định
dạng `***-*-20**`) — **không bán bản DEV**, vì ai biết mật khẩu DEV đều
tạo được key cho nó.

## 1. Chờ Phùng chốt (trước mọi bước kỹ thuật)

- [ ] **Giá bán chính thức** gói 3 tháng / 6 tháng / 1 năm / vĩnh viễn
      (giá trong phần mềm là giá gợi ý 100.000 / 150.000 / 200.000 /
      1.000.000 ₫; sửa trong mục Bản quyền sau khi chốt). Điều khoản kèm
      theo: dùng thử 30 ngày đầy đủ tính năng + 5 ngày ân hạn, key gắn
      một máy, chuyển máy một lần — giữ nguyên hay đổi?
- [ ] **Mật khẩu quản trị thật** (dài, riêng cho phần mềm này) qua thẻ
      nhập bảo mật, **không gửi qua chat, không ghi vào repo/tài liệu**.
      Dùng để tạo khóa chính thức ở bước 2 và cấp/thu hồi key.
- [ ] **Chứng thư ký số** (code signing) nếu muốn hết cảnh báo
      SmartScreen: OV (rẻ hơn, tích lũy uy tín dần) hay EV (USB token,
      uy tín ngay, đắt hơn). Chưa có chứng thư vẫn phát hành được,
      khách bấm *More info → Run anyway*.
- [ ] **Máy chủ cập nhật** (URL thật) nếu muốn kiểm tra bản mới/thu hồi/
      gói quy tắc qua mạng; chưa có thì file/USB vẫn đủ (server/ mẫu kèm
      theo, xem server/README.md).
- [ ] **Repo GitHub riêng tư `quangdev-kids`** do Phùng tạo + cấp quyền
      để đẩy mã nguồn và đăng Release file Setup (hiện chưa có repo).
- [ ] Kiểm chứng trên thiết bị thật trước khi bán: Windows sạch,
      modem Viettel đúng model (cắt MAC tự động), Android/Android TV
      agent, TV webOS, iPhone.

## 2. Tạo khóa chính thức (một lần, trước lần bán đầu tiên)

⚠️ Đổi khóa làm **key, gói quy tắc và danh sách thu hồi ký bằng khóa DEV
hết hiệu lực**. Đổi trước lần bán đầu tiên, không đổi sau khi đã có khách:

```powershell
# Tại thư mục gốc dự án, trên máy của Phùng, mật khẩu thật qua kênh bảo mật.
go run ./cmd/keysetup -password '<mật khẩu quản trị thật>' -label PRODUCTION
```

Lệnh ghi đè `assets/public_key.txt` + `assets/admin_key.enc.json`. Sau đó:

- [ ] Sao lưu `assets/admin_key.enc.json` + mật khẩu thật ở nơi an toàn
      riêng (mất mật khẩu = không cấp/thu hồi key, không ký gói quy tắc
      được nữa; không có cách khôi phục).
- [ ] Build lại toàn bộ, kiểm tra: cấp key bằng mật khẩu thật được, mật
      khẩu DEV cũ **không** ký được nữa, key kích hoạt được trên máy sạch.
- [ ] Cập nhật README/hướng dẫn: bỏ ghi chú bản DEV, ghi giá chính thức.
- [ ] Không đưa mật khẩu thật, file `.pfx`, dữ liệu khách/key đã cấp,
      file sao lưu mã hoá lên GitHub.

## 3. Build + ký số bộ cài

```bash
bash scripts/build-setup.sh   # dist/QuangDevKids-Setup-v0.7.exe
```

Ký Authenticode khi đã có chứng thư (script sẵn, chờ chứng thư):

```powershell
$env:QUANGDEV_CERT_PATH = "D:\chung-thu\quangdev.pfx"
$env:QUANGDEV_CERT_PASSWORD = "<mật khẩu chứng thư>"
powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1
Remove-Item Env:QUANGDEV_CERT_PASSWORD
```

Kiểm tra trước phát hành: `go vet ./...`, `GOOS=windows go vet ./...`,
`go test ./...`, cài thử Windows sạch (cài → dùng thử → cấp/kích hoạt
key → hết hạn giả lập → gỡ giữ dữ liệu → cài lại thấy dữ liệu cũ).

## 4. Phát hành

- [ ] Đẩy mã nguồn lên repo riêng tư `quangdev-kids` (không kèm
      `assets/admin_key.enc.json` bản PRODUCTION? — file này đã mã hoá
      bằng mật khẩu thật, nhưng vẫn cân nhắc giữ ngoài repo; tuyệt đối
      không kèm mật khẩu/dữ liệu khách).
- [ ] Tạo GitHub Release gắn thẻ phiên bản, đính kèm
      `QuangDevKids-Setup-vX.Y.exe` + gói trọn bộ zip (kèm mã nguồn
      android-agent), ghi chú không chứa mật khẩu quản trị.
- [ ] Nếu có máy chủ cập nhật: cập nhật `public/cap-nhat.json`
      (version, download_url), xuất mới `thu-hoi.json`/`quy-tac.json`
      ký bằng khóa chính thức.
- [ ] Sao lưu mã hoá cấu hình máy quản trị (mục Cập nhật & sao lưu),
      lưu file + mật khẩu sao lưu ở hai nơi khác nhau.
