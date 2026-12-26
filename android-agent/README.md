# QuangDev Kids — Android Agent v0.5

Ứng dụng chạy trên **điện thoại Android / Android TV của bé**, kết nối về máy chủ
QuangDev Kids trên laptop Windows của bố mẹ (`http://<IP laptop>:8795`) để:

- Khóa thiết bị theo lịch (hết giờ chơi, tới giờ ngủ) và khóa riêng từng ứng dụng
  bị cấm / hết hạn mức; ứng dụng danh sách trắng và gọi khẩn cấp vẫn dùng được.
- Báo cáo thời gian dùng từng ứng dụng hôm nay cho bố mẹ.
- Nhận lệnh khóa / mở khóa / tin nhắn từ bố mẹ; mở khóa offline bằng PIN bố mẹ.
- Phát hiện dấu hiệu lách: VPN đang bật, Private DNS tự đặt, MAC Wi-Fi, Wi-Fi hay 4G.
- Vị trí GPS **chỉ khi bố mẹ bật trên máy chủ và đã cấp quyền** (mặc định tắt);
  khi bật, app hiện rõ “Bố mẹ đang xem vị trí”.
- Chống gỡ bằng quyền Quản trị thiết bị (gỡ cần PIN bố mẹ).

> **Riêng tư:** không đọc tin nhắn, danh bạ, ảnh hay nội dung trong ứng dụng.
> Chỉ gửi tên gói ứng dụng + thời gian dùng + trạng thái mạng, và vị trí khi bật.
> Thông báo thường trực “QuangDev Kids đang bảo vệ thiết bị này” luôn hiện để
> bé và bố mẹ biết agent đang chạy — không chạy lén.

Yêu cầu thiết bị: Android 8.0 (API 26) trở lên; hỗ trợ Android TV (điều khiển
remote, chữ lớn).

---

## 1. Build APK bản thử

Môi trường viết mã nguồn này không có Java/Android SDK nên **chưa build sẵn APK**.
Trên máy có Android Studio, build như sau:

### Cách dễ nhất: Android Studio

1. Cài [Android Studio](https://developer.android.com/studio) (đã kèm JDK 17).
2. Mở Android Studio → **Open** → chọn thư mục `android-agent` này.
3. Chờ Gradle đồng bộ xong (lần đầu tự tải Gradle 8.7 + Android SDK 34;
   nếu thiếu SDK, mở **SDK Manager** cài **Android 14 (API 34)**).
4. Bấm **Build → Build App Bundle(s) / APK(s) → Build APK(s)**.
   APK nằm ở `app/build/outputs/apk/debug/app-debug.apk`.

### Cách dùng script

- Windows: chạy `build-apk.bat`
- Linux/macOS: chạy `./build-apk.sh`

Script tự kiểm tra `JAVA_HOME`, Android SDK (`ANDROID_HOME` / `local.properties`),
chạy `gradlew assembleDebug` và copy APK ra
`dist/QuangDevKids-Agent-v0.5-debug.apk`.

> **Lưu ý Gradle wrapper:** mã nguồn kèm `gradle/wrapper/gradle-wrapper.properties`
> (Gradle 8.7) và script `gradlew`/`gradlew.bat`, nhưng **chưa có
> `gradle-wrapper.jar`** (file nhị phân, cần Gradle/Android Studio tạo).
> Mở project bằng Android Studio một lần, hoặc chạy
> `gradle wrapper --gradle-version 8.7` trên máy đã cài Gradle, là đủ.
> Script build sẽ báo rõ nếu thiếu bước này.

APK bản thử ký bằng **debug key** (khóa thử của máy build): cài dùng thử trong
nhà thì được, **chưa lên CH Play**. Muốn phát hành chính thức cần tạo khóa ký
riêng (keystore), ký bản release và khai báo các quyền nhạy cảm với Google
(Usage Access, overlay, QUERY_ALL_PACKAGES, vị trí…).

## 2. Cài lên điện thoại / TV của bé

1. Copy file APK sang thiết bị (USB, Zalo, Drive, hoặc mở link tải trong nhà).
2. Mở file APK để cài. Android sẽ hỏi cho phép **cài ứng dụng từ nguồn không
   xác định** cho ứng dụng đang mở file (Files/Chrome…) → chọn **Cho phép**.
   - Android TV: **Cài đặt → Ứng dụng → Quyền truy cập đặc biệt → Cài ứng dụng
     không rõ nguồn gốc** → bật cho ứng dụng quản lý file, rồi mở APK bằng
     ứng dụng đó. Có thể copy APK qua USB.
3. Nếu Play Protect cảnh báo ứng dụng chưa rõ nguồn: chọn **Vẫn cài đặt**
   (đây là bản thử tự build trong nhà).

## 3. Ghép nối với máy chủ trên laptop

1. Trên laptop, mở QuangDev Kids, vào phần thiết bị của bé và **tạo mã ghép nối**
   (6–8 ký tự). Ghi lại **địa chỉ máy chủ**, ví dụ `192.168.1.10` hoặc
   `http://192.168.1.10:8795`.
2. Thiết bị của bé và laptop phải **cùng mạng Wi-Fi nhà**.
3. Mở **QuangDev Kids** trên thiết bị của bé → nhập địa chỉ máy chủ + mã ghép nối
   + tên thiết bị (ví dụ “Điện thoại của bé”, “TV phòng khách”) → **Ghép nối**.
   - Không nhập cổng thì app tự dùng cổng `8795`.
   - Nếu bố mẹ quét mã QR bằng app camera và mở link dạng
     `quangdevkids://pair?server=...&code=...`, app tự điền sẵn hai ô.
     Cũng có nút **Dán nội dung QR đã sao chép**.

Token ghép nối được lưu mã hóa (EncryptedSharedPreferences) trên thiết bị.

## 4. Cấp quyền từng bước (rất quan trọng)

Sau khi ghép nối, màn hình chính hiện danh sách quyền với dấu ✓ khi đã xong.
Bố mẹ bấm từng nút, bật quyền trong Cài đặt rồi quay lại app:

1. **Hiển thị trên ứng dụng khác** — để hiện màn hình khóa đè lên ứng dụng khác.
2. **Truy cập dữ liệu sử dụng (Usage Access)** — để biết ứng dụng nào đang mở và
   đã dùng bao lâu. Trong Cài đặt tìm “QuangDev Kids” → bật
   “Cho phép truy cập dữ liệu sử dụng”. Trên TV: Cài đặt → Ứng dụng →
   Quyền truy cập đặc biệt → Truy cập dữ liệu sử dụng.
3. **Quản trị thiết bị** — chống gỡ ứng dụng khi chưa nhập PIN bố mẹ.
4. **Thông báo** (Android 13+) — hiện trạng thái bảo vệ và tin nhắn bố mẹ.
5. **Vị trí** — chỉ cấp nếu bố mẹ muốn bật xem vị trí trên máy chủ. Mặc định tắt;
   cấp quyền mà máy chủ chưa bật thì app vẫn không gửi vị trí.
6. **Tắt tối ưu pin cho QuangDev Kids** — tránh hệ thống giết dịch vụ nền làm
   khóa sai giờ. Một số hãng (Xiaomi, Oppo, Vivo…) còn có mục “Tự khởi động /
   Autostart” và “Chạy nền” riêng: hãy bật cho QuangDev Kids trong Cài đặt hãng.

Thiếu quyền 1–2 thì khóa/giới hạn ứng dụng không hoạt động đầy đủ (app sẽ ghi rõ
quyền nào chưa cấp ngay trên màn hình chính).

## 5. Cách hoạt động hằng ngày

- Agent đồng bộ với máy chủ **mỗi 60 giây** và ngay khi bé đổi ứng dụng;
  kiểm tra ứng dụng tiền cảnh mỗi 2 giây để khóa kịp thời.
- Hết giờ / tới giờ ngủ / ứng dụng bị cấm hoặc hết hạn mức → hiện màn hình khóa
  kèm lý do và thời gian còn lại. **Bố mẹ nhập PIN** trên bàn phím số để mở tạm
  15 phút (kiểm tra PIN offline, không cần mạng).
- Ứng dụng **danh sách trắng** (học tập…) và **gọi khẩn cấp** không bị khóa.
  Cài đặt hệ thống chỉ mở sau khi nhập PIN (nút trên màn hình khóa).
- Mất mạng/máy chủ tắt: giữ nguyên trạng thái khóa gần nhất, PIN vẫn mở được.

## 6. Gỡ ứng dụng (cần PIN bố mẹ)

Mở QuangDev Kids → **Gỡ ứng dụng (cần PIN bố mẹ)** → nhập PIN → app tắt quản trị
thiết bị và mở trang gỡ. Đừng gỡ bằng cách tắt quản trị thủ công trong Cài đặt
trừ khi quên PIN (khi đó: Cài đặt → Bảo mật → Ứng dụng quản trị thiết bị →
tắt QuangDev Kids → gỡ như thường).

### Giới hạn chống gỡ — đọc kỹ

QuangDev Kids dùng quyền **Quản trị thiết bị (Device Admin)**, **không phải
Device Owner**, nên **không chống gỡ tuyệt đối**: người rành kỹ thuật vẫn tắt
được quản trị trong Cài đặt rồi gỡ, hoặc đặt lại máy (factory reset).
Đây là mức phù hợp cho đa số gia đình và minh bạch với bé.

**Nâng cấp Device Owner (chỉ bố mẹ rành kỹ thuật):** khóa cứng hơn nhiều
(không tắt quản trị/gỡ được, có thể chặn factory reset tùy cấu hình), nhưng
phải thực hiện khi máy **chưa có tài khoản** (thường là máy mới/đã đặt lại) và
gỡ Device Owner phức tạp hơn. Các bước cơ bản qua adb:

```text
adb install QuangDevKids-Agent-v0.5-debug.apk
adb shell dpm set-device-owner com.quangdev.kids.agent/.QdkDeviceAdminReceiver
```

Kiểm tra: `adb shell dumpsys device_policy | grep -i owner`.
Gỡ Device Owner khi cần (máy thử nghiệm): mở app gỡ bằng PIN trước; nếu không
được, dùng `adb shell dpm remove-active-admin com.quangdev.kids.agent/.QdkDeviceAdminReceiver`
(chỉ gỡ được khi app cho phép) hoặc đặt lại máy. Hãy thử trên máy phụ trước khi
làm trên máy chính của bé.

## 7. Giao thức máy chủ (cho người phát triển)

- `POST /api/agent/pair` — body `{code, name, platform: "android"|"android-tv",
  model, app_version, mac}` → `{agent_id, token, kid_id, kid_name}`.
  Token lưu EncryptedSharedPreferences, gửi header `X-Agent-Token` mọi lần sau.
- `POST /api/agent/sync` — body `{battery, vpn, dns, mac,
  network_type: "wifi"|"cellular"|"ethernet"|"none", foreground_package,
  usage: [{package, name, sec_today}], location: {lat, lng, acc} | null}` →
  `{locked, lock_reason, remain_min, limit_min, used_min, pin_hash,
  location_enabled, app_rules: [{package, name,
  mode: "gioi-han"|"cam"|"trang", limit_min, used_min, blocked}],
  commands: [{action: "lock"|"unlock"|"message", note}], server_time}`.
- PIN offline: `pin_hash = hex(sha256("quangdev-kids:" + PIN))`.
- Giả định: máy chủ xóa lệnh khỏi hàng đợi sau khi đã gửi trong một lần sync
  (nếu gửi lại, lệnh `message` sẽ hiện lại; `lock`/`unlock` lặp lại vô hại).

Kỹ thuật: Kotlin, minSdk 26, targetSdk 34, Gradle Kotlin DSL, chỉ một thư viện
AndroidX (security-crypto cho EncryptedSharedPreferences), còn lại dùng
HttpURLConnection + org.json. Giao diện dựng bằng code, chữ lớn + focus điều
khiển trên Android TV (leanback launcher).

## 8. Cấu trúc mã nguồn

```text
android-agent/
├── build-apk.bat / build-apk.sh   Script build APK bản thử
├── gradlew / gradlew.bat          Wrapper launcher (cần wrapper jar, xem mục 1)
├── settings.gradle.kts, build.gradle.kts, gradle.properties
├── gradle/wrapper/gradle-wrapper.properties
└── app/
    ├── build.gradle.kts
    └── src/main/
        ├── AndroidManifest.xml
        ├── java/com/quangdev/kids/agent/
        │   ├── MainActivity.kt        Trạng thái + cấp quyền từng bước + gỡ bằng PIN
        │   ├── PairActivity.kt        Ghép nối + link QR quangdevkids://pair
        │   ├── LockActivity.kt        Màn hình khóa + bàn phím PIN (TV remote)
        │   ├── AgentService.kt        Foreground service: sync 60s + thực thi khóa
        │   ├── ApiClient.kt           HTTP client /api/agent/pair, /api/agent/sync
        │   ├── Prefs.kt               EncryptedSharedPreferences + trạng thái
        │   ├── PinHelper.kt           Băm/kiểm tra PIN offline
        │   ├── UsageHelper.kt         UsageStatsManager (giới hạn từng ứng dụng)
        │   ├── NetInfo.kt             VPN / Private DNS / MAC / loại mạng / pin
        │   ├── LocationHelper.kt      GPS khi bố mẹ bật + đã cấp quyền
        │   ├── QdkDeviceAdminReceiver.kt  Quản trị thiết bị chống gỡ
        │   ├── BootReceiver.kt        Tự chạy sau khi khởi động máy
        │   └── Ui.kt                  Dựng giao diện, chữ lớn cho TV
        └── res/                       Icon khiên navy, banner TV, strings, xml
```

## 9. Giới hạn bản v0.5

- Chưa build/kiểm chứng trên thiết bị thật trong môi trường viết mã (không có
  Java/Android SDK); cần build thử bằng Android Studio và chạy thử trên
  điện thoại + TV thật, đặc biệt: màn hình khóa overlay, Usage Access trên
  từng hãng máy, tự khởi động sau reboot, tối ưu pin của hãng.
- Chưa lên CH Play; APK ký debug key. Lên CH Play cần khóa ký chính thức và
  khai báo quyền nhạy cảm (có thể phải bỏ `QUERY_ALL_PACKAGES`).
- MAC Wi-Fi trên Android đời mới thường bị che/ngẫu nhiên theo mạng: máy chủ
  nên nhận diện thiết bị bằng token, MAC chỉ để tham khảo/cắt mạng modem nếu khớp.
- Kết nối máy chủ qua HTTP trong mạng nhà (chưa mã hóa đường truyền); chỉ dùng
  trong Wi-Fi gia đình tin cậy. Nếu máy chủ có HTTPS sau này, tắt cleartext
  trong `res/xml/network_security_config.xml`.
- iPhone không dùng bản này (Apple không cho khóa ứng dụng kiểu này ngoài
  Screen Time/Family Sharing).
