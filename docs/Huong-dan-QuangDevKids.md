# Hướng dẫn QuangDev Kids v0.8

Phần mềm quản lý con cái xem TV, điện thoại: lên kế hoạch, hẹn giờ chơi,
nhắc nhở, khóa thiết bị khi vi phạm, cắt Wi-Fi thiết bị của bé qua modem
đa nhà mạng/đa hãng, và trung tâm quản lý Wi-Fi ngay trên laptop.

## Kiến trúc đa nền tảng

- **Laptop Windows** là máy chủ trung tâm: cài một file Setup duy nhất,
  phần mềm chạy nền trong mạng nhà, laptop cần bật khi bé dùng thiết bị.
- **TV Android / TV webOS (LG)**: mở trình duyệt trên TV vào trang bé,
  chữ lớn, điều khiển bằng remote (phím mũi tên + OK).
- **Điện thoại Android / iPhone**: mở trang bố mẹ hoặc trang bé bằng
  trình duyệt, cảm ứng; cài như ứng dụng PWA bằng "Thêm vào màn hình
  chính" (Android Chrome) hoặc Chia sẻ → "Thêm vào MH chính" (iPhone Safari).

## Cài đặt trên laptop Windows

1. Bấm đúp `QuangDevKids-Setup-v0.8.exe`, chọn **1. Cài đặt / nâng cấp**.
   Nếu SmartScreen cảnh báo: More info → Run anyway.
2. Cài xong có shortcut **QuangDev Kids** (icon Thơm AI) trên Desktop và
   Start Menu, mục gỡ trong Settings → Apps. Gỡ cài đặt giữ dữ liệu.
3. Bấm shortcut để mở. Đăng nhập bố mẹ bằng mật khẩu quản trị mặc định
   dạng `***-*-20**` (quy ước năm viết phần mềm), rồi đổi mật khẩu và
   mã PIN bố mẹ trong mục Cài đặt. Mã PIN mặc định 1234 — đổi ngay.

## Thêm bé và thiết bị

1. **Thêm bé**: tên, tuổi, màu. Kế hoạch mặc định: ngày thường học
   17:00–19:00, được chơi 16:00–20:30 tối đa 60 phút, ngủ 21:00;
   cuối tuần học 09:00–10:00, chơi 08:00–21:00 tối đa 120 phút, ngủ
   21:30. Sửa từng ngày trong bảng kế hoạch khi bấm Sửa kế hoạch.
2. **Thêm thiết bị** của bé: tên, loại (TV/điện thoại/máy tính bảng),
   địa chỉ MAC (xem trong cài đặt Wi-Fi của thiết bị hoặc danh sách
   thiết bị trên modem), IP nếu biết. Phần mềm cấp **mã thiết bị**.
   Chỉ khai báo thiết bị của bé — không thêm nhầm thiết bị người
   lớn/camera vì cắt mạng theo MAC.
3. Trên TV/điện thoại của bé mở trình duyệt vào
   `http://<IP laptop>:8795/be/<mã thiết bị>`. IP laptop xem bằng lệnh
   `ipconfig` (dòng IPv4). Đánh dấu trang hoặc thêm vào màn hình chính.

## Hẹn giờ, nhắc nhở, khóa

- Trang bé đếm ngược thời gian chơi còn lại, hiện lịch hôm nay, nhắc
  (chữ + giọng nói nếu trình duyệt hỗ trợ) khi còn 15/5/1 phút.
- Hết giờ, ngoài khung giờ chơi, sau giờ ngủ hoặc bố mẹ bấm **Khóa
  ngay**: trang bé hiện màn hình khóa toàn trang, chỉ mở bằng mã PIN
  bố mẹ (PIN đúng cộng thêm 15 phút nếu đã hết giờ trong khung chơi).
- Bé bấm **Xin thêm giờ**, bố mẹ duyệt/từ chối ở trang bố mẹ.
- Nhật ký vi phạm (chơi quá giờ, dùng ngoài khung, nhập sai PIN) và
  báo cáo thời gian dùng 7 ngày nằm cuối trang bố mẹ.

## Modem Viettel — cắt Wi-Fi thiết bị của bé

Nhà dùng chung một mạng; phần mềm **chỉ cắt mạng thiết bị của bé theo
MAC**, không tắt Wi-Fi toàn nhà.

1. Trong mục Modem: điền IP modem (thường 192.168.1.1, xem nhãn dưới
   đáy modem), tài khoản/mật khẩu quản trị modem (bố mẹ tự điền khi
   cài đặt; lưu mã hoá trên laptop, không hiện lại, không ghi log),
   chọn dòng modem ZTE/Huawei.
2. Bấm **Kiểm tra kết nối modem** để xác nhận tới được trang quản trị.
3. Mỗi thiết bị có nút **Cắt Wi-Fi / Mở Wi-Fi**. Bật "Tự cắt mạng khi
   bố mẹ khóa / hết giờ ngủ / vi phạm" nếu muốn tự động theo khóa.
4. **Giới hạn v0.1**: tự động cắt mạng là khung chờ kiểm chứng trên
   modem Viettel thật của nhà (chưa có model cụ thể). Nếu chưa tự động
   được, phần mềm hiện hướng dẫn thủ công từng bước vào trang quản trị
   modem → Lọc MAC → Blacklist thêm MAC của bé; mở lại bằng cách xoá
   MAC khỏi danh sách. Mọi thao tác đều có nhật ký và nút mở lại ngay.


## Chặn trang nhạy cảm (v0.2)

QuangDev Kids có máy chủ DNS lọc tích hợp trên laptop. Thiết bị của bé
đặt DNS trỏ về IP laptop là được lọc theo 3 lớp:

1. **DNS thượng nguồn an toàn Cloudflare for Families** (1.1.1.3 /
   1.0.0.3) — lớp chặn chính, chặn sẵn nội dung người lớn và mã độc
   cho mọi truy cập hợp lệ đi qua.
2. **Nhóm nội dung trong phần mềm**, bật/tắt theo từng bé (hoặc riêng
   từng thiết bị): trang người lớn, cờ bạc/cá cược, lừa đảo/mã độc
   (bật sẵn); mạng xã hội, video/giải trí, game (bố mẹ tự bật theo
   tuổi bé). Danh sách trang mẫu tích hợp là lớp bổ sung.
3. **Danh sách riêng của bố mẹ**: cấm riêng từng trang; danh sách
   trắng trang học tập không bao giờ bị chặn (ưu tiên cao nhất).
   Nhập/xuất danh sách bằng file text, mỗi dòng một tên miền. Có ô
   kiểm tra thử để xem một trang bị chặn bởi quy tắc nào.

Thêm **SafeSearch bắt buộc**: Google, Bing, YouTube, DuckDuckGo bị
ghi đè sang chế độ tìm kiếm an toàn. Trang bị chặn hiện thông báo
thân thiện cho bé. Nhật ký chặn (bé/thiết bị, trang, nhóm, thời
gian) xem trong mục Chặn trang nhạy cảm, tối đa 500 dòng, xoá được.
Nhật ký chỉ lưu trên laptop, không gửi đi đâu; mặc định chỉ ghi
trang bị chặn, không ghi lịch sử truy cập hợp lệ (bố mẹ bật thêm
nếu muốn).

### Cách 1 — Chỉ thiết bị của bé (khuyên dùng)

Mở mục Chặn trang nhạy cảm để xem **IP laptop** và trạng thái bộ
lọc (mặc định cổng DNS 53; cổng bận/thiếu quyền phần mềm tự chạy
cổng dự phòng 5353 và báo rõ — khi đó cần giải phóng cổng 53 hoặc
chạy phần mềm bằng quyền quản trị, vì thiết bị thường không cho
chọn cổng DNS). Đặt DNS trên thiết bị của bé:

- **Điện thoại Android**: Cài đặt → Mạng & internet → Wi-Fi → mạng
  nhà → Sửa → Cài đặt IP: Tĩnh → DNS 1 = IP laptop, DNS 2 =
  1.1.1.3. Tắt "DNS riêng" (Private DNS) nếu đang bật, vì DNS riêng
  sẽ đi vòng qua bộ lọc.
- **iPhone**: Cài đặt → Wi-Fi → biểu tượng (i) cạnh mạng nhà → Định
  cấu hình DNS → Thủ công → thêm IP laptop và 1.1.1.3, xoá DNS cũ.
- **TV Android**: Cài đặt → Mạng & Internet → Wi-Fi → mạng nhà →
  Cài đặt IP: Tĩnh → DNS 1 = IP laptop, DNS 2 = 1.1.1.3.
- **TV webOS (LG)**: Cài đặt → Mạng → Kết nối Wi-Fi → mạng nhà →
  Cài đặt nâng cao → Chỉnh sửa → tắt Tự động đặt DNS → DNS = IP
  laptop (webOS chỉ nhận một DNS; khi laptop tắt TV sẽ mất mạng,
  cần bật laptop hoặc trả DNS về tự động).

DNS phụ 1.1.1.3 giúp khi laptop tắt thiết bị vẫn vào mạng và vẫn
được Cloudflare lọc lớp chính; nhóm nội dung, danh sách riêng và
nhật ký chỉ hoạt động khi laptop bật. Người lớn không bị ảnh
hưởng vì không đổi DNS.

### Cách 2 — Chặn cả nhà qua modem Viettel

Vào trang quản trị modem (thường http://192.168.1.1) → cài đặt
LAN/DHCP hoặc WAN → đặt DNS chính = 1.1.1.3, DNS phụ = 1.0.0.3 →
lưu, khởi động lại modem. Mọi thiết bị trong nhà được Cloudflare
lọc trang người lớn/mã độc kể cả khi laptop tắt, nhưng **người lớn
cũng bị lọc theo** và không có nhóm nội dung/danh sách riêng/nhật
ký của QuangDev Kids. Muốn đủ tính năng theo từng bé thì dùng
Cách 1; có thể kết hợp cả hai.

### Giới hạn của lọc DNS

- Bé dùng **VPN** hoặc ứng dụng nhắn tin mã hoá thì lọc DNS không
  thấy nội dung bên trong; xử lý bằng app agent Android ở giai
  đoạn sau. Tắt DNS riêng/Private DNS trên thiết bị bé như hướng
  dẫn trên.
- Chặn theo tên miền: trang mới, tên miền phụ chưa có trong danh
  sách mẫu vẫn qua lớp Cloudflare; bố mẹ bổ sung vào danh sách cấm
  riêng khi phát hiện.
- Laptop phải bật và cùng mạng nhà thì bộ lọc theo bé mới chạy.

## Quét mạng gia đình (v0.3)

Mục **Quét mạng gia đình** cho biết thiết bị nào đang online trong mạng
nhà và đang sử dụng gì, để bố mẹ kiểm soát toàn bộ thiết bị.

1. **Quét ngay**: phần mềm tự nhận dải mạng từ laptop (thường
   192.168.1.0/24), hoặc bố mẹ điền tay dải mạng. Chỉ quét mạng riêng
   trong nhà, không quét ra internet, không thử đăng nhập thiết bị —
   chỉ kiểm tra cổng dịch vụ phổ biến (80/443/554/8000/37777/445/
   3389/62078/8009/8080...) và đọc bảng ARP của laptop. Quét một mạng
   nhà thường vài chục giây, có tiến trình.
2. **Tự quét định kỳ**: mặc định 5 phút/lần, chỉnh được hoặc tắt.
3. Mỗi thiết bị hiện: online/offline, IP, MAC, hãng đoán theo MAC
   (Xiaomi, Samsung, Apple, LG, Sony, TP-Link, modem Viettel
   ZTE/Huawei, camera EZVIZ/Hikvision, Dahua...), loại đoán
   (điện thoại/TV/camera/modem/máy tính) kèm căn cứ đoán, tên máy,
   cổng đang mở, lần đầu/lần cuối thấy, lịch sử online/offline.
   Hãng và loại là **đoán**, không chắc 100%; điện thoại/TV hiện đại
   hay dùng MAC ngẫu nhiên nên không đoán được hãng.
4. **Lưu thiết bị + ghi chú**: đặt tên tự đặt, ghi chú tự do, gán chủ
   thiết bị (của bé/người nhà/khách), chọn bé, đánh dấu tin cậy rồi
   bấm Lưu. Tìm/lọc/sắp xếp danh sách theo tên, IP, MAC, hãng, ghi
   chú, trạng thái online, chủ thiết bị.
5. **Cảnh báo thiết bị lạ**: thiết bị mới xuất hiện chưa từng lưu sẽ
   hiện cảnh báo đỏ trong trang bố mẹ kèm nhật ký. Lưu thiết bị hoặc
   bấm "Đã biết" để tắt cảnh báo. Thiết bị không phải của nhà: hãy
   đổi mật khẩu Wi-Fi. Lần quét đầu tiên mọi thiết bị đều là "mới",
   bố mẹ lưu/đánh dấu đã biết một lượt.
6. **Gán thành thiết bị của bé**: chọn bé rồi bấm nút này, phần mềm
   tạo thiết bị của bé từ MAC/IP đã quét (cấp mã trang bé) để dùng
   ngay lịch, khóa, cắt Wi-Fi theo MAC và lọc DNS sẵn có.
7. **Đang sử dụng gì**: mục này tổng hợp từ nhật ký DNS lọc — thiết
   bị nào trỏ DNS về laptop, gần đây vào tên miền/nhóm nội dung nào
   (video, mạng xã hội, game, học tập, tin tức, mua sắm...), bị chặn
   bao nhiêu lần. Chỉ hiện khi bố mẹ bật "Ghi cả truy cập hợp lệ"
   trong mục Chặn trang nhạy cảm (mặc định tắt vì quyền riêng tư;
   nhật ký chỉ lưu trên laptop, xoá được, tối đa 2000 dòng).
   Giới hạn: chỉ thấy tên miền/nhóm, không thấy nội dung bên trong
   HTTPS; không thấy thiết bị không dùng DNS của phần mềm; băng
   thông từng thiết bị cần modem hỗ trợ nên phần mềm không hứa số
   liệu đó. VPN cũng đi vòng qua DNS như đã nêu ở phần chặn trang.

Thiết bị đã lưu, ghi chú và cảnh báo nằm trong sao lưu cấu hình.

## Giới hạn từng nền tảng

- Khóa ở mức **trang/trình duyệt + cắt Wi-Fi theo MAC**. Bé tắt trình
  duyệt vẫn bị cắt mạng nếu bố mẹ bật cắt Wi-Fi.
- **Android / Android TV**: khóa cứng toàn thiết bị bằng app agent
  (mục Agent Android v0.5 bên dưới).
- **iPhone / TV webOS (LG)**: Apple và LG giới hạn, chỉ khóa ở mức
  trình duyệt + cắt Wi-Fi.
- Laptop Windows phải bật và cùng mạng Wi-Fi nhà thì trang bé, đếm
  ngược và cắt mạng mới hoạt động.

## Sao lưu

Mục Cài đặt có Sao lưu/Khôi phục cấu hình (bé, thiết bị, kế hoạch,
thiết bị mạng đã lưu kèm ghi chú, cảnh báo, nhật ký). File sao lưu chứa mật khẩu modem dạng mã hoá.

## Tính năng v0.4 — giai đoạn 1

### Thông báo cho bố mẹ (Telegram / email)

Chỉ gửi tới kênh bố mẹ tự cấu hình; token bot và mật khẩu email lưu mã
hoá trên laptop, không hiện lại. **Không gửi token/mật khẩu qua chat** —
tự nhập trong phần mềm khi cài đặt.

Tạo bot Telegram từng bước:

1. Mở Telegram, tìm **@BotFather**, gửi `/newbot`, đặt tên bot.
2. BotFather gửi **token** — dán vào mục Thông báo trong phần mềm.
3. Nhắn tin cho bot của bạn một câu bất kỳ, rồi mở trên trình duyệt
   `api.telegram.org/bot<token>/getUpdates` để lấy **chat id**
   (số trong mục `chat.id`), điền vào phần mềm.
4. Bật Telegram, chọn sự kiện, bấm **Gửi thử Telegram**.

Email: điền máy chủ SMTP (Gmail: `smtp.gmail.com`, cổng 587), tài khoản,
**mật khẩu ứng dụng** (Gmail cần bật xác minh 2 bước rồi tạo mật khẩu ứng
dụng trong tài khoản Google), địa chỉ nhận, bấm **Gửi thử email**.
Sự kiện chọn bật/tắt: bé vi phạm, xin thêm giờ/hoàn thành nhiệm vụ,
thiết bị lạ vào mạng, trang nhạy cảm bị chặn, hết giờ/khóa thiết bị.
Nhật ký gửi hiện ngay dưới mục cấu hình, lỗi hiện rõ.

### Báo cáo tuần

Biểu đồ phút chơi từng ngày theo bé, tổng tuần so với tuần trước, số vi
phạm, số trang bị chặn, nhóm nội dung DNS, gợi ý điều chỉnh lịch theo
tuổi. Xuất **CSV** tiếng Việt đầy đủ (mở bằng Excel) hoặc **PDF** không
dấu để in mọi máy.

### Việc nhà / học bài đổi điểm

Giao nhiệm vụ cho bé (điểm, hạn, lặp hàng ngày/hàng tuần). Bé bấm
**Con đã làm xong** trên trang bé, kèm ghi chú và ảnh xác nhận tuỳ chọn
(ảnh lưu trên laptop). Bố mẹ duyệt để cộng điểm hoặc trả lại làm lại.
Điểm đổi thêm 15/30/60 phút chơi hôm nay theo tỷ lệ chỉnh được
(mặc định 10 điểm = 15 phút). Bảng thành tích và huy hiệu theo tổng điểm.

### Lịch theo sự kiện

Ngày đặc biệt ghi đè lịch tuần theo ngày/khoảng ngày: thi cử khóa chặt
(mặc định 15 phút, ngủ 20:30), nghỉ lễ nới lỏng (180 phút), học thêm,
giờ ăn không màn hình (mặc định khóa 18:00–19:00). Ưu tiên: sự kiện
riêng của bé thắng sự kiện chung; cùng nhóm thì ưu tiên cao hơn thắng;
khung không màn hình luôn khóa trong giờ đó. Trang bé hiện tên sự kiện.

### Nhiều hồ sơ bố mẹ phân quyền

Tài khoản quản trị gốc: để trống tên đăng nhập, mật khẩu quản trị mặc
định dạng `***-*-20**`. Thêm hồ sơ bố/mẹ/ông bà với tên đăng nhập +
mật khẩu riêng: **Quản trị** làm mọi việc, **Duyệt** khóa/mở và duyệt
xin giờ/nhiệm vụ, **Chỉ xem** xem báo cáo. Nhật ký thao tác ghi ai đã
khóa/mở khóa, duyệt, đổi lịch, đổi điểm.

Giới hạn v0.4: chưa kiểm chứng trên Windows thật của gia đình, chưa gửi
thử Telegram/email thật (đã kiểm chứng bằng máy chủ giả lập); khóa cứng
toàn thiết bị Android/Android TV thuộc giai đoạn sau.

## Agent Android / Android TV (v0.5 — giai đoạn 2)

App **QuangDev Kids Agent** cài trên điện thoại/Android TV của bé khóa
toàn thiết bị khi hết giờ, vi phạm hoặc bố mẹ khóa; giới hạn phút theo
từng ứng dụng; chống gỡ bằng PIN bố mẹ; cảnh báo lách; vị trí GPS khi
bố mẹ bật. Chỉ cài trên thiết bị của bé do bố mẹ quản lý; agent hiện
thông báo thường trực trên thiết bị, không đọc tin nhắn/mật khẩu/danh bạ.

**Lưu ý APK:** bản đóng gói này kèm **mã nguồn app** trong thư mục
`android-agent/` (trong gói zip) và hướng dẫn build bằng Android
Studio; APK chưa build sẵn vì môi trường đóng gói không có Android SDK,
chưa lên CH Play, ký bản thử. Giao thức máy chủ đã kiểm chứng bằng
agent giả lập.

### Ghép nối

1. Trang bố mẹ mục **Agent Android**: chọn bé, bấm **Tạo mã ghép nối**
   (mã 8 ký tự, dùng một lần, hết hạn 10 phút).
2. Trên thiết bị của bé mở app agent, nhập địa chỉ máy chủ
   `http://<IP laptop>:8795` và mã ghép nối, đặt tên thiết bị.
3. Cấp quyền theo hướng dẫn trong app: hiển thị trên ứng dụng khác
   (màn hình khóa), truy cập dữ liệu sử dụng (giới hạn từng app),
   quản trị thiết bị (chống gỡ), tắt tối ưu pin. Vị trí chỉ cấp khi
   bố mẹ muốn xem GPS.

### Giới hạn từng ứng dụng

Trang bố mẹ thêm quy tắc theo bé: **giới hạn phút/ngày** (ví dụ
YouTube `com.google.android.youtube` 30 phút), **cấm hẳn** (TikTok
`com.zhiliaoapp.musically`), **danh sách trắng** không bao giờ khóa
(Duolingo `com.duolingo`). Agent báo cáo ứng dụng đã dùng; bố mẹ xem
tổng phút hôm nay trong mục Agent. Lệnh **Khóa/Mở/Nhắn** tới thiết bị
ở lần đồng bộ kế tiếp (khoảng 1 phút khi online). Mở khóa trên thiết
bị bằng PIN bố mẹ, kể cả khi mất mạng.

### Cảnh báo lách

Phần mềm cảnh báo (trang bố mẹ + Telegram/email nếu đã cấu hình) khi
thiết bị của bé: bật VPN, đặt DNS riêng tư lạ, đổi địa chỉ MAC, dùng
mạng di động thay Wi-Fi nhà, hoặc ứng dụng hết giới hạn ngày.

### Vị trí và vùng an toàn

Mặc định **tắt**. Bố mẹ bấm **Bật vị trí** cho từng thiết bị; thiết bị
hiện rõ bố mẹ đang xem vị trí. Thêm vùng an toàn Nhà/Trường bằng toạ
độ + bán kính; bé vào/ra vùng có cảnh báo. Tắt vị trí là xoá toạ độ
đã lưu. Dữ liệu vị trí chỉ lưu trên laptop.

Giới hạn v0.5: agent chưa kiểm chứng trên điện thoại/TV Android thật;
chống gỡ ở mức quản trị thiết bị + PIN, chưa phải Device Owner;
iPhone và TV webOS không có agent khóa cứng.

## Chế độ khách, YouTube/TikTok, từ xa, Thơm AI (v0.6 — giai đoạn 3)

### Chế độ khách

Mục **Chế độ khách**: tạo hồ sơ khách, chọn thiết bị của khách từ
danh sách quét mạng, đặt số giờ được dùng và khung giờ trong ngày.
Hết hạn phần mềm tự cắt mạng theo MAC qua modem + lọc DNS nhóm khách
(người lớn/cờ bạc/lừa đảo chặn sẵn), ghi nhật ký và báo bố mẹ.
Gia hạn bằng nút **Gia hạn**. Wi-Fi khách: nhập SSID + mật khẩu
(lưu mã hoá trên laptop), bấm **Hiện mã QR** cho khách quét vào mạng;
QR chỉ hiện khi bố mẹ đã đăng nhập bấm mở. Nên tạo SSID khách riêng
trên modem Viettel nếu modem hỗ trợ để khách không vào mạng nội bộ.

### Kiểm soát YouTube / TikTok

Mục **Kiểm soát YouTube/TikTok** theo từng bé, qua lọc DNS (thiết bị
bé đặt DNS về laptop) + agent Android:

- YouTube: mặc định SafeSearch; **chế độ hạn chế** hoặc **trẻ em**
  ép Restricted Mode mạnh nhất và cho qua YouTube Kids; **chặn hẳn**
  chặn youtube.com kể cả Shorts.
- **Chặn TikTok** riêng từng bé; nhóm YouTube/TikTok cũng có trong
  mục chặn trang nhạy cảm.
- **Giới hạn phút video/ngày**: tính theo agent Android báo cáo ứng
  dụng YouTube/TikTok đã dùng; hết giờ DNS chặn tiếp. Không có agent
  thì giới hạn này không đo được.
- **Kênh được duyệt**: ghi danh sách kênh bố mẹ duyệt để quản lý;
  tên miền riêng được duyệt cho qua thật như danh sách trắng theo bé.

Giới hạn thật: DNS chỉ thấy tên miền, không thấy đường dẫn nên không
chặn riêng `/shorts` mà vẫn mở youtube.com được, và không lọc theo
từng kênh vì mọi kênh chung tên miền youtube.com. Muốn bé chỉ xem
kênh đã duyệt, dùng app **YouTube Kids** hoặc tài khoản Google giám
sát (Supervised) của bé kết hợp phần mềm này.

### Điều khiển từ xa ngoài nhà

Khuyên dùng **Tailscale** (miễn phí cho gia đình): cài trên laptop và
điện thoại bố mẹ, đăng nhập cùng một tài khoản, mở
`http://<địa chỉ 100.x của laptop>:8795/` ở bất cứ đâu. Mục
**Điều khiển từ xa** hiện địa chỉ Tailscale và nút kiểm tra kết nối.
Cloudflare Tunnel/WireGuard dùng được nếu bố mẹ tự cấu hình tên miền;
phần mềm không tự đăng ký tài khoản/dịch vụ cho gia đình.

An toàn bắt buộc: **không mở cổng modem** (port forwarding) trỏ thẳng
vào phần mềm; đổi mật khẩu quản trị mặc định `***-*-20**` thành mật
khẩu mạnh ít nhất 10 ký tự có chữ và số — còn mật khẩu mặc định thì
đăng nhập từ xa bị chặn; sai mật khẩu 5 lần khoá đăng nhập 15 phút;
mọi lần đăng nhập (trong nhà/từ xa, đúng/sai) ghi nhật ký, đăng nhập
từ xa thành công có thông báo cho bố mẹ nếu đã cấu hình Telegram/email.

### Trợ lý Thơm AI

Mục **Trợ lý Thơm AI**: hỏi "Tuần này bé xem gì nhiều nhất?", "Có
thiết bị lạ nào không?", "Gợi ý lịch cho bé", "Khách còn hạn không?".
Mặc định trả lời **offline** bằng dữ liệu trên laptop, không gửi dữ
liệu trẻ em đi đâu. Gemini là tuỳ chọn: bố mẹ tự bật, tự nhập API key
(lưu mã hoá local, lấy key tại aistudio.google.com/apikey); chỉ khi
bấm **Hỏi Gemini** phần mềm mới gửi câu hỏi + tóm tắt số liệu lên
Google. Tắt Gemini là không gửi gì cả.

Giới hạn v0.6: chưa kiểm chứng trên Windows/modem/thiết bị thật của
gia đình; cắt mạng khách tự động phụ thuộc modem Viettel như các bản
trước (có hướng dẫn thủ công); giới hạn phút video cần agent Android.

## Bản quyền, cập nhật, sao lưu mã hoá (v0.7 — giai đoạn cuối)

### Dùng thử và gói cước

- **Dùng thử 30 ngày đầy đủ tính năng** từ lần chạy đầu bản v0.7, thêm
  **5 ngày ân hạn** nhắc gia hạn.
- Gói cước: **3 tháng / 6 tháng / 1 năm / vĩnh viễn** (gồm cập nhật).
  Giá đang hiển thị là **giá gợi ý** (100.000 / 150.000 / 200.000 /
  1.000.000 ₫), sửa được trong mục Bản quyền, chờ chốt giá chính thức.
- **Key gắn một máy** (theo mã máy hiện trong mục Bản quyền), được
  **chuyển máy một lần**, có thể **thu hồi** qua danh sách thu hồi ký số.
- Hết hạn qua ân hạn: **khóa tính năng quản lý** của bố mẹ, nhưng thiết
  bị của bé **không bị khóa cứng thêm** — vẫn theo lịch hiện tại, trang
  bé hiện thông báo hết hạn và **mã PIN bố mẹ vẫn mở khóa được**.
  Kích hoạt key mới mở lại quản lý ngay.

### Kích hoạt và cấp key

Khách hàng: mục **Bản quyền** → dán chuỗi key (hoặc nội dung file bản
quyền, hoặc chuỗi quét từ mã QR) → **Kích hoạt**. Key sai máy sẽ báo mã
máy của key và mã máy hiện tại để liên hệ chuyển máy.

Quản trị bán hàng (chỉ tài khoản quản trị gốc): nhập mật khẩu quản trị
(bản DEV: mật khẩu mặc định dạng `***-*-20**`), tên khách, gói, mã máy
của khách → **Cấp key + ghi doanh thu**. Key hiện dạng chuỗi, tải file
bản quyền và mã QR để gửi khách. Mục **Khách hàng & doanh thu** có sổ
bán hàng, thống kê theo gói/tháng, nhắc sắp hết hạn 30 ngày, phiếu thu
in được và xuất CSV.

> **Khóa ký DEV:** bản v0.7 dùng khóa ký DEV. **Bắt buộc đổi khóa chính
> thức trước khi bán** (xem `RELEASE.md`): chạy
> `go run ./cmd/keysetup -label PRODUCTION` bằng mật khẩu thật rồi build
> lại; key DEV cấp trước đó sẽ hết hiệu lực.

### Cập nhật

- **Kiểm tra bản mới qua URL**: mục Cập nhật & sao lưu mã hoá → điền URL
  manifest do Phùng tự đặt (mặc định để trống, phần mềm **không tự đăng
  ký máy chủ**, URL trống thì không gọi mạng) → **Kiểm tra cập nhật
  ngay**, hoặc bật tự kiểm tra 24 giờ/lần. Có bản mới phần mềm thông
  báo kèm link tải; danh sách thu hồi và gói quy tắc trong manifest
  được xác minh chữ ký rồi áp dụng.
- **Gói quy tắc lọc/lịch gợi ý ký số qua file/USB**: quản trị xuất gói
  (mục Cập nhật → Xuất gói quy tắc ký số), máy khách nạp file; gói bị
  sửa/sai chữ ký bị từ chối. Tên miền bổ sung gộp vào nhóm lọc tương
  ứng, không xoá quy tắc bố mẹ tự thêm.
- **Máy chủ mẫu** kèm theo trong thư mục `server/` của mã nguồn
  (manifest + thu hồi + quy tắc qua HTTPS), triển khai khi có máy chủ/
  tên miền — xem `server/README.md`.

### Sao lưu cấu hình mã hoá

Mục Cập nhật & sao lưu mã hoá → đặt **mật khẩu sao lưu** (bố mẹ tự đặt,
ít nhất 6 ký tự) → **Sao lưu mã hoá**: tải file chứa toàn bộ cấu hình
(kể cả key đã cấp) đã mã hoá AES-GCM. Đặt **nhắc sao lưu mỗi N ngày**
để phần mềm nhắc khi đến hạn. Khôi phục: chọn file + nhập đúng mật khẩu
sao lưu. File sao lưu giữ kín như mật khẩu; quên mật khẩu sao lưu thì
không khôi phục được.

### Giới hạn trước khi bán (v0.7)

Chưa kiểm chứng trên Windows/modem Viettel/thiết bị thật của gia đình;
agent Android chưa build APK sẵn (cần Android Studio/SDK); cắt mạng
modem tự động là khung chờ kiểm chứng đúng model. Trước khi bán phải:
chốt giá chính thức, đổi khóa ký chính thức bằng mật khẩu thật, cân
nhắc chứng thư ký số (script `scripts/sign-windows.ps1` sẵn, chờ chứng
thư), tạo repo GitHub riêng tư `quangdev-kids` để đẩy mã + Release.
Checklist đầy đủ trong `RELEASE.md`.

## Modem đa nhà mạng/đa hãng + trung tâm Wi-Fi trên laptop (v0.8)

### Chọn hồ sơ modem

Mục **📶 Trung tâm Wi-Fi trên laptop + modem đa hãng** → bấm **🔎 Tự nhận
diện modem**: phần mềm dò trang quản trị tại gateway nhà (cổng 80/443/8080),
đọc tiêu đề/Server để đoán hãng/model và gợi ý hồ sơ. Bố mẹ chọn hồ sơ khớp
nhãn dưới đáy modem, tự nhập IP + tài khoản/mật khẩu quản trị (lưu mã hoá
trên laptop, không hiện lại, không ghi log; phần mềm không thử mật khẩu mặc
định hàng loạt), bấm **Lưu cấu hình modem** rồi **Kiểm tra kết nối modem**.

Thư viện hồ sơ gồm nhà mạng Việt Nam: **Viettel** (ZTE F670Y/F680, Huawei
HG8145), **VNPT iGate** (GW040/GW240), **FPT** (G-97RG6M...), **MobiFone**,
**CMC**, **SCTV**; và hãng bán lẻ: **TP-Link Archer/Deco, ASUS, Xiaomi/Redmi,
Tenda, Mercusys, D-Link, Linksys, Netgear, MikroTik, UniFi, Aruba Instant
On**, kèm hồ sơ Khác. Mỗi hồ sơ có IP quản trị gợi ý (Xiaomi 192.168.31.1,
MikroTik 192.168.88.1, TP-Link/Tenda/D-Link 192.168.0.1, còn lại thường
192.168.1.1), đường dẫn menu lọc MAC/đổi DNS/danh sách thiết bị/lịch
Wi-Fi/Wi-Fi khách/QoS/khởi động lại và hướng dẫn thủ công tiếng Việt.

**Mức hỗ trợ:** họ modem có adapter tự động (đăng nhập, cắt/mở MAC, đổi DNS,
đọc client, điều khiển Wi-Fi) đều ghi **"khung chờ kiểm chứng trên modem
thật"** vì chưa thử trên từng model/firmware; UniFi/Aruba/CMC/SCTV/Khác là
hướng dẫn thủ công. Adapter chỉ báo thành công khi modem xác nhận rõ ràng;
chưa khớp thì phần mềm hiện hướng dẫn thủ công từng bước, ghi nhật ký và luôn
có nút mở lại. Hãy **cắt thử một thiết bị của bé** rồi mở lại ngay để kiểm
chứng modem nhà mình.

### Điều khiển qua modem

- **Cắt/mở mạng theo MAC** thiết bị bé/khách (nút Cắt Wi-Fi/Mở Wi-Fi ở mục
  Thiết bị, tự cắt khi khóa/hết giờ nếu bật).
- **Đổi DNS modem** sang 1.1.1.3/1.0.0.3 lọc trang nhạy cảm cả nhà.
- **Thiết bị modem đang thấy**: danh sách client kèm băng tần/kênh/RSSI nếu
  modem cung cấp.
- **Bật/tắt từng băng tần 2.4/5GHz, Wi-Fi khách, đổi tên/mật khẩu Wi-Fi**
  (mật khẩu bố mẹ tự nhập, lưu mã hoá; đổi xong mọi thiết bị rớt mạng phải
  nối lại), **QoS ưu tiên băng thông theo MAC**, **khởi động lại modem**.
  Tắt radio/đổi SSID/khởi động lại đều phải xác nhận; mọi thao tác có nhật
  ký. Khôi phục: nối lại bằng tên/mật khẩu mới, hoặc cắm dây mạng vào modem
  vào trang quản trị đổi lại; quên hẳn thì reset modem theo nút cứng và cấu
  hình lại theo nhà mạng.
- **Lịch Wi-Fi giờ ngủ**: đặt giờ tắt/mở lại + băng tần; đến giờ phần mềm
  gửi lệnh qua hồ sơ modem, chưa tự động được sẽ ghi nhật ký + hướng dẫn.

### Trung tâm Wi-Fi trên laptop

Bấm **🔄 Cập nhật trung tâm Wi-Fi**: xem mạng laptop đang nối (SSID, băng
tần 2.4/5GHz, kênh, tín hiệu %, RSSI ước lượng, tốc độ liên kết, bảo mật —
Windows đọc qua netsh, Linux qua nmcli), quét các mạng xung quanh
(SSID/kênh/tín hiệu/bảo mật) và **gợi ý kênh ít nhiễu** (2.4GHz xét 1/6/11,
5GHz chọn kênh ít mạng nhất). Bấm **⏱ Đo tốc độ + latency**: đo tới modem,
tới internet và tải thử 1MB, lưu biểu đồ lịch sử đo.

Bảng **Thiết bị trong mạng** hợp nhất quét mạng gia đình + client modem:
online/offline, IP/MAC, băng tần/kênh/RSSI và nguồn số liệu, thời gian thấy
gần nhất, cảnh báo **tín hiệu yếu** (≤ -75 dBm) và **rớt mạng liên tục**
(≥6 lần/24 giờ). Giới hạn: băng tần/RSSI từng thiết bị chỉ có khi modem cung
cấp danh sách client; laptop dùng dây mạng hoặc hệ điều hành không cho đọc
Wi-Fi thì phần mềm ghi rõ, số liệu còn lại lấy từ quét mạng.

An toàn: chỉ quản lý mạng nhà bố mẹ khai báo; phần mềm không thử mật khẩu
Wi-Fi xung quanh, không phá sóng hay ngắt thiết bị người khác.
