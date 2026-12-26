# QuangDev Kids

Phần mềm quản lý con cái xem TV, điện thoại cho gia đình Phùng: lên kế
hoạch, hẹn giờ chơi, nhắc nhở, khóa thiết bị khi vi phạm, cắt Wi-Fi
thiết bị của bé qua modem Viettel.

- Máy chủ trung tâm: laptop Windows, một file `QuangDevKids-Setup-v0.8.exe`.
- TV Android / TV webOS (LG): trang bé trên trình duyệt TV, remote mũi tên + OK.
- Điện thoại Android / iPhone: trang bố mẹ/bé cảm ứng, cài như PWA.
- Giao diện web tiếng Việt tông xanh navy, logo Thơm AI, nút thoát hẳn.
- Mật khẩu quản trị mặc định theo quy ước QuangDev-Dev-<năm viết phần mềm>;
  hướng dẫn giấu dạng `***-*-20**`.

v0.2 thêm chặn trang nhạy cảm: máy chủ DNS lọc tích hợp (cổng 53, dự
phòng 5353), thượng nguồn Cloudflare for Families 1.1.1.3, nhóm nội
dung theo bé/thiết bị (người lớn, cờ bạc, lừa đảo/mã độc bật sẵn;
mạng xã hội, video, game tự bật), danh sách cấm riêng + danh sách
trắng ưu tiên cao nhất, SafeSearch bắt buộc, trang chặn thân thiện,
nhật ký chặn lưu local tối đa 500 dòng. Áp dụng chỉ thiết bị bé
(đặt DNS về IP laptop, khuyên dùng) hoặc cả nhà qua DNS modem
Viettel. VPN/ứng dụng mã hoá vượt lọc DNS.

v0.3 thêm quét mạng gia đình: tự nhận dải mạng nhà (chỉ quét mạng
riêng, không quét internet, không thử đăng nhập), quét thủ công + tự
quét định kỳ mặc định 5 phút, thiết bị online/offline kèm IP/MAC/
hãng đoán theo OUI (Xiaomi, Samsung, Apple, LG, Sony, TP-Link, modem
Viettel ZTE/Huawei, camera EZVIZ/Hikvision...) và loại đoán theo tên
máy/cổng mở, lưu thiết bị + tên/ghi chú/gán bé-người nhà-khách/tin
cậy, cảnh báo thiết bị lạ, lịch sử online, gán nhanh thành thiết bị
của bé, xem nhóm nội dung đang sử dụng qua nhật ký DNS (chỉ khi bố
mẹ bật ghi truy cập, mặc định tắt, chỉ lưu local).

v0.4 (giai đoạn 1 của lộ trình "làm hết luôn") thêm: thông báo bố mẹ qua
Telegram bot/email SMTP tự cấu hình (token/mật khẩu mã hoá local, sự kiện
vi phạm/xin giờ/thiết bị lạ/trang bị chặn/khóa, nhật ký gửi); báo cáo tuần
biểu đồ theo ngày/bé/nhóm nội dung, so sánh tuần trước, gợi ý theo tuổi,
xuất PDF + CSV; việc nhà/học bài đổi điểm (giao nhiệm vụ, bé hoàn thành
kèm ghi chú/ảnh, bố mẹ duyệt, đổi phút chơi, huy hiệu); lịch theo sự kiện
ghi đè lịch tuần (thi cử/nghỉ lễ/học thêm/giờ ăn không màn hình, ưu tiên
rõ ràng); nhiều hồ sơ bố mẹ phân quyền quản trị/duyệt/chỉ xem + nhật ký
thao tác.

v0.5 (giai đoạn 2) thêm giao thức agent Android/Android TV khóa cứng:
ghép nối bằng mã một lần 10 phút, đồng bộ lịch/quy tắc, giới hạn phút
theo từng ứng dụng + app cấm/danh sách trắng, lệnh khóa/mở/nhắn tin,
báo cáo ứng dụng đã dùng, cảnh báo lách (VPN, đổi DNS riêng tư, đổi MAC,
mạng di động) vào thông báo + nhật ký, vị trí GPS + vùng an toàn
nhà/trường (mặc định tắt, bố mẹ bật từng thiết bị, tắt là xoá toạ độ),
bản đồ tương đối trong trang bố mẹ. Mã nguồn app agent Kotlin hoàn
chỉnh trong `android-agent/` kèm script build APK và hướng dẫn cấp
quyền/chống gỡ bằng PIN bố mẹ. Môi trường đóng gói hiện tại không có
Java/Android SDK nên APK chưa build sẵn — cần Android Studio/SDK để
build bản thử (chưa lên CH Play); giao thức đã kiểm chứng bằng agent
giả lập `cmd/agent-sim`.

v0.6 (giai đoạn 3) thêm: chế độ khách (hồ sơ + thiết bị từ quét mạng,
giới hạn giờ/khung giờ, tự hết hạn cắt MAC + lọc DNS nhóm khách, QR
Wi-Fi khách lưu mã hoá chỉ hiện khi bố mẹ mở, nhật ký khách); kiểm
soát YouTube/TikTok theo bé (Restricted Mode/trẻ em/chặn hẳn gồm
Shorts, chặn TikTok, giới hạn phút video theo agent, kênh/tên miền
được duyệt — DNS không chặn riêng /shorts hay lọc từng kênh được);
điều khiển từ xa an toàn (hướng dẫn + kiểm tra Tailscale/Cloudflare
Tunnel/WireGuard, cảnh báo không mở cổng modem, mật khẩu mạnh bắt
buộc, khoá đăng nhập sai 5 lần/15 phút, nhật ký đăng nhập, không tự
đăng ký dịch vụ); trợ lý Thơm AI hỏi đáp offline trên dữ liệu local,
Gemini tuỳ chọn bố mẹ tự nhập key mã hoá local, chỉ gửi khi bấm hỏi.

v0.7 (giai đoạn cuối) thêm bản quyền + sẵn sàng bán: dùng thử 30 ngày
đầy đủ tính năng + 5 ngày ân hạn, gói 3 tháng/6 tháng/1 năm/vĩnh viễn
(giá gợi ý 100.000/150.000/200.000/1.000.000 ₫ sửa được, chờ Phùng chốt
giá chính thức), key Ed25519 gắn một máy dạng chuỗi/file/QR, chuyển máy
một lần, thu hồi qua danh sách ký số file/USB/URL, quản lý khách
hàng/doanh thu/phiếu thu/nhắc gia hạn; hết hạn khóa tính năng quản lý
nhưng không khóa cứng thiết bị bé (trang bé báo hết hạn, PIN vẫn mở).
Cập nhật: kiểm tra bản mới qua URL manifest Phùng tự điền (để trống mặc
định, không tự đăng ký máy chủ), gói quy tắc lọc/lịch gợi ý ký số qua
file/USB, máy chủ mẫu trong `server/`. Sao lưu toàn bộ cấu hình mã hoá
AES-GCM bằng mật khẩu bố mẹ + nhắc định kỳ. Trang giới thiệu tính năng
trong phần mềm, checklist phát hành `RELEASE.md`, script ký số
`scripts/sign-windows.ps1` chờ chứng thư. Khóa ký hiện là DEV — bắt
buộc đổi khóa chính thức (`cmd/keysetup -label PRODUCTION` bằng mật
khẩu thật) trước khi bán, key DEV sẽ hết hiệu lực.

Giới hạn hiện tại: iPhone/webOS khóa ở mức trình duyệt + cắt Wi-Fi
(không có agent khóa cứng); agent Android chưa kiểm chứng trên thiết
bị thật, chống gỡ ở mức device admin + PIN (không phải Device Owner).
Tự động cắt mạng modem Viettel là khung chờ kiểm chứng trên modem
thật, có hướng dẫn thủ công và nút mở lại ngay.

Build: `scripts/build-setup.sh` (cần Go). Chưa có repo GitHub; Phùng tạo
repo riêng tư `quangdev-kids` khi muốn đẩy mã nguồn.

v0.8 thêm thư viện hồ sơ modem/router đa nhà mạng (Viettel ZTE/Huawei,
VNPT iGate, FPT, MobiFone, CMC, SCTV) và đa hãng (TP-Link, ASUS,
Xiaomi/Redmi, Tenda, Mercusys, D-Link, Linksys, Netgear, MikroTik,
UniFi, Aruba Instant On): IP quản trị gợi ý, menu lọc MAC/DNS/thiết
bị/lịch Wi-Fi/khách/QoS/khởi động lại, tự nhận diện modem tại gateway
(cổng 80/443/8080), adapter theo họ modem (đăng nhập, cắt/mở MAC, đổi
DNS, đọc client, bật/tắt băng tần, đổi SSID/mật khẩu, Wi-Fi khách,
QoS, khởi động lại — xác nhận + nhật ký), mức hỗ trợ ghi rõ khung chờ
kiểm chứng/thủ công. Trung tâm Wi-Fi trên laptop: mạng đang nối
(SSID/băng tần/kênh/tín hiệu/tốc độ liên kết qua netsh/nmcli), quét
mạng xung quanh gợi ý kênh ít nhiễu, đo latency/tốc độ + lịch sử,
trạng thái Wi-Fi từng thiết bị (băng tần/RSSI khi modem cung cấp),
cảnh báo tín hiệu yếu/rớt mạng, lịch Wi-Fi giờ ngủ.
