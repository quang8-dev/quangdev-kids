package main

import _ "embed"

//go:embed assets/icon.png
var iconPNG []byte

const manifestJSON = `{
  "name": "QuangDev Kids",
  "short_name": "QuangDev Kids",
  "description": "Quản lý con cái xem TV, điện thoại: kế hoạch, hẹn giờ, nhắc nhở, khóa thiết bị",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#0b1e3a",
  "theme_color": "#0b1e3a",
  "icons": [{"src": "/icon.png", "sizes": "512x512", "type": "image/png"}]
}`

// Giao diện dùng chung đa nền tảng:
//   - Laptop Windows: máy chủ trung tâm + trang bố mẹ.
//   - Android TV / webOS TV (LG): trình duyệt TV, chữ lớn, điều khiển remote
//     bằng phím mũi tên + OK (focus rõ, Enter = bấm).
//   - Điện thoại Android/iPhone: cảm ứng, cài như PWA (manifest + biểu tượng).
const sharedCSS = `
*{box-sizing:border-box}body{margin:0;font-family:system-ui,'Segoe UI',Roboto,Arial,sans-serif;background:#0b1e3a;color:#eef4ff}
header{background:#10294f;padding:14px 20px;display:flex;gap:14px;align-items:center;flex-wrap:wrap;border-bottom:3px solid #f5b301}
header img{width:52px;height:52px;border-radius:50%;object-fit:cover}
h1{font-size:26px;margin:0}.sub{color:#bcd2f5;font-size:14px}
main{max-width:1180px;margin:0 auto;padding:18px}
.card{background:#122c55;border:1px solid #27497e;border-radius:14px;padding:16px;margin:0 0 16px}
.card h2{margin:0 0 12px;font-size:20px;color:#ffd75e}
button{background:#1d4ed8;color:#fff;border:0;border-radius:10px;padding:12px 18px;font-size:16px;cursor:pointer;min-height:48px}
button.warn{background:#b91c1c}button.ok{background:#15803d}button.ghost{background:#27497e}
button:focus,a:focus,input:focus,select:focus,textarea:focus{outline:4px solid #f5b301;outline-offset:2px}
input,select,textarea{background:#0b1e3a;color:#fff;border:1px solid #3b5f96;border-radius:10px;padding:12px;font-size:16px;min-height:48px}
label{display:block;margin:8px 0 4px;color:#bcd2f5}
.row{display:flex;gap:10px;flex-wrap:wrap;align-items:end}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:14px}
.kid{border-left:8px solid #1d4ed8;background:#0f2650;border-radius:12px;padding:14px}
.big{font-size:40px;font-weight:800}
table{width:100%;border-collapse:collapse}td,th{border-bottom:1px solid #27497e;padding:8px;text-align:left}
.muted{color:#bcd2f5}.bad{color:#fca5a5}.good{color:#86efac}
@media (min-width:1600px){body{font-size:20px}h1{font-size:34px}button,input,select{font-size:20px;min-height:60px}.big{font-size:56px}}
@media (max-width:640px){main{padding:10px}.big{font-size:32px}button{width:100%}input,select{width:100%}}
`

const remoteJS = `
// Điều khiển remote TV: mũi tên di chuyển focus, OK/Enter bấm.
document.addEventListener('keydown',function(e){
  if(!['ArrowUp','ArrowDown','ArrowLeft','ArrowRight'].includes(e.key))return;
  var els=[].slice.call(document.querySelectorAll('button,input,select,a[href]')).filter(function(el){return el.offsetParent!==null});
  if(!els.length)return;
  var cur=document.activeElement,i=els.indexOf(cur);
  if(i<0){els[0].focus();e.preventDefault();return}
  var r=cur.getBoundingClientRect(),best=null,bestScore=1e18;
  els.forEach(function(el){if(el===cur)return;var q=el.getBoundingClientRect();
    var dx=q.left+q.width/2-(r.left+r.width/2),dy=q.top+q.height/2-(r.top+r.height/2);
    var ok=(e.key==='ArrowRight'&&dx>10)||(e.key==='ArrowLeft'&&dx<-10)||(e.key==='ArrowDown'&&dy>10)||(e.key==='ArrowUp'&&dy<-10);
    if(!ok)return;var score=Math.abs(dx)+Math.abs(dy)*2;
    if(score<bestScore){bestScore=score;best=el}});
  if(best){best.focus();best.scrollIntoView({block:'nearest'});e.preventDefault()}
});
`

const parentHTML = `<!DOCTYPE html><html lang="vi"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>QuangDev Kids — Bố mẹ</title>
<link rel="manifest" href="/manifest.json"><link rel="icon" href="/icon.png">
<meta name="theme-color" content="#0b1e3a"><meta name="apple-mobile-web-app-capable" content="yes">
<style>` + sharedCSS + `</style></head><body>
<header><img src="/icon.png" alt="Thơm AI"><div><h1>QuangDev Kids</h1>
<div class="sub">Quản lý con cái xem TV, điện thoại · kế hoạch · hẹn giờ · nhắc nhở · khóa thiết bị · v` + version + `</div></div></header>
<main>
<section class="card" id="loginBox"><h2>Đăng nhập bố mẹ</h2>
<label>Tên đăng nhập (để trống = quản trị gốc)</label><input id="username" autocomplete="username" placeholder="admin / bo / me / ong-ba">
<label>Mật khẩu</label><input id="pw" type="password" autocomplete="current-password">
<div class="row" style="margin-top:10px"><button onclick="login()">Đăng nhập</button></div>
<p class="muted">Mật khẩu mặc định theo quy ước năm viết phần mềm (xem hướng dẫn, dạng ***-*-20**). Đổi trong mục Cài đặt.</p></section>

<div id="app" style="display:none">
<section class="card"><h2>Các bé hôm nay</h2><div class="grid" id="kids"></div>
<div class="row"><button onclick="showKidForm()">+ Thêm bé</button>
<button class="ghost" onclick="load()">Làm mới</button>
<button class="warn" onclick="shutdownApp()">Thoát hẳn phần mềm</button></div></section>

<section class="card" id="kidForm" style="display:none"><h2>Thêm / sửa bé</h2>
<input type="hidden" id="kidId">
<div class="row"><div><label>Tên bé</label><input id="kidName"></div>
<div><label>Tuổi</label><input id="kidAge" type="number" min="1" max="18" value="7"></div>
<div><label>Màu</label><input id="kidColor" type="color" value="#1d4ed8"></div></div>
<p class="muted">Kế hoạch mặc định: ngày thường chơi 16:00–20:30, tối đa 60 phút, ngủ 21:00; cuối tuần 08:00–21:00, tối đa 120 phút, ngủ 21:30. Sửa chi tiết từng ngày ở bảng dưới khi sửa bé.</p>
<div id="planTable"></div>
<div class="row"><button class="ok" onclick="saveKid()">Lưu bé</button></div></section>

<section class="card"><h2>Thiết bị của bé</h2>
<p class="muted">Trang bé mở trên điện thoại/TV bằng địa chỉ <b>http://&lt;IP laptop&gt;:8795/be/&lt;mã thiết bị&gt;</b>.
Chỉ khai báo thiết bị của bé — <span class="bad">không thêm nhầm thiết bị người lớn/camera</span> vì cắt mạng theo MAC.</p>
<div id="devices"></div>
<div class="row">
<div><label>Bé</label><select id="devKid"></select></div>
<div><label>Tên thiết bị</label><input id="devName" placeholder="TV phòng khách"></div>
<div><label>Loại</label><select id="devKind"><option value="tv">TV</option><option value="dien-thoai">Điện thoại</option>
<option value="may-tinh-bang">Máy tính bảng</option><option value="may-tinh">Máy tính</option></select></div>
<div><label>Địa chỉ MAC (để cắt Wi-Fi)</label><input id="devMAC" placeholder="AA:BB:CC:DD:EE:FF"></div>
<div><label>IP (nếu biết)</label><input id="devIP" placeholder="192.168.1.50"></div>
<button class="ok" onclick="saveDevice()">Thêm thiết bị</button></div></section>

<section class="card"><h2>Xin thêm giờ</h2><div id="requests"></div></section>



<section class="card"><h2>📡 Quét mạng gia đình — thiết bị đang online</h2>
<p class="muted">Quét <b>chỉ mạng nhà</b> để biết thiết bị nào đang online: IP, MAC, hãng và loại thiết bị <b>đoán</b>
theo MAC/tên máy/cổng mở (không chắc 100%). Lưu thiết bị kèm tên, ghi chú, gán cho bé/người nhà/khách,
đánh dấu tin cậy; thiết bị lạ mới xuất hiện sẽ cảnh báo ở đây. Phần mềm không quét ra internet,
không thử đăng nhập thiết bị.</p>
<div id="netAlerts"></div>
<div class="row">
<div><label>Dải mạng (để trống = tự nhận từ laptop)</label><input id="scanRange" placeholder="192.168.1.0/24"></div>
<div><label>Tự quét mỗi (phút)</label><input id="scanInterval" type="number" min="1" max="1440" value="5" style="width:110px"></div>
<label><input type="checkbox" id="scanAuto"> Tự quét định kỳ</label>
<button class="ok" onclick="saveScanConfig()">Lưu cấu hình quét</button>
<button onclick="startScan()">🔍 Quét ngay</button></div>
<div id="scanStatus"></div>
<div class="row">
<div><label>Tìm thiết bị</label><input id="netSearch" placeholder="Tên, IP, MAC, hãng, ghi chú..." oninput="renderNetwork()"></div>
<div><label>Lọc</label><select id="netFilter" onchange="renderNetwork()">
<option value="">Tất cả</option><option value="online">Đang online</option><option value="offline">Offline</option>
<option value="be">Của bé</option><option value="nguoi-nha">Người nhà</option><option value="khach">Khách</option>
<option value="chua-ro">Chưa rõ/chưa lưu</option><option value="trusted">Tin cậy</option></select></div>
<div><label>Sắp xếp</label><select id="netSort" onchange="renderNetwork()">
<option value="online">Online trước</option><option value="seen">Mới thấy nhất</option>
<option value="name">Tên A–Z</option><option value="ip">Địa chỉ IP</option></select></div>
<button class="ghost" onclick="load()">Làm mới danh sách</button></div>
<div id="netDevices"></div>
<h3>📊 Thiết bị đang sử dụng gì (qua DNS lọc)</h3>
<p class="muted">Chỉ thấy <b>tên miền/nhóm nội dung</b> của thiết bị trỏ DNS về laptop này, khi bố mẹ bật
"Ghi cả truy cập hợp lệ" trong mục Chặn trang nhạy cảm (mặc định tắt vì quyền riêng tư; nhật ký chỉ lưu
trên laptop, xoá được, tối đa 2000 dòng). Không thấy nội dung bên trong HTTPS, không thấy thiết bị không
dùng DNS của phần mềm; băng thông từng thiết bị cần modem hỗ trợ nên phần mềm không hứa số liệu đó.</p>
<div id="usageList"></div>
<div class="row"><button class="ghost" onclick="clearBlockLog()">Xoá nhật ký sử dụng/chặn</button></div>
</section>

<section class="card"><h2>🛡️ Chặn trang nhạy cảm</h2>
<p class="muted">Thiết bị của bé đặt <b>DNS về IP laptop này</b> là được lọc: trang người lớn, cờ bạc, lừa đảo/mã độc bị chặn,
tìm kiếm Google/Bing/YouTube bật SafeSearch bắt buộc. Truy cập hợp lệ qua DNS an toàn Cloudflare for Families (1.1.1.3).
Laptop cần bật; đặt thêm DNS phụ 1.1.1.3 trên thiết bị bé để khi laptop tắt vẫn vào mạng được (khi đó chỉ còn lớp lọc của Cloudflare).</p>
<div id="dnsStatus"></div>
<div class="row">
<label><input type="checkbox" id="fEnabled"> Bật bộ lọc DNS</label>
<div><label>Cổng DNS</label><input id="fPort" type="number" value="53" style="width:110px"></div>
<div><label>Cổng dự phòng</label><input id="fFallback" type="number" value="5353" style="width:110px"></div>
<div><label>DNS thượng nguồn an toàn</label><input id="fUpstream" value="1.1.1.3, 1.0.0.3"></div>
<label><input type="checkbox" id="fSafeSearch"> SafeSearch bắt buộc</label>
<label><input type="checkbox" id="fLogAllowed"> Ghi cả truy cập hợp lệ (mặc định tắt, chỉ ghi trang bị chặn)</label>
<button class="ok" onclick="saveFilter()">Lưu + khởi động lại bộ lọc</button></div>
<h3>Nhóm nội dung chặn theo bé</h3><div id="filterCats"></div>
<h3>Thiết lập riêng theo thiết bị (không bắt buộc)</h3>
<div class="row"><div><label>Thiết bị</label><select id="fDevice"></select></div>
<button class="ghost" onclick="renderDeviceCats()">Xem nhóm của thiết bị</button>
<button class="ghost" onclick="deviceFollowKid()">Cho thiết bị theo bé</button></div>
<div id="deviceCats"></div>
<h3>Danh sách riêng của bố mẹ</h3>
<div class="grid">
<div><label>🚫 Cấm riêng (mỗi dòng một tên miền)</label>
<div id="blockList"></div>
<div class="row"><input id="blockDomain" placeholder="trangcanchan.com"><button class="warn" onclick="addList('block')">Cấm trang này</button></div>
<textarea id="blockImport" rows="3" style="width:100%" placeholder="Dán nhiều tên miền để nhập, mỗi dòng một trang"></textarea>
<div class="row"><button class="ghost" onclick="importList('block')">Nhập danh sách cấm</button>
<button class="ghost" onclick="exportList('block')">Xuất danh sách cấm</button></div></div>
<div><label>✅ Danh sách trắng — trang học tập, không bao giờ chặn (ưu tiên cao nhất)</label>
<div id="whiteList"></div>
<div class="row"><input id="whiteDomain" placeholder="hoctap.example.vn"><button class="ok" onclick="addList('white')">Cho qua luôn</button></div>
<textarea id="whiteImport" rows="3" style="width:100%" placeholder="Dán nhiều tên miền để nhập, mỗi dòng một trang"></textarea>
<div class="row"><button class="ghost" onclick="importList('white')">Nhập danh sách trắng</button>
<button class="ghost" onclick="exportList('white')">Xuất danh sách trắng</button></div></div>
</div>
<h3>Kiểm tra thử một trang</h3>
<div class="row"><div><label>Tên miền</label><input id="testDomain" placeholder="facebook.com"></div>
<div><label>Theo bé</label><select id="testKid"></select></div>
<button onclick="testDomain()">Kiểm tra</button></div>
<div id="testResult"></div>
<h3>Nhật ký chặn (lưu trên máy này, tối đa 500 dòng)</h3>
<div id="blockLog"></div>
<div class="row"><button class="ghost" onclick="clearBlockLog()">Xoá nhật ký chặn</button></div>
<p class="muted">Giới hạn: bé dùng VPN hoặc ứng dụng nhắn tin mã hoá thì lọc DNS không thấy nội dung bên trong;
phần đó xử lý bằng app agent Android ở giai đoạn sau. Cách áp dụng từng thiết bị (Android/iPhone/Android TV/webOS)
và cách chặn cả nhà qua modem Viettel xem trong hướng dẫn.</p></section>

<section class="card"><h2>📱 Agent Android / Android TV — khóa cứng thiết bị của bé</h2>
<p class="muted">Cài app <b>QuangDev Kids Agent</b> trên điện thoại/Android TV của bé rồi ghép nối bằng mã bên dưới:
agent khóa toàn thiết bị khi hết giờ/vi phạm/bố mẹ khóa, giới hạn từng ứng dụng, chống gỡ bằng PIN bố mẹ,
cảnh báo khi bé bật VPN/đổi DNS/đổi MAC/dùng mạng di động, và vị trí GPS + vùng an toàn <b>chỉ khi bố mẹ bật</b> (mặc định tắt).
Chỉ cài trên thiết bị của bé do bố mẹ quản lý; agent hiện thông báo thường trực trên thiết bị.
<b>iPhone và TV webOS không có agent khóa cứng</b> (giới hạn của hãng) — vẫn dùng trang bé + cắt Wi-Fi + lọc DNS.
Mã nguồn app nằm trong thư mục <b>android-agent/</b> kèm hướng dẫn build APK (bản thử, chưa lên CH Play).</p>
<div class="row"><div><label>Bé</label><select id="agentKid"></select></div>
<button class="ok" onclick="makePairCode()">Tạo mã ghép nối (10 phút)</button></div>
<div id="pairResult"></div>
<h3>Thiết bị agent đã ghép</h3><div id="agents"></div>
<h3>Cảnh báo lách / sự kiện agent</h3><div id="agentAlerts"></div>
<h3>Giới hạn từng ứng dụng</h3>
<div class="row"><div><label>Bé</label><select id="ruleKid"></select></div>
<div><label>Tên gói ứng dụng</label><input id="rulePkg" placeholder="com.google.android.youtube"></div>
<div><label>Tên hiển thị</label><input id="ruleName" placeholder="YouTube"></div>
<div><label>Chế độ</label><select id="ruleMode"><option value="gioi-han">Giới hạn phút/ngày</option>
<option value="cam">Cấm hẳn</option><option value="trang">Danh sách trắng (không khóa)</option></select></div>
<div><label>Phút/ngày</label><input id="ruleLimit" type="number" min="1" max="600" value="30" style="width:90px"></div>
<button class="ok" onclick="saveAppRule()">Lưu quy tắc</button></div>
<p class="muted">Gói phổ biến: YouTube <b>com.google.android.youtube</b> · TikTok <b>com.zhiliaoapp.musically</b> ·
Roblox <b>com.roblox.client</b> · Liên Quân <b>com.garena.game.kgvn</b> · Duolingo <b>com.duolingo</b> (đưa vào danh sách trắng).</p>
<div id="appRules"></div><div id="appUsage"></div>
<h3>Vị trí & vùng an toàn</h3>
<p class="muted">Bật xem vị trí cho từng thiết bị ở danh sách trên. Thêm vùng an toàn bằng toạ độ (lấy từ Google Maps: bấm giữ điểm → hiện toạ độ).</p>
<div id="agentMap"></div>
<div class="row"><div><label>Bé</label><select id="zoneKid"></select></div>
<div><label>Tên vùng</label><input id="zoneName" placeholder="Nhà / Trường"></div>
<div><label>Vĩ độ</label><input id="zoneLat" placeholder="21.0285" style="width:110px"></div>
<div><label>Kinh độ</label><input id="zoneLng" placeholder="105.8542" style="width:110px"></div>
<div><label>Bán kính (m)</label><input id="zoneRadius" type="number" min="50" max="5000" value="200" style="width:90px"></div>
<button class="ok" onclick="saveZone()">Thêm vùng</button></div>
<div id="zones"></div></section>

<section class="card"><h2>📶 Trung tâm Wi-Fi trên laptop + modem đa hãng (v0.8)</h2>
<p class="muted">Quản lý trực tiếp trên laptop: mạng Wi-Fi đang nối, mạng xung quanh gợi ý kênh ít nhiễu,
đo tốc độ/latency, trạng thái Wi-Fi từng thiết bị. Modem: thư viện hồ sơ nhà mạng
(Viettel/VNPT/FPT/MobiFone/CMC/SCTV) và hãng (TP-Link, ASUS, Xiaomi, Tenda, Mercusys, D-Link,
Linksys, Netgear, MikroTik, UniFi, Aruba). Chỉ cắt mạng thiết bị bé/khách theo MAC;
tắt Wi-Fi toàn nhà, đổi tên/mật khẩu, khởi động lại modem đều phải xác nhận.
Mật khẩu modem/Wi-Fi lưu mã hoá trên máy này, không hiện lại, không ghi log.</p>
<div class="row"><button class="ok" onclick="loadWifi()">🔄 Cập nhật trung tâm Wi-Fi</button>
<button onclick="wifiSpeed()">⏱ Đo tốc độ + latency</button>
<button onclick="detectModem()">🔎 Tự nhận diện modem</button></div>
<div id="wifiCenter"><p class="muted">Bấm Cập nhật để xem Wi-Fi laptop, mạng xung quanh và thiết bị.</p></div>
<h3>Cấu hình modem</h3>
<div class="row">
<div><label>Hồ sơ modem/router</label><select id="modemProfile" onchange="profileChanged()"></select></div>
<div><label>IP modem</label><input id="modemIP" value="192.168.1.1"></div>
<div><label>Tài khoản quản trị</label><input id="modemUser" value="admin"></div>
<div><label>Mật khẩu quản trị modem</label><input id="modemPw" type="password" placeholder="Để trống nếu không đổi"></div>
<label><input type="checkbox" id="modemAuto"> Tự cắt mạng khi bố mẹ khóa / hết giờ ngủ / vi phạm</label></div>
<div id="profileInfo" class="muted"></div>
<div class="row"><button class="ok" onclick="saveModem()">Lưu cấu hình modem</button>
<button onclick="testModem()">Kiểm tra kết nối modem</button>
<button onclick="modemDevices()">Thiết bị modem đang thấy</button>
<button onclick="modemDNS()">Đổi DNS modem sang lọc an toàn 1.1.1.3</button></div>
<h3>Điều khiển Wi-Fi qua modem</h3>
<div class="row">
<button class="warn" onclick="modemControl('wifi-radio',{Band:'2.4',Enable:false},'Tắt băng tần 2.4GHz? Thiết bị 2.4GHz sẽ rớt mạng.')">Tắt 2.4GHz</button>
<button class="ok" onclick="modemControl('wifi-radio',{Band:'2.4',Enable:true})">Bật 2.4GHz</button>
<button class="warn" onclick="modemControl('wifi-radio',{Band:'5',Enable:false},'Tắt băng tần 5GHz? Thiết bị 5GHz sẽ rớt mạng.')">Tắt 5GHz</button>
<button class="ok" onclick="modemControl('wifi-radio',{Band:'5',Enable:true})">Bật 5GHz</button>
<button class="ok" onclick="modemControl('guest-wifi',{Enable:true})">Bật Wi-Fi khách</button>
<button class="warn" onclick="modemControl('guest-wifi',{Enable:false})">Tắt Wi-Fi khách</button>
<button class="warn" onclick="modemControl('reboot',{},'Khởi động lại modem? Cả nhà mất mạng 2–5 phút.')">Khởi động lại modem</button></div>
<div class="row"><div><label>Tên Wi-Fi mới</label><input id="wifiSSID" placeholder="VD: NhaPhung-5G"></div>
<div><label>Mật khẩu Wi-Fi mới (≥8 ký tự)</label><input id="wifiPass" type="password" placeholder="Để trống nếu giữ cũ"></div>
<button class="warn" onclick="changeWifi()">Đổi tên/mật khẩu Wi-Fi</button></div>
<div class="row"><div><label>MAC ưu tiên QoS</label><input id="qosMAC" placeholder="AA:BB:CC:DD:EE:FF"></div>
<div><label>Mức ưu tiên</label><select id="qosPri"><option value="cao">Cao</option><option value="thuong">Thường</option><option value="thap">Thấp</option></select></div>
<button onclick="modemQoS()">Đặt QoS</button></div>
<h3>Lịch Wi-Fi giờ ngủ</h3>
<div class="row"><label><input type="checkbox" id="wifiSchedOn"> Bật lịch</label>
<div><label>Tắt lúc</label><input id="wifiOff" type="time" value="22:00"></div>
<div><label>Mở lại lúc</label><input id="wifiOn" type="time" value="06:00"></div>
<div><label>Băng tần</label><select id="wifiBand"><option value="all">Tất cả</option><option value="2.4">2.4GHz</option><option value="5">5GHz</option></select></div>
<button class="ok" onclick="saveWifiSchedule()">Lưu lịch Wi-Fi</button></div>
<div id="modemResult"></div><h3>Nhật ký modem/Wi-Fi</h3><div id="modemLogs"></div></section>

<section class="card"><h2>Báo cáo 7 ngày & nhật ký vi phạm</h2><div id="reports"></div><div id="violations"></div></section>


<section class="card"><h2>🔔 Thông báo cho bố mẹ (Telegram / email)</h2>
<p class="muted">Chỉ gửi tới kênh bố mẹ tự cấu hình; token bot và mật khẩu email lưu <b>mã hoá trên laptop này</b>,
không hiện lại. <b>Không gửi token/mật khẩu qua chat</b> — tự nhập tại đây khi cài đặt.</p>
<h3>Telegram</h3>
<p class="muted">Tạo bot: mở Telegram, tìm <b>@BotFather</b> → gửi <b>/newbot</b> → đặt tên bot → BotFather gửi <b>token</b>.
Sau đó nhắn tin cho bot của bạn một câu bất kỳ, mở <b>api.telegram.org/bot&lt;token&gt;/getUpdates</b> trên trình duyệt để lấy <b>chat id</b> (số trong mục chat.id).</p>
<div class="row">
<label><input type="checkbox" id="nTgOn"> Bật Telegram</label>
<div><label>Token bot</label><input id="nTgToken" type="password" placeholder="Để trống nếu không đổi"></div>
<div><label>Chat id</label><input id="nTgChat" placeholder="123456789"></div>
<button class="ghost" onclick="testNotify('telegram')">Gửi thử Telegram</button></div>
<h3>Email (SMTP)</h3>
<div class="row">
<label><input type="checkbox" id="nEmOn"> Bật email</label>
<div><label>Máy chủ SMTP</label><input id="nSmtpHost" placeholder="smtp.gmail.com"></div>
<div><label>Cổng</label><input id="nSmtpPort" type="number" value="587" style="width:100px"></div>
<div><label>Tài khoản</label><input id="nSmtpUser" placeholder="bo.me@gmail.com"></div>
<div><label>Mật khẩu ứng dụng</label><input id="nSmtpPass" type="password" placeholder="Để trống nếu không đổi"></div>
<div><label>Gửi tới</label><input id="nEmailTo" placeholder="bo.me@gmail.com"></div>
<button class="ghost" onclick="testNotify('email')">Gửi thử email</button></div>
<p class="muted">Gmail: bật xác minh 2 bước rồi tạo "Mật khẩu ứng dụng" trong tài khoản Google, dùng mật khẩu đó tại đây.</p>
<h3>Sự kiện gửi thông báo</h3>
<div id="notifyEvents"></div>
<div class="row"><button class="ok" onclick="saveNotify()">Lưu cấu hình thông báo</button></div>
<div id="notifyResult"></div>
<h3>Nhật ký gửi</h3><div id="notifyLogs"></div></section>

<section class="card"><h2>📊 Báo cáo tuần</h2>
<div id="weekReport"></div>
<div class="row"><button class="ghost" onclick="downloadReport('csv')">⬇ Xuất CSV (tiếng Việt đầy đủ)</button>
<button class="ghost" onclick="downloadReport('pdf')">⬇ Xuất PDF (không dấu, để in)</button></div></section>

<section class="card"><h2>⭐ Việc nhà / học bài đổi điểm</h2>
<p class="muted">Giao nhiệm vụ cho bé; bé bấm hoàn thành trên trang bé (kèm ghi chú/ảnh), bố mẹ duyệt để cộng điểm.
Điểm đổi thêm phút chơi hôm nay theo tỷ lệ bên dưới.</p>
<div id="tasks"></div>
<div class="row">
<div><label>Bé</label><select id="taskKid"></select></div>
<div><label>Nhiệm vụ</label><input id="taskTitle" placeholder="Quét nhà / Làm bài tập Toán"></div>
<div><label>Điểm</label><input id="taskPoints" type="number" value="10" min="1" style="width:90px"></div>
<div><label>Hạn</label><input id="taskDue" type="date"></div>
<div><label>Lặp lại</label><select id="taskRepeat"><option value="khong">Không lặp</option>
<option value="hang-ngay">Hàng ngày</option><option value="hang-tuan">Hàng tuần</option></select></div>
<button class="ok" onclick="saveTask()">Giao nhiệm vụ</button></div>
<div class="row"><div><label>Điểm đổi 15 phút chơi</label><input id="pointsPer15" type="number" value="10" min="1" style="width:110px"></div>
<button class="ghost" onclick="saveTaskConfig()">Lưu tỷ lệ đổi điểm</button></div>
<div id="pointsBoard"></div></section>

<section class="card"><h2>🗓️ Lịch theo sự kiện</h2>
<p class="muted">Ngày đặc biệt ghi đè lịch tuần: thi cử khóa chặt, nghỉ lễ nới lỏng, học thêm, giờ ăn không màn hình.
Ưu tiên: sự kiện riêng của bé thắng sự kiện chung; trong cùng nhóm, ưu tiên cao hơn thắng.</p>
<div id="specialDays"></div>
<div class="row">
<div><label>Tên sự kiện</label><input id="sdName" placeholder="Thi học kỳ / Tết / Giờ ăn tối"></div>
<div><label>Loại</label><select id="sdKind"><option value="thi">Thi cử (khóa chặt)</option>
<option value="nghi-le">Nghỉ lễ (nới lỏng)</option><option value="hoc-them">Học thêm</option>
<option value="an-com">Giờ ăn không màn hình</option><option value="tuy-chinh">Tuỳ chỉnh</option></select></div>
<div><label>Bé</label><select id="sdKid"></select></div>
<div><label>Từ ngày</label><input id="sdFrom" type="date"></div>
<div><label>Đến ngày</label><input id="sdTo" type="date"></div>
<div><label>Giới hạn phút (trống = mặc định theo loại)</label><input id="sdLimit" type="number" min="0" style="width:110px"></div>
<div><label>Được chơi từ</label><input id="sdPlayStart" type="time"></div>
<div><label>Đến</label><input id="sdPlayEnd" type="time"></div>
<div><label>Giờ ngủ</label><input id="sdBed" type="time"></div>
<div><label>Không màn hình từ</label><input id="sdNoStart" type="time"></div>
<div><label>Đến</label><input id="sdNoEnd" type="time"></div>
<div><label>Ưu tiên</label><input id="sdPriority" type="number" value="0" style="width:90px"></div>
<button class="ok" onclick="saveSpecialDay()">Lưu sự kiện</button></div></section>

<section class="card"><h2>👨‍👩‍👧 Hồ sơ bố mẹ & phân quyền</h2>
<p class="muted">Tài khoản quản trị gốc đăng nhập bằng mật khẩu quản trị (để trống tên đăng nhập).
Thêm hồ sơ bố/mẹ/ông bà: <b>Quản trị</b> làm mọi việc, <b>Duyệt</b> khóa/mở + duyệt xin giờ/nhiệm vụ,
<b>Chỉ xem</b> xem báo cáo. Mọi thao tác khóa/duyệt/đổi lịch đều ghi nhật ký bên dưới.</p>
<div id="meInfo"></div>
<div id="parents"></div>
<div class="row">
<div><label>Tên hiển thị</label><input id="parName" placeholder="Bố / Mẹ / Bà ngoại"></div>
<div><label>Tên đăng nhập</label><input id="parUser" placeholder="bo"></div>
<div><label>Mật khẩu</label><input id="parPass" type="password" placeholder="Ít nhất 6 ký tự"></div>
<div><label>Vai trò</label><select id="parRole"><option value="quan-tri">Quản trị</option>
<option value="duyet">Duyệt</option><option value="xem">Chỉ xem</option></select></div>
<button class="ok" onclick="saveParent()">Thêm hồ sơ</button></div>
<h3>Nhật ký thao tác</h3><div id="auditLogs"></div></section>

<section class="card"><h2>👋 Chế độ khách</h2>
<p class="muted">Khách đến nhà: gán thiết bị từ quét mạng, đặt số giờ được dùng và khung giờ; hết hạn phần mềm tự cắt mạng theo MAC + lọc DNS nhóm khách, có nhật ký. Mã QR Wi-Fi khách chỉ hiện khi bố mẹ bấm mở.</p>
<div id="guests"></div>
<div class="row"><div><label>Tên khách</label><input id="guestName" placeholder="Cô Lan / bạn của bé"></div>
<div><label>Số giờ được dùng</label><input id="guestHours" type="number" value="4" min="0.5" step="0.5"></div>
<div><label>Khung giờ từ</label><input id="guestFrom" type="time"></div>
<div><label>đến</label><input id="guestTo" type="time"></div>
<div><label>Ghi chú</label><input id="guestNote"></div></div>
<div class="row"><div><label>Thiết bị khách (chọn từ quét mạng)</label><select id="guestDevice"></select></div>
<button class="ok" onclick="saveGuest()">Tạo hồ sơ khách</button></div>
<h3>Wi-Fi khách (hiện QR cho khách quét)</h3>
<div class="row"><div><label>Tên Wi-Fi khách (SSID)</label><input id="guestSsid"></div>
<div><label>Mật khẩu Wi-Fi khách</label><input id="guestWifiPw" type="password" placeholder="Để trống nếu không đổi"></div>
<button class="ghost" onclick="saveGuestWifi()">Lưu Wi-Fi khách</button>
<button class="ok" onclick="showGuestQR()">Hiện mã QR</button></div>
<div id="guestQR"></div>
<h3>Nhật ký khách</h3><div id="guestLogs"></div></section>

<section class="card"><h2>▶️ Kiểm soát YouTube / TikTok</h2>
<p class="muted">Theo từng bé: YouTube chế độ hạn chế/trẻ em (Restricted Mode + YouTube Kids), chặn hẳn YouTube (hết cả Shorts), chặn TikTok, giới hạn phút video/ngày theo agent Android báo về.
Giới hạn thật: DNS không chặn riêng đường dẫn /shorts mà vẫn mở youtube.com được, và không lọc theo từng kênh (kênh nằm chung tên miền youtube.com) — danh sách kênh được duyệt để bố mẹ quản lý kèm dùng YouTube Kids/tài khoản giám sát; tên miền riêng được duyệt thì cho qua thật.</p>
<div id="videoRules"></div>
<div class="row"><div><label>Bé</label><select id="videoKid"></select></div>
<div><label>YouTube</label><select id="ytMode"><option value="mac-dinh">Mặc định (SafeSearch)</option>
<option value="han-che">Chế độ hạn chế</option><option value="tre-em">Trẻ em (hạn chế mạnh + YouTube Kids)</option>
<option value="chan">Chặn hẳn YouTube + Shorts</option></select></div>
<div><label><input type="checkbox" id="blockTikTok"> Chặn TikTok</label></div>
<div><label><input type="checkbox" id="blockShorts"> Hạn chế Shorts (ép Restricted Mode)</label></div>
<div><label>Giới hạn video phút/ngày (0 = không)</label><input id="videoLimit" type="number" value="0" min="0"></div></div>
<div class="row"><div><label>Kênh được duyệt (mỗi dòng một kênh/link)</label><textarea id="approvedChannels" rows="3" style="width:100%"></textarea></div>
<div><label>Tên miền riêng được duyệt (mỗi dòng một trang)</label><textarea id="approvedDomains" rows="3" style="width:100%" placeholder="youtubekids.com"></textarea></div>
<button class="ok" onclick="saveVideoRule()">Lưu kiểm soát video</button></div></section>

<section class="card"><h2>🌍 Điều khiển từ xa ngoài nhà</h2>
<p class="muted"><b>Khuyên dùng Tailscale</b>: cài trên laptop + điện thoại bố mẹ, đăng nhập cùng tài khoản, mở địa chỉ 100.x của laptop là điều khiển được ở mọi nơi.
<b>Không mở cổng modem</b> (port forwarding) trỏ thẳng vào phần mềm. Cloudflare Tunnel/WireGuard dùng được nếu bố mẹ tự cấu hình; phần mềm không tự đăng ký tài khoản/dịch vụ.
Đăng nhập từ xa bắt buộc mật khẩu mạnh (đổi mật khẩu mặc định), sai 5 lần khoá 15 phút, mọi lần đăng nhập đều ghi nhật ký.</p>
<div id="remoteStatus"></div>
<div class="row"><div><label>Cách truy cập</label><select id="remoteMethod">
<option value="tailscale">Tailscale (khuyên dùng)</option><option value="cloudflare-tunnel">Cloudflare Tunnel</option>
<option value="wireguard">WireGuard</option><option value="chua">Chưa thiết lập</option></select></div>
<div><label>Tên miền tunnel (nếu có)</label><input id="remoteHost" placeholder="kids.nhaminh.vn"></div>
<button class="ghost" onclick="saveRemote()">Lưu</button>
<button class="ok" onclick="checkRemote()">Kiểm tra kết nối từ xa</button></div>
<h3>Nhật ký đăng nhập</h3><div id="loginLogs"></div></section>

<section class="card"><h2>🤖 Trợ lý Thơm AI</h2>
<p class="muted">Hỏi về dữ liệu của nhà mình: "Tuần này bé xem gì nhiều nhất?", "Có thiết bị lạ nào không?", "Gợi ý lịch cho bé".
Mặc định trả lời <b>offline</b> trên laptop, không gửi dữ liệu trẻ em đi đâu. Gemini là tuỳ chọn: bố mẹ tự bật + tự nhập API key (lưu mã hoá local);
chỉ khi bấm "Hỏi Gemini" mới gửi câu hỏi + tóm tắt số liệu lên Google.</p>
<div class="row"><div style="flex:1"><label>Câu hỏi</label><input id="aiQuestion" placeholder="Tuần này bé xem gì nhiều nhất?" style="width:100%"></div>
<button class="ok" onclick="askAI(false)">Hỏi offline</button>
<button class="ghost" onclick="askAI(true)">Hỏi Gemini</button></div>
<div id="aiAnswer" style="white-space:pre-wrap;margin-top:10px"></div>
<h3>Cấu hình Gemini (tuỳ chọn)</h3>
<div class="row"><div><label><input type="checkbox" id="aiEnabled"> Bật Gemini</label></div>
<div><label>Model</label><input id="aiModel" placeholder="gemini-2.5-flash"></div>
<div><label>API key của bố mẹ</label><input id="aiKey" type="password" placeholder="Để trống nếu không đổi"></div>
<button class="ghost" onclick="saveAI()">Lưu cấu hình AI</button></div>
<div id="aiStatus" class="muted"></div></section>

<section class="card"><h2>✨ Giới thiệu QuangDev Kids</h2>
<p>QuangDev Kids giúp bố mẹ quản lý con xem TV, điện thoại: <b>lên kế hoạch theo ngày/tuần, hẹn giờ chơi,
nhắc trước khi hết giờ, khóa thiết bị khi vi phạm</b> và cắt Wi-Fi riêng thiết bị của bé qua modem Viettel.</p>
<div class="grid">
<div class="kid"><b>📅 Kế hoạch &amp; hẹn giờ</b><br><span class="muted">Giờ học, khung giờ chơi, giới hạn phút/ngày, giờ ngủ, lịch sự kiện, việc nhà đổi điểm.</span></div>
<div class="kid"><b>🛡️ Chặn trang nhạy cảm</b><br><span class="muted">Lọc DNS theo bé: người lớn, cờ bạc, lừa đảo, mạng xã hội, game; SafeSearch; YouTube/TikTok.</span></div>
<div class="kid"><b>📡 Quét mạng gia đình</b><br><span class="muted">Thiết bị online, lưu + ghi chú, cảnh báo thiết bị lạ, chế độ khách tự hết hạn.</span></div>
<div class="kid"><b>📱 Agent Android/TV</b><br><span class="muted">Khóa cứng, giới hạn từng ứng dụng, cảnh báo lách VPN/DNS/MAC, vị trí + vùng an toàn.</span></div>
<div class="kid"><b>🔔 Thông báo &amp; báo cáo</b><br><span class="muted">Telegram/email khi vi phạm, báo cáo tuần biểu đồ, trợ lý Thơm AI offline.</span></div>
<div class="kid"><b>🔑 Bản quyền &amp; sao lưu</b><br><span class="muted">Dùng thử 30 ngày, gói 3 tháng–vĩnh viễn, cập nhật ký số, sao lưu mã hoá.</span></div>
</div></section>

<section class="card"><h2>🔑 Bản quyền</h2>
<div id="licenseStatus"></div>
<div id="licensePlans" class="muted"></div>
<h3>Kích hoạt key</h3>
<div class="row"><div style="flex:1"><label>Chuỗi key hoặc nội dung file bản quyền (quét QR cũng ra chuỗi này)</label>
<input id="licKey" placeholder="QDK1...." style="width:100%"></div>
<button class="ok" onclick="activateLicense()">Kích hoạt</button></div>
<p class="muted">Key gắn một máy. Hết hạn qua 5 ngày ân hạn sẽ khóa tính năng quản lý,
nhưng thiết bị của bé vẫn theo lịch hiện tại và mã PIN bố mẹ vẫn mở khóa được.</p>
<h3>Khu quản trị bán hàng (chỉ quản trị gốc)</h3>
<p class="muted">Tạo key bằng mật khẩu quản trị (bản DEV: mật khẩu mặc định dạng ***-*-20**).
<span class="bad">Khóa ký DEV — bắt buộc đổi khóa chính thức trước khi bán.</span></p>
<div class="row">
<div><label>Mật khẩu quản trị để ký key</label><input id="licAdminPw" type="password"></div>
<div><label>Tên khách hàng</label><input id="licCustomer" placeholder="Nguyễn Văn A"></div>
<div><label>Số điện thoại/Zalo</label><input id="licPhone"></div>
<div><label>Gói</label><select id="licPlan"></select></div>
<div><label>Mã máy của khách</label><input id="licMachine" placeholder="QDK-XXXX-XXXX-XXXX-XXXX"></div>
<div><label>Số tiền thực thu (để trống = giá gợi ý)</label><input id="licAmount" type="number" min="0"></div>
<button class="ok" onclick="issueLicense()">Cấp key + ghi doanh thu</button></div>
<div id="issuedKeyBox"></div>
<h3>Key đã cấp</h3><div id="issuedKeys"></div>
<div class="row">
<div><label>Mã key chuyển máy (chỉ một lần)</label><input id="transferID" placeholder="QDK-..."></div>
<div><label>Mã máy mới</label><input id="transferMachine" placeholder="QDK-XXXX-..."></div>
<button class="ghost" onclick="transferLicense()">Chuyển máy</button>
<button class="ghost" onclick="exportRevocation()">Xuất danh sách thu hồi ký số (file/USB)</button>
<label>Nạp danh sách thu hồi <input type="file" id="revokeFile" accept=".json" onchange="importRevocation()"></label></div>
<h3>Bảng giá gợi ý (chờ chốt giá chính thức) &amp; thông tin mua</h3>
<div id="planPrices"></div>
<div class="row"><button class="ghost" onclick="savePlans()">Lưu bảng giá + thông tin mua</button></div>
</section>

<section class="card"><h2>🧾 Khách hàng &amp; doanh thu</h2>
<div id="salesStats"></div>
<div id="renewals"></div>
<h3>Khách hàng</h3><div id="customers"></div>
<div class="row"><div><label>Tên khách</label><input id="custName"></div>
<div><label>Điện thoại/Zalo</label><input id="custPhone"></div>
<div><label>Email</label><input id="custEmail"></div>
<div><label>Ghi chú</label><input id="custNote"></div>
<button class="ok" onclick="saveCustomer()">Thêm khách</button></div>
<h3>Sổ bán hàng</h3><div id="sales"></div>
<div class="row"><button class="ghost" onclick="downloadCSV()">Xuất doanh thu CSV</button></div>
</section>

<section class="card"><h2>🔄 Cập nhật &amp; sao lưu mã hoá</h2>
<p class="muted">Kiểm tra bản mới qua URL manifest do Phùng tự điền (để trống = phần mềm không gọi mạng,
không tự đăng ký máy chủ). Gói quy tắc lọc/lịch gợi ý và danh sách thu hồi đều ký số, nạp bằng file/USB
hoặc qua URL trong manifest; máy chủ mẫu kèm theo trong thư mục <b>server/</b> của mã nguồn.</p>
<div class="row"><div style="flex:1"><label>URL cập nhật (manifest JSON)</label>
<input id="updateURL" placeholder="https://.../quangdev-kids/cap-nhat.json" style="width:100%"></div>
<div><label><input type="checkbox" id="updateAuto"> Tự kiểm tra</label></div>
<button class="ghost" onclick="saveUpdate()">Lưu URL</button>
<button class="ok" onclick="checkUpdate()">Kiểm tra cập nhật ngay</button></div>
<div id="updateStatus" class="muted"></div>
<div class="row">
<label>Nạp gói quy tắc ký số (file/USB) <input type="file" id="rulesFile" accept=".json" onchange="importRules()"></label>
<div><label>Phiên bản gói quy tắc xuất</label><input id="rulesVersion" placeholder="1.0.0"></div>
<button class="ghost" onclick="exportRules()">Xuất gói quy tắc ký số</button></div>
<h3>Sao lưu cấu hình mã hoá</h3>
<div id="backupStatus"></div>
<div class="row"><div><label>Mật khẩu sao lưu (bố mẹ tự đặt, ít nhất 6 ký tự)</label>
<input id="backupPw" type="password"></div>
<div><label>Nhắc sao lưu mỗi (ngày, 0 = tắt)</label><input id="backupRemind" type="number" min="0" max="365" style="width:110px"></div>
<button class="ok" onclick="backupEncrypted()">Sao lưu mã hoá</button>
<label>Khôi phục từ file mã hoá <input type="file" id="restoreEncFile" accept=".json" onchange="restoreEncrypted()"></label></div>
<p class="muted">File sao lưu chứa toàn bộ cấu hình kể cả key đã cấp — giữ kín như mật khẩu.
Quên mật khẩu sao lưu thì không khôi phục được.</p>
</section>

<section class="card"><h2>Cài đặt</h2>
<div class="row"><div><label>Mã PIN bố mẹ mới (4–8 ký tự, mở khóa trên thiết bị bé)</label><input id="newPIN" inputmode="numeric"></div>
<div><label>Mật khẩu quản trị mới</label><input id="newAdmin" type="password"></div>
<button class="ok" onclick="saveSettings()">Lưu cài đặt</button></div>
<div class="row" style="margin-top:10px"><button class="ghost" onclick="backup()">Sao lưu cấu hình</button>
<label>Khôi phục <input type="file" id="restoreFile" accept=".json" onchange="restore()"></label></div>
<p class="muted">Giới hạn hiện tại: khóa ở mức trang/trình duyệt + cắt Wi-Fi theo MAC. Khóa cứng toàn thiết bị Android/Android TV cần app agent riêng giai đoạn sau; iPhone và TV webOS (LG) khóa ở mức trình duyệt + cắt Wi-Fi.</p></section>
</div></main>
<script>
var token=localStorage.getItem('qdk-token')||'',S=null;
function api(path,body){return fetch(path,{method:body?'POST':'GET',headers:{'Content-Type':'application/json','X-Token':token},body:body?JSON.stringify(body):undefined}).then(function(r){return r.json()})}
function login(){api('/api/login',{Username:document.getElementById('username').value,Password:document.getElementById('pw').value}).then(function(d){
 if(d.token){token=d.token;localStorage.setItem('qdk-token',token);load()}else alert(d.error||'Sai mật khẩu')})}
function esc(s){return String(s==null?'':s).replace(/[&<>"]/g,function(c){return{'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]})}
function kidName(id){var k=(S.kids||[]).find(function(x){return x.id===id});return k?k.name:id}
function load(){api('/api/state').then(function(d){if(d.error){document.getElementById('loginBox').style.display='';return}
 S=d;document.getElementById('loginBox').style.display='none';document.getElementById('app').style.display='';render()})}
function render(){
 document.getElementById('kids').innerHTML=(S.kids||[]).map(function(k){var st=S.states[k.id]||{};
  return '<div class="kid" style="border-left-color:'+esc(k.color)+'"><div class="big">'+esc(k.name)+'</div>'+
  '<div>'+k.age+' tuổi · hôm nay đã chơi <b>'+st.used_min+'/'+st.limit_min+' phút</b>, còn <b>'+st.remain_min+' phút</b></div>'+
  '<div>Khung giờ chơi '+(st.plan?st.plan.play_start+'–'+st.plan.play_end:'')+' · ngủ '+(st.plan?st.plan.bedtime:'')+'</div>'+
  (st.locked?'<div class="bad">Đang khóa: '+esc(st.lock_reason)+'</div>':'<div class="good">Đang được chơi</div>')+
  '<div class="row"><button class="warn" onclick="lockKid(\''+k.id+'\',true)">Khóa ngay</button>'+
  '<button class="ok" onclick="lockKid(\''+k.id+'\',false)">Mở khóa</button>'+
  '<button class="ghost" onclick="editKid(\''+k.id+'\')">Sửa kế hoạch</button>'+
  '<button class="ghost" onclick="delKid(\''+k.id+'\')">Xoá bé</button></div></div>'}).join('')||'<p class="muted">Chưa có bé nào, bấm Thêm bé.</p>';
 document.getElementById('devKid').innerHTML=(S.kids||[]).map(function(k){return '<option value="'+k.id+'">'+esc(k.name)+'</option>'}).join('');
 document.getElementById('devices').innerHTML='<table><tr><th>Thiết bị</th><th>Bé</th><th>MAC</th><th>Mã trang bé</th><th>Mạng</th><th></th></tr>'+
  (S.devices||[]).map(function(d){return '<tr><td>'+esc(d.name)+' ('+esc(d.kind)+')</td><td>'+esc(kidName(d.kid_id))+'</td><td>'+esc(d.mac||'chưa có')+'</td>'+
  '<td><a style="color:#ffd75e" href="/be/'+d.code+'">/be/'+d.code+'</a></td><td>'+(d.net_cut?'<span class="bad">Đã cắt</span>':'<span class="good">Đang mở</span>')+'</td>'+
  '<td><button class="warn" onclick="cutNet(\''+d.id+'\',true)">Cắt Wi-Fi</button> <button class="ok" onclick="cutNet(\''+d.id+'\',false)">Mở Wi-Fi</button> '+
  '<button class="ghost" onclick="delDevice(\''+d.id+'\')">Xoá</button></td></tr>'}).join('')+'</table>';
 var reqs=(S.requests||[]).filter(function(r){return r.status==='cho'});
 document.getElementById('requests').innerHTML=reqs.length?reqs.map(function(r){return '<div class="row"><span><b>'+esc(kidName(r.kid_id))+'</b> xin thêm '+r.min+' phút '+esc(r.reason)+'</span>'+
  '<button class="ok" onclick="decide(\''+r.id+'\',true)">Duyệt</button><button class="warn" onclick="decide(\''+r.id+'\',false)">Từ chối</button></div>'}).join(''):'<p class="muted">Không có yêu cầu chờ duyệt.</p>';
 if(S.modem){document.getElementById('modemIP').value=S.modem.ip||'192.168.1.1';document.getElementById('modemUser').value=S.modem.username||'admin';
  if(window.PROFILES)document.getElementById('modemProfile').value=S.modem.profile||S.modem.brand||'viettel-zte';profileChanged(true);document.getElementById('modemAuto').checked=!!S.modem.auto_cut}
 document.getElementById('modemLogs').innerHTML=(S.modem_logs||[]).slice(-10).reverse().map(function(l){
  return '<div class="muted">'+new Date(l.at).toLocaleString('vi-VN')+' · '+esc(l.action)+' · '+esc(l.target)+' · '+esc(l.result)+'</div>'}).join('')||'<p class="muted">Chưa có thao tác modem.</p>';
 document.getElementById('reports').innerHTML=(S.kids||[]).map(function(k){return '<div><b>'+esc(k.name)+'</b>: '+
  (S.reports[k.id]||[]).map(function(d){return d.day.slice(5)+': '+d.used_min+'p'}).join(' · ')+'</div>'}).join('');
 document.getElementById('violations').innerHTML='<h3>Vi phạm gần đây</h3>'+((S.violations||[]).map(function(v){
  return '<div class="bad">'+new Date(v.at).toLocaleString('vi-VN')+' · '+esc(kidName(v.kid_id))+' · '+esc(v.detail)+'</div>'}).join('')||'<p class="muted">Chưa ghi nhận vi phạm.</p>');
 renderFilter();renderNetwork();renderV04();renderAgent();renderV06();renderV07();if(!window.PROFILES)loadProfiles();
}
var dayNames=['Chủ nhật','Thứ 2','Thứ 3','Thứ 4','Thứ 5','Thứ 6','Thứ 7'];
function planRows(plans){return '<table><tr><th>Ngày</th><th>Học</th><th>Được chơi</th><th>Giới hạn phút</th><th>Ngủ</th></tr>'+
 dayNames.map(function(n,d){var p=plans[d]||plans[String(d)]||{};return '<tr><td>'+n+'</td>'+
 '<td><input id="p'+d+'ss" type="time" value="'+(p.study_start||'17:00')+'">–<input id="p'+d+'se" type="time" value="'+(p.study_end||'19:00')+'"></td>'+
 '<td><input id="p'+d+'ps" type="time" value="'+(p.play_start||'16:00')+'">–<input id="p'+d+'pe" type="time" value="'+(p.play_end||'20:30')+'"></td>'+
 '<td><input id="p'+d+'lm" type="number" min="0" max="600" value="'+(p.limit_min||60)+'"></td>'+
 '<td><input id="p'+d+'bt" type="time" value="'+(p.bedtime||'21:00')+'"></td></tr>'}).join('')+'</table>'}
function showKidForm(){document.getElementById('kidForm').style.display='';document.getElementById('kidId').value='';
 document.getElementById('planTable').innerHTML=planRows({0:{study_start:'09:00',study_end:'10:00',play_start:'08:00',play_end:'21:00',limit_min:120,bedtime:'21:30'},
 6:{study_start:'09:00',study_end:'10:00',play_start:'08:00',play_end:'21:00',limit_min:120,bedtime:'21:30'}})}
function editKid(id){var k=S.kids.find(function(x){return x.id===id});showKidForm();
 document.getElementById('kidId').value=k.id;document.getElementById('kidName').value=k.name;
 document.getElementById('kidAge').value=k.age;document.getElementById('kidColor').value=k.color;
 document.getElementById('planTable').innerHTML=planRows(k.plans);window.scrollTo(0,document.getElementById('kidForm').offsetTop)}
function saveKid(){var plans={};for(var d=0;d<7;d++){plans[d]={study_start:document.getElementById('p'+d+'ss').value,
 study_end:document.getElementById('p'+d+'se').value,play_start:document.getElementById('p'+d+'ps').value,
 play_end:document.getElementById('p'+d+'pe').value,limit_min:+document.getElementById('p'+d+'lm').value,
 bedtime:document.getElementById('p'+d+'bt').value}}
 api('/api/kid',{id:document.getElementById('kidId').value,name:document.getElementById('kidName').value,
 age:+document.getElementById('kidAge').value,color:document.getElementById('kidColor').value,plans:plans})
 .then(function(d){if(d.error)alert(d.error);else{alert('Đã lưu bé');load()}})}
function delKid(id){if(confirm('Xoá bé và thiết bị của bé?'))api('/api/kid/delete',{ID:id}).then(load)}
function saveDevice(){api('/api/device',{kid_id:document.getElementById('devKid').value,name:document.getElementById('devName').value,
 kind:document.getElementById('devKind').value,mac:document.getElementById('devMAC').value,ip:document.getElementById('devIP').value})
 .then(function(d){if(d.error)alert(d.error);else{alert('Đã thêm thiết bị. Mã trang bé: '+d.code);load()}})}
function delDevice(id){if(confirm('Xoá thiết bị này?'))api('/api/device/delete',{ID:id}).then(load)}
function lockKid(id,lock){api('/api/lock',{KidID:id,Lock:lock}).then(function(d){showModem(d.modem);load()})}
function decide(id,ok){api('/api/request/decide',{ID:id,Approve:ok}).then(load)}
function modemPayload(){return {IP:document.getElementById('modemIP').value,Username:document.getElementById('modemUser').value,
 Password:document.getElementById('modemPw').value,Profile:document.getElementById('modemProfile').value,
 Brand:document.getElementById('modemProfile').value,AutoCut:document.getElementById('modemAuto').checked}}
function saveModem(){api('/api/modem',modemPayload()).then(function(){document.getElementById('modemPw').value='';alert('Đã lưu cấu hình modem');load()})}
function saveModemSilent(){return api('/api/modem',modemPayload())}
function testModem(){saveModemSilent().then(function(){return api('/api/modem/test',{})}).then(function(d){showModem([d]);load()})}
function loadProfiles(){api('/api/modem/profiles',{}).then(function(d){window.PROFILES=d.profiles||[];
 var sel=document.getElementById('modemProfile');var groups={};
 window.PROFILES.forEach(function(p){var g=p.isp?'Nhà mạng '+p.isp:'Hãng bán lẻ';(groups[g]=groups[g]||[]).push(p)});
 sel.innerHTML=Object.keys(groups).map(function(g){return '<optgroup label="'+esc(g)+'">'+groups[g].map(function(p){
  return '<option value="'+p.id+'">'+esc(p.name)+' — '+esc(p.models)+'</option>'}).join('')+'</optgroup>'}).join('');
 if(S&&S.modem)sel.value=S.modem.profile||S.modem.brand||d.current;profileChanged(true)})}
function profileChanged(keepIP){if(!window.PROFILES)return;var p=window.PROFILES.find(function(x){return x.id===document.getElementById('modemProfile').value});if(!p)return;
 if(!keepIP){document.getElementById('modemIP').value=p.default_ip;document.getElementById('modemUser').value=p.default_user}
 document.getElementById('profileInfo').innerHTML='<b>'+esc(p.name)+'</b> ('+esc(p.models)+') · IP gợi ý '+esc(p.default_ip)+
 ' · Mức hỗ trợ: <b>'+esc(p.support_label)+'</b>'+(p.note?'<br>'+esc(p.note):'')+
 '<br>Menu: lọc MAC: '+esc(p.menus.mac_filter)+' · DNS: '+esc(p.menus.dns)+' · thiết bị: '+esc(p.menus.devices)+
 ' · lịch Wi-Fi: '+esc(p.menus.wifi_schedule)+' · khách: '+esc(p.menus.guest_wifi)+' · QoS: '+esc(p.menus.qos)+' · khởi động lại: '+esc(p.menus.reboot)}
function detectModem(){saveModemSilent().then(function(){return api('/api/modem/detect',{})}).then(function(d){
 var html=(d.results||[]).map(function(r){return '<div class="card"><b>'+esc(r.ip)+':'+r.port+'</b> '+esc(r.title||'')+
 ' <span class="muted">'+esc(r.server||'')+'</span><br>'+esc(r.message)+
 (r.profile_ids&&r.profile_ids.length?' <button class="ok" onclick="pickProfile(\''+r.profile_ids[0]+'\',\''+r.ip+'\')">Chọn hồ sơ gợi ý</button>':'')+'</div>'}).join('');
 document.getElementById('modemResult').innerHTML=html||'<div class="card">Chưa thấy trang quản trị modem tại gateway. Kiểm tra laptop đang nối Wi-Fi nhà, hoặc chọn hồ sơ theo nhãn modem.</div>';load()})}
function pickProfile(id,ip){document.getElementById('modemProfile').value=id;document.getElementById('modemIP').value=ip;profileChanged(true);saveModem()}
function modemDevices(){saveModemSilent().then(function(){return api('/api/modem/devices',{})}).then(function(d){
 document.getElementById('modemResult').innerHTML='<div class="card"><b>'+esc(d.message||'')+'</b>'+
 ((d.clients||[]).map(function(c){return '<div>'+esc(c.mac)+' · '+esc(c.ip||'')+' · '+esc(c.band||'chưa rõ băng tần')+
 (c.rssi?' · '+c.rssi+' dBm':'')+' <span class="muted">('+esc(c.source)+')</span></div>'}).join(''))+'</div>';load()})}
function modemDNS(){if(!confirm('Đổi DNS modem sang 1.1.1.3/1.0.0.3 lọc trang nhạy cảm cho cả nhà?'))return;
 saveModemSilent().then(function(){return api('/api/modem/dns',{Primary:'1.1.1.3',Secondary:'1.0.0.3'})}).then(function(d){showModem([d]);load()})}
function modemControl(action,extra,confirmMsg){if(confirmMsg&&!confirm(confirmMsg))return;
 var body=Object.assign({Action:action,Confirm:!!confirmMsg},extra||{});if(extra&&extra.Confirm)body.Confirm=true;
 saveModemSilent().then(function(){return api('/api/modem/control',body)}).then(function(d){if(d.error)alert(d.error);else showModem([d]);load()})}
function changeWifi(){if(!confirm('Đổi tên/mật khẩu Wi-Fi? Mọi thiết bị sẽ rớt mạng và phải nối lại.'))return;
 modemControl('wifi-ssid',{SSID:document.getElementById('wifiSSID').value,Password:document.getElementById('wifiPass').value,Confirm:true})}
function modemQoS(){modemControl('qos',{MAC:document.getElementById('qosMAC').value,Priority:document.getElementById('qosPri').value})}
function saveWifiSchedule(){api('/api/wifi/schedule',{enabled:document.getElementById('wifiSchedOn').checked,
 off_time:document.getElementById('wifiOff').value,on_time:document.getElementById('wifiOn').value,
 band:document.getElementById('wifiBand').value}).then(function(d){alert(d.message||d.error);load()})}
function loadWifi(){api('/api/wifi/center',{}).then(function(d){var c=d.current||{};
 var html='<div class="card"><b>Wi-Fi laptop:</b> '+(c.connected?esc(c.ssid)+' · '+esc(c.band||'')+' · kênh '+(c.channel||'?')+
 ' · tín hiệu '+(c.signal_pct||'?')+'%'+(c.rssi?' ('+c.rssi+' dBm ước lượng)':'')+(c.link_mbps?' · liên kết '+c.link_mbps+' Mbps':'')+
 ' · '+esc(c.security||''):'chưa nối Wi-Fi')+' <span class="muted">nguồn: '+esc(c.source||'')+'</span>'+
 (c.limitations?'<br><span class="muted">'+esc(c.limitations)+'</span>':'')+'</div>';
 html+='<div class="card"><b>Gợi ý kênh:</b> '+esc(d.recommend_24.why)+'<br>'+esc(d.recommend_5.why)+'</div>';
 html+='<h3>Mạng Wi-Fi xung quanh ('+(d.networks||[]).length+')</h3><table><tr><th>SSID</th><th>Băng tần</th><th>Kênh</th><th>Tín hiệu</th><th>Bảo mật</th></tr>'+
 (d.networks||[]).slice(0,30).map(function(n){return '<tr><td>'+esc(n.ssid)+'</td><td>'+esc(n.band||'')+'</td><td>'+(n.channel||'')+
 '</td><td>'+(n.signal_pct||'')+'%</td><td>'+esc(n.security||'')+'</td></tr>'}).join('')+'</table>';
 html+='<h3>Thiết bị trong mạng</h3><p class="muted">'+esc(d.modem_note||'')+'</p><table><tr><th>Thiết bị</th><th>MAC/IP</th><th>Trạng thái</th><th>Băng tần/RSSI</th><th>Cảnh báo</th></tr>'+
 (d.devices||[]).map(function(v){return '<tr><td>'+esc(v.name)+'<br><span class="muted">'+esc(v.source)+'</span></td><td>'+esc(v.mac)+'<br>'+esc(v.ip||'')+
 '</td><td>'+(v.online?'<span class="good">online</span>':'<span class="bad">offline</span>')+'<br><span class="muted">'+esc(v.connected||'')+'</span></td><td>'+
 esc(v.band||'chưa rõ')+(v.channel?' kênh '+v.channel:'')+(v.rssi?' · '+v.rssi+' dBm':'')+'</td><td>'+
 (v.alerts||[]).map(function(a){return '<div class="bad">'+esc(a)+'</div>'}).join('')+'</td></tr>'}).join('')+'</table>';
 var h=d.history||[];if(h.length){html+='<h3>Lịch sử đo (gần nhất)</h3>'+h.slice(-10).reverse().map(function(e){
  return '<div class="muted">'+new Date(e.at).toLocaleString('vi-VN')+' · '+esc(e.ssid||'')+' · tín hiệu '+(e.signal_pct||'?')+
  '% · modem '+(e.modem_ms?e.modem_ms.toFixed(0)+'ms':'?')+' · internet '+(e.internet_ms?e.internet_ms.toFixed(0)+'ms':'?')+
  ' · tải '+(e.down_mbps?e.down_mbps.toFixed(1)+' Mbps':'?')+'</div>'}).join('')}
 if(d.schedule){document.getElementById('wifiSchedOn').checked=!!d.schedule.enabled;
  if(d.schedule.off_time)document.getElementById('wifiOff').value=d.schedule.off_time;
  if(d.schedule.on_time)document.getElementById('wifiOn').value=d.schedule.on_time;
  if(d.schedule.band)document.getElementById('wifiBand').value=d.schedule.band}
 document.getElementById('wifiCenter').innerHTML=html})}
function wifiSpeed(){document.getElementById('wifiCenter').innerHTML='<p class="muted">Đang đo latency tới modem/internet và tải thử 1MB…</p>';
 api('/api/wifi/speed',{}).then(function(d){alert(d.message);loadWifi();load()})}
function cutNet(id,cut){api('/api/modem/cut',{DeviceID:id,Cut:cut}).then(function(d){showModem([d]);load()})}
function showModem(list){if(!list||!list.length)return;
 document.getElementById('modemResult').innerHTML=list.map(function(d){return '<div class="card"><b>'+esc(d.message)+'</b>'+
 (d.steps?'<ol>'+d.steps.map(function(s){return '<li>'+esc(s)+'</li>'}).join('')+'</ol>':'')+'</div>'}).join('')}

function catCheckboxes(prefix,cats){return (S.categories||[]).map(function(c){
 return '<label style="display:inline-block;margin-right:14px"><input type="checkbox" id="'+prefix+c.id+'" '+(cats&&cats[c.id]?'checked':'')+'> '+esc(c.label)+' <span class="muted">('+c.count+' trang mẫu)</span></label>'}).join('')}
function readCats(prefix){var cats={};(S.categories||[]).forEach(function(c){cats[c.id]=document.getElementById(prefix+c.id).checked});return cats}
function renderFilter(){
 var f=S.filter||{},dns=S.dns||{};
 document.getElementById('dnsStatus').innerHTML=dns.running?
  '<div class="good">✅ Bộ lọc đang chạy ở cổng DNS '+dns.port+' · IP laptop để đặt DNS cho thiết bị bé: <b>'+(dns.lan_ips||[]).join(', ')+'</b> · đã xử lý '+dns.queries+' truy vấn, chặn '+dns.blocked+'</div>'+(dns.error?'<div class="bad">'+esc(dns.error)+'</div>':'')
  :'<div class="bad">⛔ Bộ lọc chưa chạy. '+esc(dns.error||'')+'</div>';
 document.getElementById('fEnabled').checked=!!f.enabled;
 document.getElementById('fPort').value=f.port||53;
 document.getElementById('fFallback').value=f.fallback_port||5353;
 document.getElementById('fUpstream').value=(f.upstream||[]).join(', ');
 document.getElementById('fSafeSearch').checked=!!f.safesearch;
 document.getElementById('fLogAllowed').checked=!!f.log_allowed;
 document.getElementById('filterCats').innerHTML=(S.kids||[]).map(function(k){
  return '<div class="kid" style="border-left-color:'+esc(k.color)+'"><b>'+esc(k.name)+'</b><div>'+
  catCheckboxes('cat-'+k.id+'-',k.filter_cats||S.default_cats)+'</div>'+
  '<button class="ok" onclick="saveKidCats(\''+k.id+'\')">Lưu nhóm cho '+esc(k.name)+'</button></div>'}).join('')||'<p class="muted">Thêm bé trước để chọn nhóm chặn.</p>';
 document.getElementById('fDevice').innerHTML=(S.devices||[]).map(function(d){
  return '<option value="'+d.id+'">'+esc(d.name)+' ('+esc(kidName(d.kid_id))+')'+(d.filter_cats?' — đang có thiết lập riêng':' — theo bé')+'</option>'}).join('');
 document.getElementById('testKid').innerHTML='<option value="">Mặc định an toàn</option>'+(S.kids||[]).map(function(k){
  return '<option value="'+k.id+'">'+esc(k.name)+'</option>'}).join('');
 function listHTML(list,kind){return (list&&list.length)?list.map(function(d){
  return '<div class="row"><span>'+esc(d)+'</span><button class="ghost" onclick="removeList(\''+kind+'\',\''+esc(d)+'\')">Xoá</button></div>'}).join(''):'<p class="muted">Trống</p>'}
 document.getElementById('blockList').innerHTML=listHTML(f.custom_block,'block');
 document.getElementById('whiteList').innerHTML=listHTML(f.whitelist,'white');
 document.getElementById('blockLog').innerHTML=(S.block_log&&S.block_log.length)?
  '<table><tr><th>Thời gian</th><th>Bé / thiết bị</th><th>Trang</th><th>Nhóm</th></tr>'+
  S.block_log.map(function(e){return '<tr><td>'+new Date(e.at).toLocaleString('vi-VN')+'</td><td>'+esc(e.kid_name||'')+' '+esc(e.device||'')+' <span class="muted">'+esc(e.client_ip)+'</span></td><td class="'+(e.blocked?'bad':'good')+'">'+(e.blocked?'🚫 ':'✅ ')+esc(e.domain)+'</td><td>'+esc(e.category)+'</td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có trang nào bị chặn.</p>';
}
function saveFilter(){api('/api/filter/save',{Enabled:document.getElementById('fEnabled').checked,
 Port:+document.getElementById('fPort').value,FallbackPort:+document.getElementById('fFallback').value,
 Upstream:document.getElementById('fUpstream').value,SafeSearch:document.getElementById('fSafeSearch').checked,
 LogAllowed:document.getElementById('fLogAllowed').checked}).then(function(d){
  alert(d.dns&&d.dns.running?'Bộ lọc đang chạy ở cổng '+d.dns.port:'Bộ lọc chưa chạy: '+((d.dns||{}).error||''));load()})}
function saveKidCats(id){api('/api/filter/cats',{KidID:id,Cats:readCats('cat-'+id+'-')}).then(function(){alert('Đã lưu nhóm chặn');load()})}
function renderDeviceCats(){var id=document.getElementById('fDevice').value;if(!id)return;
 var d=S.devices.find(function(x){return x.id===id});var k=S.kids.find(function(x){return x.id===d.kid_id});
 var cats=d.filter_cats||(k&&k.filter_cats)||S.default_cats;
 document.getElementById('deviceCats').innerHTML='<div class="kid"><b>'+esc(d.name)+'</b>'+(d.filter_cats?' (thiết lập riêng)':' (đang theo bé)')+
 '<div>'+catCheckboxes('dcat-',cats)+'</div><button class="ok" onclick="saveDeviceCats()">Lưu nhóm cho thiết bị này</button></div>'}
function saveDeviceCats(){api('/api/filter/cats',{DeviceID:document.getElementById('fDevice').value,Cats:readCats('dcat-')})
 .then(function(){alert('Đã lưu nhóm chặn cho thiết bị');load()})}
function deviceFollowKid(){api('/api/filter/cats',{DeviceID:document.getElementById('fDevice').value,follow_kid:true})
 .then(function(){alert('Thiết bị đã theo thiết lập của bé');load()})}
function addList(kind){var el=document.getElementById(kind==='block'?'blockDomain':'whiteDomain');
 api('/api/filter/list',{Kind:kind,Domain:el.value}).then(function(d){if(d.error)alert(d.error);else{el.value='';load()}})}
function removeList(kind,domain){api('/api/filter/list',{Kind:kind,Domain:domain,Remove:true}).then(load)}
function importList(kind){var el=document.getElementById(kind==='block'?'blockImport':'whiteImport');
 api('/api/filter/import',{Kind:kind,Text:el.value}).then(function(d){alert('Đã nhập '+d.added+' trang, bỏ qua '+d.skipped);el.value='';load()})}
function exportList(kind){fetch('/api/filter/export?kind='+kind,{headers:{'X-Token':token}}).then(function(r){return r.blob()})
 .then(function(b){var a=document.createElement('a');a.href=URL.createObjectURL(b);
 a.download=kind==='block'?'danh-sach-cam.txt':'danh-sach-trang.txt';a.click()})}
function testDomain(){api('/api/filter/test',{Domain:document.getElementById('testDomain').value,
 KidID:document.getElementById('testKid').value}).then(function(d){
 document.getElementById('testResult').innerHTML=d.error?'<div class="bad">'+esc(d.error)+'</div>':
 '<div class="card"><b class="'+(d.blocked?'bad':'good')+'">'+(d.blocked?'🚫 BỊ CHẶN':'✅ CHO QUA')+'</b> '+esc(d.domain)+
 '<br>Nhóm/quy tắc: '+esc(d.category)+(d.rule?' · khớp '+esc(d.rule):'')+'<br><span class="muted">'+esc(d.reason)+'</span></div>'})}
function clearBlockLog(){if(confirm('Xoá toàn bộ nhật ký chặn?'))api('/api/filter/log/clear',{}).then(load)}


var kindLabels={'dien-thoai':'📱 Điện thoại','tv':'📺 TV','camera':'📷 Camera','modem':'🌐 Modem/router','may-tinh':'💻 Máy tính','may-tinh-bang':'📱 Máy tính bảng','khac':'❔ Chưa rõ'};
var ownerLabels={'be':'Của bé','nguoi-nha':'Người nhà','khach':'Khách','chua-ro':'Chưa rõ'};
function usageFor(ip){return (S.usage||[]).find(function(u){return u.client_ip===ip})}
function renderNetwork(){
 var cfg=S.scan_config||{},st=S.scan||{};
 document.getElementById('scanRange').value=cfg.range||'';
 document.getElementById('scanInterval').value=cfg.interval_min||5;
 document.getElementById('scanAuto').checked=!!cfg.auto;
 document.getElementById('scanStatus').innerHTML=st.scanning?
  '<div class="good">⏳ Đang quét '+esc(st.range)+': '+st.done+'/'+st.total+' địa chỉ, đã thấy '+st.found+' thiết bị online... Bấm Làm mới để xem tiến trình.</div>'
  :(st.last_scan&&st.last_scan!=='0001-01-01T00:00:00Z'?
   '<div class="muted">Lượt quét gần nhất: '+new Date(st.last_scan).toLocaleString('vi-VN')+' · dải '+esc(st.range||'')+' · thấy '+st.found+' thiết bị online.</div>'
   :'<p class="muted">Chưa quét lần nào. Bấm Quét ngay (khoảng vài chục giây cho mạng nhà).</p>')+
   (st.last_error?'<div class="bad">'+esc(st.last_error)+'</div>':'');
 var alerts=(S.net_alerts||[]).filter(function(a){return !a.acked});
 document.getElementById('netAlerts').innerHTML=alerts.length?
  '<div class="card" style="border-color:#b91c1c"><b class="bad">⚠️ '+alerts.length+' thiết bị lạ mới xuất hiện trong mạng nhà!</b>'+
  alerts.map(function(a){return '<div class="row"><span>'+new Date(a.at).toLocaleString('vi-VN')+' · '+esc(a.detail)+'</span>'+
   '<button class="ghost" onclick="ackAlert(\''+a.id+'\')">Đã biết</button></div>'}).join('')+
  '<div class="row"><button class="ghost" onclick="ackAlert(\'\',true)">Đánh dấu đã biết tất cả</button></div>'+
  '<p class="muted">Lưu thiết bị kèm tên/ghi chú ở danh sách dưới để lần sau không cảnh báo nữa. Thiết bị không phải của nhà: đổi mật khẩu Wi-Fi.</p></div>':'';
 var q=(document.getElementById('netSearch').value||'').toLowerCase();
 var f=document.getElementById('netFilter').value,sort=document.getElementById('netSort').value;
 var list=(S.net_devices||[]).filter(function(d){
  if(f==='online'&&!d.online)return false;
  if(f==='offline'&&d.online)return false;
  if(f==='trusted'&&!d.trusted)return false;
  if(['be','nguoi-nha','khach','chua-ro'].indexOf(f)>=0&&d.owner_type!==f)return false;
  if(q){var hay=[d.name,d.note,d.ip,d.mac,d.vendor,d.hostname,kindLabels[d.kind_guess]||''].join(' ').toLowerCase();
   if(hay.indexOf(q)<0)return false}
  return true});
 list.sort(function(a,b){
  if(sort==='name')return (a.name||a.hostname||a.ip).localeCompare(b.name||b.hostname||b.ip);
  if(sort==='ip')return a.ip.localeCompare(b.ip,undefined,{numeric:true});
  if(sort==='seen')return new Date(b.last_seen)-new Date(a.last_seen);
  if(a.online!==b.online)return a.online?-1:1;
  return new Date(b.last_seen)-new Date(a.last_seen)});
 var kidOpts=function(sel){return '<option value="">— chọn bé —</option>'+(S.kids||[]).map(function(k){
  return '<option value="'+k.id+'"'+(k.id===sel?' selected':'')+'>'+esc(k.name)+'</option>'}).join('')};
 document.getElementById('netDevices').innerHTML=list.length?list.map(function(d){
  var u=usageFor(d.ip);
  var usage=u?'<div class="muted">Đang dùng gần đây: '+Object.keys(u.groups).map(function(g){return esc(g)+' ×'+u.groups[g]}).join(' · ')+
   (u.blocked?' · <span class="bad">bị chặn '+u.blocked+'</span>':'')+'<br>'+
   u.recent.slice(0,5).map(function(e){return (e.blocked?'🚫 ':'')+esc(e.domain)}).join(', ')+'</div>':'';
  var hist=(d.history||[]).slice(-6).reverse().map(function(h){
   return (h.online?'🟢 online ':'⚪ offline ')+new Date(h.at).toLocaleString('vi-VN')}).join(' · ');
  return '<div class="kid" style="border-left-color:'+(d.online?'#15803d':'#475569')+'">'+
  '<div><b>'+(d.online?'🟢':'⚪')+' '+esc(d.name||d.hostname||'Thiết bị chưa đặt tên')+'</b> · '+(kindLabels[d.kind_guess]||d.kind_guess)+' <span class="muted">(đoán: '+esc(d.kind_why||'')+')</span>'+
  (d.trusted?' · <span class="good">✔ tin cậy</span>':'')+(d.saved?'':' · <span class="bad">chưa lưu</span>')+'</div>'+
  '<div class="muted">IP '+esc(d.ip)+' · MAC '+esc(d.mac||'chưa lấy được')+' · '+esc(d.vendor||'')+
  (d.hostname?' · tên máy '+esc(d.hostname):'')+
  (d.open_ports&&d.open_ports.length?' · cổng mở '+d.open_ports.join(', '):'')+'</div>'+
  '<div class="muted">Lần cuối thấy: '+new Date(d.last_seen).toLocaleString('vi-VN')+' · lần đầu: '+new Date(d.first_seen).toLocaleString('vi-VN')+'</div>'+
  (hist?'<div class="muted">Lịch sử: '+hist+'</div>':'')+usage+
  '<div class="row"><div><label>Tên tự đặt</label><input id="nd-name-'+d.id+'" value="'+esc(d.name||'')+'" placeholder="TV phòng khách"></div>'+
  '<div><label>Ghi chú</label><input id="nd-note-'+d.id+'" value="'+esc(d.note||'')+'" placeholder="Của bé lớn, mua 2025..."></div>'+
  '<div><label>Chủ thiết bị</label><select id="nd-owner-'+d.id+'">'+
  ['be','nguoi-nha','khach','chua-ro'].map(function(o){return '<option value="'+o+'"'+(d.owner_type===o?' selected':'')+'>'+ownerLabels[o]+'</option>'}).join('')+'</select></div>'+
  '<div><label>Bé</label><select id="nd-kid-'+d.id+'">'+kidOpts(d.kid_id)+'</select></div>'+
  '<label><input type="checkbox" id="nd-trusted-'+d.id+'"'+(d.trusted?' checked':'')+'> Tin cậy</label></div>'+
  '<div class="row"><button class="ok" onclick="saveNetDevice(\''+d.id+'\')">💾 Lưu thiết bị + ghi chú</button>'+
  '<button onclick="assignKid(\''+d.id+'\')">Gán thành thiết bị của bé</button>'+
  '<button class="ghost" onclick="delNetDevice(\''+d.id+'\')">Quên thiết bị</button></div></div>'}).join('')
  :'<p class="muted">Chưa có thiết bị nào trong danh sách. Bấm Quét ngay để quét mạng nhà.</p>';
 var usageAll=S.usage||[];
 document.getElementById('usageList').innerHTML=usageAll.length?usageAll.map(function(u){
  var nd=(S.net_devices||[]).find(function(d){return d.ip===u.client_ip});
  return '<div class="kid"><b>'+esc((nd&&(nd.name||nd.hostname))||u.device||u.client_ip)+'</b> <span class="muted">'+esc(u.client_ip)+'</span>'+
  '<div>'+Object.keys(u.groups).map(function(g){return esc(g)+' ×'+u.groups[g]}).join(' · ')+
  (u.blocked?' · <span class="bad">🚫 bị chặn '+u.blocked+'</span>':'')+'</div>'+
  '<div class="muted">Gần đây: '+u.recent.map(function(e){return (e.blocked?'🚫 ':'')+esc(e.domain)+' ('+esc(e.category)+')'}).join(', ')+'</div></div>'}).join('')
  :'<p class="muted">Chưa có dữ liệu sử dụng. Bật "Ghi cả truy cập hợp lệ" trong mục Chặn trang nhạy cảm và đặt DNS thiết bị bé về IP laptop.</p>';
}
function saveScanConfig(){api('/api/scan/config',{Range:document.getElementById('scanRange').value,
 IntervalMin:+document.getElementById('scanInterval').value,Auto:document.getElementById('scanAuto').checked})
 .then(function(d){alert(d.error||'Đã lưu cấu hình quét');load()})}
function startScan(){saveScanConfigSilent();api('/api/scan/start',{Range:document.getElementById('scanRange').value})
 .then(function(d){if(d.error)alert(d.error);else{alert('Đang quét mạng nhà, chờ vài chục giây rồi bấm Làm mới');load()}})}
function saveScanConfigSilent(){api('/api/scan/config',{Range:document.getElementById('scanRange').value,
 IntervalMin:+document.getElementById('scanInterval').value,Auto:document.getElementById('scanAuto').checked})}
function saveNetDevice(id){api('/api/netdevice/save',{ID:id,
 Name:document.getElementById('nd-name-'+id).value,Note:document.getElementById('nd-note-'+id).value,
 OwnerType:document.getElementById('nd-owner-'+id).value,KidID:document.getElementById('nd-kid-'+id).value,
 Trusted:document.getElementById('nd-trusted-'+id).checked})
 .then(function(d){alert(d.error||'Đã lưu thiết bị + ghi chú');load()})}
function assignKid(id){var kidId=document.getElementById('nd-kid-'+id).value;
 if(!kidId){alert('Chọn bé ở ô Bé trước đã nhé');return}
 api('/api/netdevice/assign-kid',{ID:id,KidID:kidId,Name:document.getElementById('nd-name-'+id).value})
 .then(function(d){if(d.error)alert(d.error);else alert('Đã gán thành thiết bị của bé. Mã trang bé: '+d.code);load()})}
function delNetDevice(id){if(confirm('Quên thiết bị này? Nếu còn online, lượt quét sau sẽ cảnh báo như thiết bị lạ.'))
 api('/api/netdevice/delete',{ID:id}).then(load)}
function ackAlert(id,all){api('/api/netalert/ack',{ID:id,All:!!all}).then(load)}


var notifyEventLabels={'vi-pham':'⚠️ Bé vi phạm','xin-gio':'🙏 Xin thêm giờ / hoàn thành nhiệm vụ','thiet-bi-la':'📡 Thiết bị lạ vào mạng','trang-chan':'🛡️ Trang nhạy cảm bị chặn','khoa':'🔒 Hết giờ / khóa thiết bị','lach':'🕵️ Cảnh báo lách / agent'};
function renderV04(){
 var n=S.notify||{};
 document.getElementById('nTgOn').checked=!!n.telegram_enabled;
 document.getElementById('nTgChat').value=n.telegram_chat_id||'';
 document.getElementById('nTgToken').placeholder=n.has_telegram_token?'Đã lưu token (để trống nếu không đổi)':'Dán token từ BotFather';
 document.getElementById('nEmOn').checked=!!n.email_enabled;
 document.getElementById('nSmtpHost').value=n.smtp_host||'';
 document.getElementById('nSmtpPort').value=n.smtp_port||587;
 document.getElementById('nSmtpUser').value=n.smtp_user||'';
 document.getElementById('nEmailTo').value=n.email_to||'';
 document.getElementById('nSmtpPass').placeholder=n.has_smtp_pass?'Đã lưu mật khẩu (để trống nếu không đổi)':'Mật khẩu ứng dụng';
 document.getElementById('notifyEvents').innerHTML=Object.keys(notifyEventLabels).map(function(k){
  return '<label style="display:inline-block;margin-right:16px"><input type="checkbox" id="nev-'+k+'" '+(n.events&&n.events[k]?'checked':'')+'> '+notifyEventLabels[k]+'</label>'}).join('');
 document.getElementById('notifyLogs').innerHTML=(S.notify_logs||[]).map(function(l){
  return '<div class="'+(l.ok?'muted':'bad')+'">'+new Date(l.at).toLocaleString('vi-VN')+' · '+esc(l.channel)+' · '+esc(l.title)+' · '+esc(l.result)+'</div>'}).join('')||'<p class="muted">Chưa gửi thông báo nào.</p>';
 // Báo cáo tuần
 var wr=S.week_report||{kids:[]};
 document.getElementById('weekReport').innerHTML='<p class="muted">Tuần '+esc(wr.from)+' → '+esc(wr.to)+'</p>'+
  (wr.kids||[]).map(function(k){
   var max=Math.max.apply(null,k.days.map(function(d){return d.used_min}).concat([60]));
   return '<div class="kid"><b>'+esc(k.name)+'</b> ('+k.age+' tuổi) · tổng <b>'+k.total_min+' phút</b>'+
   ' · tuần trước '+k.prev_total_min+' phút ('+(k.change_pct>=0?'+':'')+k.change_pct+'%)'+
   ' · vi phạm '+k.violations+' · trang bị chặn '+k.blocked+' · điểm '+k.points+' '+esc(k.badge)+
   k.days.map(function(d){return '<div class="row"><span style="width:170px">'+esc(d.weekday)+' '+d.day.slice(5)+'</span>'+
    '<span style="display:inline-block;height:16px;background:#f5b301;border-radius:4px;width:'+Math.round(d.used_min/max*260)+'px"></span><span>'+d.used_min+'p</span></div>'}).join('')+
   (Object.keys(k.categories||{}).length?'<div class="muted">Nhóm nội dung: '+Object.keys(k.categories).map(function(c){return esc(c)+' ×'+k.categories[c]}).join(' · ')+'</div>':'')+
   k.suggestions.map(function(x){return '<div class="good">💡 '+esc(x)+'</div>'}).join('')+'</div>'}).join('')||'<p class="muted">Chưa có bé.</p>';
 // Nhiệm vụ + điểm
 document.getElementById('taskKid').innerHTML=(S.kids||[]).map(function(k){return '<option value="'+k.id+'">'+esc(k.name)+'</option>'}).join('');
 document.getElementById('pointsPer15').value=(S.task_config||{}).points_per_15min||10;
 var stLabels={'giao':'Đã giao','cho-duyet':'⏳ Chờ duyệt','duyet':'✅ Đã duyệt','tu-choi':'Từ chối'};
 document.getElementById('tasks').innerHTML=(S.tasks||[]).length?
  '<table><tr><th>Nhiệm vụ</th><th>Bé</th><th>Điểm</th><th>Hạn</th><th>Trạng thái</th><th></th></tr>'+
  S.tasks.map(function(t){return '<tr><td>'+esc(t.title)+(t.repeat!=='khong'?' <span class="muted">('+(t.repeat==='hang-ngay'?'hàng ngày':'hàng tuần')+')</span>':'')+
   (t.note?'<br><span class="muted">Bé ghi: '+esc(t.note)+'</span>':'')+
   (t.photo?'<br><a style="color:#ffd75e" target="_blank" href="/api/task/photo?name='+encodeURIComponent(t.photo)+'&token='+token+'">📷 Ảnh xác nhận</a>':'')+
   '</td><td>'+esc(kidName(t.kid_id))+'</td><td>'+t.points+'</td><td>'+esc(t.due||'—')+'</td><td>'+(stLabels[t.status]||t.status)+
   (t.decided_by?'<br><span class="muted">bởi '+esc(t.decided_by)+'</span>':'')+'</td><td>'+
   (t.status==='cho-duyet'?'<button class="ok" onclick="decideTask(\''+t.id+'\',true)">Duyệt +'+t.points+'đ</button> <button class="warn" onclick="decideTask(\''+t.id+'\',false)">Trả lại</button> ':'')+
   '<button class="ghost" onclick="delTask(\''+t.id+'\')">Xoá</button></td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có nhiệm vụ nào.</p>';
 document.getElementById('pointsBoard').innerHTML='<h3>Bảng thành tích</h3>'+((S.kids||[]).map(function(k){
  var kw=(wr.kids||[]).find(function(x){return x.kid_id===k.id})||{};
  return '<div class="row"><span><b>'+esc(k.name)+'</b> · '+(kw.badge||'')+' · <b>'+(k.points||0)+' điểm</b> (tổng đã kiếm '+(k.points_total||0)+')</span>'+
  [15,30,60].map(function(m){return '<button class="ghost" onclick="redeem(\''+k.id+'\','+m+')">Đổi '+m+' phút</button>'}).join('')+'</div>'}).join('')||'<p class="muted">Chưa có bé.</p>');
 // Lịch sự kiện
 document.getElementById('sdKid').innerHTML='<option value="">Mọi bé</option>'+(S.kids||[]).map(function(k){return '<option value="'+k.id+'">'+esc(k.name)+'</option>'}).join('');
 var kindLabels2={'thi':'📝 Thi cử','nghi-le':'🎉 Nghỉ lễ','hoc-them':'📚 Học thêm','an-com':'🍚 Giờ ăn không màn hình','tuy-chinh':'⚙️ Tuỳ chỉnh'};
 document.getElementById('specialDays').innerHTML=(S.special_days||[]).length?
  '<table><tr><th>Sự kiện</th><th>Loại</th><th>Bé</th><th>Ngày</th><th>Chi tiết</th><th></th></tr>'+
  S.special_days.map(function(d){var det=[];
   if(d.limit_min!=null)det.push('tối đa '+d.limit_min+'p');
   if(d.play_start||d.play_end)det.push('chơi '+(d.play_start||'…')+'–'+(d.play_end||'…'));
   if(d.bedtime)det.push('ngủ '+d.bedtime);
   if(d.no_screen_start)det.push('không màn hình '+d.no_screen_start+'–'+d.no_screen_end);
   return '<tr><td><b>'+esc(d.name)+'</b></td><td>'+(kindLabels2[d.kind]||d.kind)+'</td><td>'+(d.kid_id?esc(kidName(d.kid_id)):'Mọi bé')+
   '</td><td>'+d.from+' → '+d.to+'</td><td class="muted">'+det.join(' · ')+' · ưu tiên '+d.priority+'</td>'+
   '<td><button class="ghost" onclick="delSpecialDay(\''+d.id+'\')">Xoá</button></td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có sự kiện nào.</p>';
 // Hồ sơ bố mẹ
 var me=S.me||{};
 document.getElementById('meInfo').innerHTML='<p class="muted">Đang đăng nhập: <b>'+esc(me.name||'')+'</b> ('+esc(me.username||'')+') · vai trò '+esc(me.role||'')+'</p>';
 var roleLabels={'quan-tri':'Quản trị','duyet':'Duyệt','xem':'Chỉ xem'};
 document.getElementById('parents').innerHTML=(S.parents||[]).length?
  '<table><tr><th>Hồ sơ</th><th>Tên đăng nhập</th><th>Vai trò</th><th></th></tr>'+
  S.parents.map(function(p){return '<tr><td>'+esc(p.name)+'</td><td>'+esc(p.username)+'</td><td>'+(roleLabels[p.role]||p.role)+'</td>'+
  '<td><button class="ghost" onclick="delParent(\''+p.id+'\')">Xoá</button></td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có hồ sơ phụ, đang dùng tài khoản quản trị gốc.</p>';
 document.getElementById('auditLogs').innerHTML=(S.audit_logs||[]).map(function(l){
  return '<div class="muted">'+new Date(l.at).toLocaleString('vi-VN')+' · <b>'+esc(l.who)+'</b> · '+esc(l.detail)+'</div>'}).join('')||'<p class="muted">Chưa có thao tác nào được ghi.</p>';
}
function saveNotify(){var events={};Object.keys(notifyEventLabels).forEach(function(k){events[k]=document.getElementById('nev-'+k).checked});
 api('/api/notify/save',{TelegramEnabled:document.getElementById('nTgOn').checked,
 TelegramToken:document.getElementById('nTgToken').value,TelegramChatID:document.getElementById('nTgChat').value,
 EmailEnabled:document.getElementById('nEmOn').checked,SMTPHost:document.getElementById('nSmtpHost').value,
 SMTPPort:+document.getElementById('nSmtpPort').value,SMTPUser:document.getElementById('nSmtpUser').value,
 SMTPPass:document.getElementById('nSmtpPass').value,EmailFrom:document.getElementById('nSmtpUser').value,
 EmailTo:document.getElementById('nEmailTo').value,Events:events})
 .then(function(d){document.getElementById('nTgToken').value='';document.getElementById('nSmtpPass').value='';
  alert(d.error||'Đã lưu cấu hình thông báo');load()})}
function testNotify(ch){saveNotifySilent().then(function(){api('/api/notify/test',{Channel:ch}).then(function(d){
 document.getElementById('notifyResult').innerHTML='<div class="'+(d.ok?'good':'bad')+'">'+esc(d.message||d.error||'')+'</div>';load()})})}
function saveNotifySilent(){var events={};Object.keys(notifyEventLabels).forEach(function(k){events[k]=document.getElementById('nev-'+k).checked});
 return api('/api/notify/save',{TelegramEnabled:document.getElementById('nTgOn').checked,
 TelegramToken:document.getElementById('nTgToken').value,TelegramChatID:document.getElementById('nTgChat').value,
 EmailEnabled:document.getElementById('nEmOn').checked,SMTPHost:document.getElementById('nSmtpHost').value,
 SMTPPort:+document.getElementById('nSmtpPort').value,SMTPUser:document.getElementById('nSmtpUser').value,
 SMTPPass:document.getElementById('nSmtpPass').value,EmailFrom:document.getElementById('nSmtpUser').value,
 EmailTo:document.getElementById('nEmailTo').value,Events:events})}
function downloadReport(kind){fetch('/api/report/'+kind,{headers:{'X-Token':token}}).then(function(r){return r.blob()})
 .then(function(b){var a=document.createElement('a');a.href=URL.createObjectURL(b);
 a.download='bao-cao-tuan-quangdev-kids.'+kind;a.click()})}
function saveTask(){api('/api/task',{KidID:document.getElementById('taskKid').value,
 Title:document.getElementById('taskTitle').value,Points:+document.getElementById('taskPoints').value,
 Due:document.getElementById('taskDue').value,Repeat:document.getElementById('taskRepeat').value})
 .then(function(d){alert(d.error||'Đã giao nhiệm vụ');load()})}
function decideTask(id,ok){api('/api/task/decide',{ID:id,Approve:ok}).then(load)}
function delTask(id){if(confirm('Xoá nhiệm vụ này?'))api('/api/task/delete',{ID:id}).then(load)}
function redeem(kidId,min){api('/api/task/redeem',{KidID:kidId,Min:min})
 .then(function(d){alert(d.error||('Đã đổi '+min+' phút chơi hôm nay, còn '+d.points_left+' điểm'));load()})}
function saveTaskConfig(){api('/api/task/config',{PointsPer15Min:+document.getElementById('pointsPer15').value})
 .then(function(){alert('Đã lưu tỷ lệ đổi điểm');load()})}
function saveSpecialDay(){var lim=document.getElementById('sdLimit').value;
 var body={Name:document.getElementById('sdName').value,Kind:document.getElementById('sdKind').value,
 KidID:document.getElementById('sdKid').value,From:document.getElementById('sdFrom').value,
 To:document.getElementById('sdTo').value,PlayStart:document.getElementById('sdPlayStart').value,
 PlayEnd:document.getElementById('sdPlayEnd').value,Bedtime:document.getElementById('sdBed').value,
 NoScreenStart:document.getElementById('sdNoStart').value,NoScreenEnd:document.getElementById('sdNoEnd').value,
 Priority:+document.getElementById('sdPriority').value};
 if(lim!=='')body.LimitMin=+lim;
 api('/api/specialday',body).then(function(d){alert(d.error||'Đã lưu sự kiện');load()})}
function delSpecialDay(id){if(confirm('Xoá sự kiện này?'))api('/api/specialday/delete',{ID:id}).then(load)}
function saveParent(){api('/api/parent',{Name:document.getElementById('parName').value,
 Username:document.getElementById('parUser').value,Password:document.getElementById('parPass').value,
 Role:document.getElementById('parRole').value})
 .then(function(d){document.getElementById('parPass').value='';alert(d.error||'Đã thêm hồ sơ bố mẹ');load()})}
function delParent(id){if(confirm('Xoá hồ sơ này?'))api('/api/parent/delete',{ID:id}).then(load)}

function saveSettings(){api('/api/settings',{PIN:document.getElementById('newPIN').value,AdminPassword:document.getElementById('newAdmin').value})
 .then(function(d){alert(d.error||'Đã lưu cài đặt')})}
function backup(){fetch('/api/backup',{headers:{'X-Token':token}}).then(function(r){return r.blob()}).then(function(b){
 var a=document.createElement('a');a.href=URL.createObjectURL(b);a.download='quangdev-kids-backup.json';a.click()})}
function restore(){var f=document.getElementById('restoreFile').files[0];if(!f)return;f.text().then(function(t){
 fetch('/api/restore',{method:'POST',headers:{'X-Token':token},body:t}).then(function(){alert('Đã khôi phục');load()})})}
function shutdownApp(){if(confirm('Thoát hẳn QuangDev Kids? Trang bé và hẹn giờ sẽ dừng.'))api('/api/shutdown',{}).then(function(){document.body.innerHTML='<main><h1>Đã thoát QuangDev Kids</h1></main>'})}
if(token)load();
` + remoteJS + `
var agentAlertLabels={'vpn':'🕵️ Bật VPN','doi-dns':'🕵️ Đổi DNS','doi-mac':'🕵️ Đổi MAC','mang-di-dong':'📶 Mạng di động','het-gio-app':'⏰ Hết giới hạn ứng dụng','ra-vung':'📍 Rời vùng an toàn','vao-vung':'📍 Vào vùng an toàn','ghep-noi':'🔗 Ghép nối mới'};
function makePairCode(){api('/api/agent/pair-code',{kid_id:document.getElementById('agentKid').value}).then(function(d){
 if(d.error){alert(d.error);return}
 document.getElementById('pairResult').innerHTML='<div class="card" style="text-align:center"><div class="muted">Mã ghép nối cho '+esc(d.kid_name)+' (hết hạn '+new Date(d.expires_at).toLocaleTimeString('vi-VN')+', dùng một lần)</div>'+
 '<div style="font-size:44px;font-weight:800;letter-spacing:6px">'+esc(d.code)+'</div>'+
 '<div class="muted">Mở app QuangDev Kids Agent trên thiết bị của bé, nhập địa chỉ máy chủ <b>http://'+esc(location.hostname)+':8795</b> và mã này. Nội dung QR: '+esc(d.qr_payload)+'</div></div>'})}
function agentCmd(id,action){var note='';if(action==='message'){note=prompt('Tin nhắn gửi tới thiết bị của bé:','');if(!note)return}
 if(action==='lock')note=prompt('Lý do khóa (hiện trên thiết bị bé):','Bố mẹ khóa thiết bị')||'';
 api('/api/agent/command',{id:id,action:action,note:note}).then(function(d){alert(d.note||'Đã gửi lệnh');load()})}
function agentLoc(id,on){api('/api/agent/save',{id:id,location_enabled:on}).then(load)}
function delAgent(id){if(confirm('Thu hồi ghép nối thiết bị này? Agent sẽ mất quyền đồng bộ.'))api('/api/agent/delete',{ID:id}).then(load)}
function saveAppRule(){api('/api/agent/app-rule',{kid_id:document.getElementById('ruleKid').value,rule:{package:document.getElementById('rulePkg').value.trim(),
 name:document.getElementById('ruleName').value.trim(),mode:document.getElementById('ruleMode').value,limit_min:+document.getElementById('ruleLimit').value}})
 .then(function(d){if(d.error)alert(d.error);else load()})}
function delAppRule(kidId,pkg){api('/api/agent/app-rule',{kid_id:kidId,rule:{package:pkg},delete:true}).then(load)}
function saveZone(){api('/api/agent/zone',{zone:{kid_id:document.getElementById('zoneKid').value,name:document.getElementById('zoneName').value.trim(),
 lat:parseFloat(document.getElementById('zoneLat').value),lng:parseFloat(document.getElementById('zoneLng').value),
 radius_m:+document.getElementById('zoneRadius').value}}).then(function(d){if(d.error)alert(d.error);else load()})}
function delZone(id){api('/api/agent/zone',{zone:{id:id},delete:true}).then(load)}
function ackAgentAlerts(){api('/api/agent/alert/ack',{ID:''}).then(load)}
function renderAgent(){
 var kidOpts=(S.kids||[]).map(function(k){return '<option value="'+k.id+'">'+esc(k.name)+'</option>'}).join('');
 ['agentKid','ruleKid','zoneKid'].forEach(function(id){var el=document.getElementById(id);var v=el.value;el.innerHTML=kidOpts;if(v)el.value=v});
 document.getElementById('agents').innerHTML=(S.agents||[]).length?'<table><tr><th>Thiết bị</th><th>Bé</th><th>Trạng thái</th><th>Mạng / pin</th><th>Vị trí</th><th></th></tr>'+
  S.agents.map(function(a){return '<tr><td><b>'+esc(a.name)+'</b><br><span class="muted">'+esc(a.platform)+' · '+esc(a.model||'')+' · agent v'+esc(a.app_version||'?')+'</span></td>'+
  '<td>'+esc(kidName(a.kid_id))+'</td><td>'+(a.online?'<span class="good">Online</span>':'<span class="bad">Offline</span>')+
  '<br><span class="muted">thấy lúc '+new Date(a.last_seen).toLocaleString('vi-VN')+'</span>'+
  (a.locked?'<br><span class="bad">Đang khóa: '+esc(a.lock_note)+'</span>':'')+
  (a.foreground_package?'<br><span class="muted">Đang mở: '+esc(a.foreground_package)+'</span>':'')+'</td>'+
  '<td>'+esc(a.network_type||'?')+(a.vpn?' <span class="bad">VPN</span>':'')+'<br><span class="muted">Pin '+a.battery+'%'+(a.dns?'<br>DNS: '+esc(a.dns):'')+'</span></td>'+
  '<td>'+(a.location_enabled?(a.last_lat?esc(a.last_lat.toFixed(5))+', '+esc(a.last_lng.toFixed(5))+'<br><span class="muted">'+new Date(a.last_loc_at).toLocaleString('vi-VN')+
   (a.inside_zone?'<br>Trong vùng: '+esc(a.inside_zone):'<br>Ngoài vùng an toàn')+'</span>':'<span class="muted">Chưa có vị trí</span>'):'<span class="muted">Đang tắt</span>')+
  '<br><button class="ghost" onclick="agentLoc(\''+a.id+'\','+(!a.location_enabled)+')">'+(a.location_enabled?'Tắt vị trí':'Bật vị trí')+'</button></td>'+
  '<td><button class="warn" onclick="agentCmd(\''+a.id+'\',\'lock\')">Khóa</button> <button class="ok" onclick="agentCmd(\''+a.id+'\',\'unlock\')">Mở</button> '+
  '<button class="ghost" onclick="agentCmd(\''+a.id+'\',\'message\')">Nhắn</button> <button class="ghost" onclick="delAgent(\''+a.id+'\')">Thu hồi</button></td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có thiết bị agent nào. Tạo mã ghép nối ở trên rồi nhập vào app trên điện thoại/TV Android của bé.</p>';
 var alerts=S.agent_alerts||[];
 document.getElementById('agentAlerts').innerHTML=(alerts.length?alerts.slice(0,15).map(function(al){
  return '<div class="'+(al.ack?'muted':'bad')+'">'+new Date(al.at).toLocaleString('vi-VN')+' · '+(agentAlertLabels[al.kind]||esc(al.kind))+' · '+esc(kidName(al.kid_id))+': '+esc(al.detail)+'</div>'}).join('')+
  '<div class="row"><button class="ghost" onclick="ackAgentAlerts()">Đánh dấu đã xem tất cả</button></div>'
  :'<p class="muted">Chưa có cảnh báo nào.</p>');
 document.getElementById('appRules').innerHTML=(S.kids||[]).map(function(k){
  var rules=k.app_rules||[];if(!rules.length)return '';
  return '<div><b>'+esc(k.name)+'</b>: '+rules.map(function(r){return esc(r.name)+' ('+esc(r.package)+') — '+
   (r.mode==='cam'?'<span class="bad">cấm hẳn</span>':r.mode==='trang'?'<span class="good">danh sách trắng</span>':'tối đa '+r.limit_min+' phút/ngày')+
   ' <button class="ghost" onclick="delAppRule(\''+k.id+'\',\''+esc(r.package)+'\')">Xoá</button>'}).join(' · ')+'</div>'}).join('')||'<p class="muted">Chưa có quy tắc ứng dụng nào.</p>';
 document.getElementById('appUsage').innerHTML='<h3>Ứng dụng đã dùng hôm nay</h3>'+((S.kids||[]).map(function(k){
  var list=(S.app_usage||{})[k.id]||[];if(!list.length)return '';
  return '<div><b>'+esc(k.name)+'</b>: '+list.slice(0,10).map(function(u){return esc(u.name||u.package)+' '+u.used_min+'p'}).join(' · ')+'</div>'}).join('')||'<p class="muted">Agent chưa báo cáo ứng dụng đã dùng.</p>');
 document.getElementById('zones').innerHTML=(S.safe_zones||[]).map(function(z){
  return '<div>📍 <b>'+esc(z.name)+'</b> ('+esc(kidName(z.kid_id))+') · '+z.lat+', '+z.lng+' · bán kính '+z.radius_m+'m '+
  '<button class="ghost" onclick="delZone(\''+z.id+'\')">Xoá</button></div>'}).join('')||'<p class="muted">Chưa có vùng an toàn nào.</p>';
 // Bản đồ đơn giản: vẽ vùng + vị trí thiết bị theo toạ độ tương đối.
 var pts=[];(S.safe_zones||[]).forEach(function(z){pts.push({lat:z.lat,lng:z.lng,label:z.name,zone:true,r:z.radius_m})});
 (S.agents||[]).forEach(function(a){if(a.location_enabled&&a.last_lat)pts.push({lat:a.last_lat,lng:a.last_lng,label:a.name,zone:false})});
 if(!pts.length){document.getElementById('agentMap').innerHTML='<p class="muted">Bản đồ sẽ hiện khi có vùng an toàn hoặc thiết bị bật vị trí.</p>';return}
 var minLat=Math.min.apply(null,pts.map(function(p){return p.lat})),maxLat=Math.max.apply(null,pts.map(function(p){return p.lat}));
 var minLng=Math.min.apply(null,pts.map(function(p){return p.lng})),maxLng=Math.max.apply(null,pts.map(function(p){return p.lng}));
 var dLat=Math.max(maxLat-minLat,0.004),dLng=Math.max(maxLng-minLng,0.004);
 function X(lng){return 40+(lng-minLng)/dLng*520} function Y(lat){return 260-(lat-minLat)/dLat*220}
 document.getElementById('agentMap').innerHTML='<svg viewBox="0 0 600 300" style="width:100%;max-width:600px;background:#0b1e3a;border-radius:12px">'+
  pts.map(function(p){return p.zone?'<circle cx="'+X(p.lng)+'" cy="'+Y(p.lat)+'" r="34" fill="rgba(34,197,94,.18)" stroke="#22c55e"/>'+
   '<text x="'+X(p.lng)+'" y="'+(Y(p.lat)+4)+'" fill="#bbf7d0" font-size="13" text-anchor="middle">'+esc(p.label)+'</text>'
   :'<circle cx="'+X(p.lng)+'" cy="'+Y(p.lat)+'" r="8" fill="#ffd75e"/><text x="'+X(p.lng)+'" y="'+(Y(p.lat)-14)+'" fill="#fff" font-size="13" text-anchor="middle">📱 '+esc(p.label)+'</text>'}).join('')+'</svg>'+
  '<p class="muted">Bản đồ tương đối theo toạ độ GPS (không phải bản đồ đường phố). Muốn xem chi tiết, mở toạ độ trong Google Maps.</p>';
}
function saveGuest(){var dev=document.getElementById('guestDevice').value;
 api('/api/guest/save',{Name:document.getElementById('guestName').value,Note:document.getElementById('guestNote').value,
 Hours:parseFloat(document.getElementById('guestHours').value)||4,
 WindowStart:document.getElementById('guestFrom').value,WindowEnd:document.getElementById('guestTo').value,
 NetDeviceIDs:dev?[dev]:[]}).then(function(d){if(d.error)alert(d.error);else load()})}
function delGuest(id){if(confirm('Xoá hồ sơ khách này?'))api('/api/guest/delete',{ID:id}).then(load)}
function extendGuest(id){var h=prompt('Gia hạn thêm bao nhiêu giờ?','4');if(!h)return;
 var g=(S.guests||[]).find(function(x){return x.id===id});if(!g)return;
 api('/api/guest/save',{ID:id,Name:g.name,Note:g.note,Hours:parseFloat(h)||4,WindowStart:g.window_start,WindowEnd:g.window_end,
 NetDeviceIDs:g.net_device_ids||[],MACs:g.macs||[],IPs:g.ips||[],FilterCats:g.filter_cats}).then(load)}
function saveGuestWifi(){api('/api/guest/wifi',{SSID:document.getElementById('guestSsid').value,
 Password:document.getElementById('guestWifiPw').value,Security:'WPA'}).then(function(){
 document.getElementById('guestWifiPw').value='';alert('Đã lưu Wi-Fi khách (mật khẩu mã hoá)');load()})}
function showGuestQR(){fetch('/api/guest/wifi-qr',{headers:{'X-Token':token}}).then(function(r){
 if(!r.ok)return r.json().then(function(d){alert(d.error||'Chưa có Wi-Fi khách')});
 return r.blob().then(function(b){document.getElementById('guestQR').innerHTML=
 '<p>Cho khách quét mã này để vào Wi-Fi khách:</p><img style="background:#fff;padding:10px;border-radius:12px" width="260" src="'+URL.createObjectURL(b)+'">'})})}
function saveVideoRule(){api('/api/video/save',{kid_id:document.getElementById('videoKid').value,
 youtube_mode:document.getElementById('ytMode').value,block_tiktok:document.getElementById('blockTikTok').checked,
 block_shorts:document.getElementById('blockShorts').checked,video_limit_min:+document.getElementById('videoLimit').value,
 approved_channels:document.getElementById('approvedChannels').value.split('\n').filter(Boolean),
 approved_domains:document.getElementById('approvedDomains').value.split('\n').filter(Boolean)})
 .then(function(d){if(d.error)alert(d.error);else{alert('Đã lưu kiểm soát YouTube/TikTok');load()}})}
function saveRemote(){api('/api/remote/save',{method:document.getElementById('remoteMethod').value,
 hostname:document.getElementById('remoteHost').value.trim()}).then(function(){alert('Đã lưu cấu hình từ xa');load()})}
function checkRemote(){api('/api/remote/check',{}).then(function(d){alert(d.result||'');load()})}
function saveAI(){api('/api/ai/save',{Enabled:document.getElementById('aiEnabled').checked,
 Model:document.getElementById('aiModel').value.trim(),APIKey:document.getElementById('aiKey').value})
 .then(function(){document.getElementById('aiKey').value='';alert('Đã lưu cấu hình trợ lý AI');load()})}
function askAI(gemini){document.getElementById('aiAnswer').textContent='Thơm AI đang nghĩ...';
 api('/api/ai/ask',{Question:document.getElementById('aiQuestion').value,UseGemini:gemini})
 .then(function(d){document.getElementById('aiAnswer').textContent=(d.answer||d.error||'')+(d.note?'\n'+d.note:'')})}
function renderV06(){
 var nd=S.net_devices||[];
 document.getElementById('guestDevice').innerHTML='<option value="">— chưa gán thiết bị —</option>'+nd.map(function(d){
  return '<option value="'+d.id+'">'+esc(d.name||d.hostname||d.ip)+' · '+esc(d.ip)+' · '+esc(d.mac||'')+(d.online?' · online':'')+'</option>'}).join('');
 document.getElementById('guests').innerHTML=(S.guests||[]).length?'<table><tr><th>Khách</th><th>Thiết bị</th><th>Hết hạn</th><th>Trạng thái</th><th></th></tr>'+
  S.guests.map(function(g){return '<tr><td><b>'+esc(g.name)+'</b>'+(g.note?'<br><span class="muted">'+esc(g.note)+'</span>':'')+'</td>'+
  '<td>'+esc((g.macs||[]).join(', ')||'chưa gán')+'</td><td>'+new Date(g.expires_at).toLocaleString('vi-VN')+
  (g.window_start?'<br><span class="muted">khung '+esc(g.window_start)+'–'+esc(g.window_end)+'</span>':'')+'</td>'+
  '<td>'+(g.active?'<span class="good">Đang được dùng</span>':'<span class="bad">'+esc(g.why)+'</span>')+'</td>'+
  '<td><button class="ok" onclick="extendGuest(\''+g.id+'\')">Gia hạn</button> <button class="ghost" onclick="delGuest(\''+g.id+'\')">Xoá</button></td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có khách nào.</p>';
 if(S.guest_wifi&&S.guest_wifi.ssid)document.getElementById('guestSsid').value=S.guest_wifi.ssid;
 document.getElementById('guestLogs').innerHTML=(S.guest_logs||[]).slice(0,15).map(function(l){
  return '<div class="muted">'+new Date(l.at).toLocaleString('vi-VN')+' · '+esc(l.guest_name)+' · '+esc(l.action)+' · '+esc(l.detail)+'</div>'}).join('')||'<p class="muted">Chưa có nhật ký khách.</p>';
 document.getElementById('videoKid').innerHTML=(S.kids||[]).map(function(k){return '<option value="'+k.id+'">'+esc(k.name)+'</option>'}).join('');
 var ytLabels={'mac-dinh':'Mặc định','han-che':'Hạn chế','tre-em':'Trẻ em','chan':'Chặn hẳn'};
 document.getElementById('videoRules').innerHTML=(S.video_rules||[]).map(function(v){
  return '<div><b>'+esc(kidName(v.kid_id))+'</b>: YouTube '+esc(ytLabels[v.youtube_mode]||v.youtube_mode)+
  (v.block_tiktok?' · <span class="bad">chặn TikTok</span>':'')+(v.block_shorts?' · hạn chế Shorts':'')+
  (v.video_limit_min?' · tối đa '+v.video_limit_min+' phút video/ngày':'')+
  ((v.approved_channels||[]).length?'<br><span class="muted">Kênh duyệt: '+esc(v.approved_channels.join(', '))+'</span>':'')+'</div>'}).join('')||'<p class="muted">Chưa đặt kiểm soát video riêng cho bé nào.</p>';
 var rm=S.remote||{},cfg=rm.config||{};
 document.getElementById('remoteStatus').innerHTML=
  (rm.tailscale_ready?'<div class="good">✅ Tailscale đang chạy: mở http://'+esc((rm.tailscale_ips||[])[0])+':8795/ từ điện thoại bố mẹ (cùng tài khoản Tailscale) để điều khiển từ xa.</div>'
   :'<div class="muted">Chưa thấy Tailscale trên laptop. Cài Tailscale trên laptop + điện thoại bố mẹ rồi bấm Kiểm tra.</div>')+
  (rm.default_password?'<div class="bad">⚠️ Còn mật khẩu quản trị mặc định — đăng nhập từ xa đang bị chặn. Đổi mật khẩu mạnh trong mục Cài đặt.</div>':'<div class="good">✅ Mật khẩu quản trị đã đổi khỏi mặc định.</div>')+
  (cfg.last_result?'<div class="muted">Kiểm tra gần nhất: '+esc(cfg.last_result)+'</div>':'')+
  '<div class="muted">'+esc(rm.warning||'')+'</div>';
 if(cfg.method)document.getElementById('remoteMethod').value=cfg.method;
 if(cfg.hostname)document.getElementById('remoteHost').value=cfg.hostname;
 document.getElementById('loginLogs').innerHTML=(rm.login_logs||[]).slice(0,15).map(function(l){
  return '<div class="'+(l.ok?'muted':'bad')+'">'+new Date(l.at).toLocaleString('vi-VN')+' · '+esc(l.username||'admin')+' · '+esc(l.ip)+
  (l.remote?' · từ xa':' · trong nhà')+' · '+esc(l.detail)+'</div>'}).join('')||'<p class="muted">Chưa có nhật ký đăng nhập.</p>';
 var ai=S.ai||{};
 document.getElementById('aiEnabled').checked=!!ai.enabled;
 if(ai.model)document.getElementById('aiModel').value=ai.model;
 document.getElementById('aiStatus').textContent=ai.enabled?(ai.has_key?'Gemini đang bật, đã có API key lưu mã hoá.':'Gemini đang bật nhưng chưa có API key.')
  :'Gemini đang tắt — trợ lý chỉ trả lời offline, không gửi dữ liệu đi đâu.';
}
function fmtVND(n){return (n||0).toLocaleString('vi-VN')+' ₫'}
function renderV07(){
 var L=S.license||{},st=L.status||{};
 var cls=st.can_manage?(st.state==='grace'?'bad':'good'):'bad';
 document.getElementById('licenseStatus').innerHTML=
  '<div class="'+cls+'"><b>'+esc(st.plan_name||st.state||'')+'</b> — '+esc(st.message||'')+'</div>'+
  '<div class="muted">Mã máy này: <b>'+esc(st.machine_id||'')+'</b> · Khóa ký: <b>'+esc(st.key_label||'DEV')+'</b>'+
  (st.key_label!=='PRODUCTION'?' <span class="bad">(DEV — đổi khóa chính thức trước khi bán)</span>':'')+
  (st.expires_at&&st.days_left>=0?' · Hết hạn: '+new Date(st.expires_at*1000).toLocaleDateString('vi-VN')+' (còn '+st.days_left+' ngày)':'')+
  (st.customer?' · Khách: '+esc(st.customer):'')+'</div>';
 document.getElementById('licensePlans').innerHTML='Gói cước (giá gợi ý, chờ chốt chính thức): '+
  (L.plans||[]).map(function(p){return '<b>'+esc(p.name)+'</b> '+fmtVND(p.price_vnd)}).join(' · ')+
  '<br>Mua/gia hạn: '+esc((L.purchase_info||{}).seller||'')+' · Zalo '+esc((L.purchase_info||{}).zalo||'')+
  ' · '+esc((L.purchase_info||{}).email||'')+' · '+esc((L.purchase_info||{}).bank||'');
 document.getElementById('licPlan').innerHTML=(L.plans||[]).map(function(p){
  return '<option value="'+p.id+'">'+esc(p.name)+' — '+fmtVND(p.price_vnd)+'</option>'}).join('');
 document.getElementById('planPrices').innerHTML=(L.plans||[]).map(function(p){
  return '<div class="row"><div><label>'+esc(p.name)+' (VNĐ)</label>'+
  '<input id="price-'+p.id+'" type="number" min="0" value="'+p.price_vnd+'"></div></div>'}).join('')+
  '<div class="row"><div><label>Người bán</label><input id="buySeller" value="'+esc((L.purchase_info||{}).seller||'')+'"></div>'+
  '<div><label>Zalo</label><input id="buyZalo" value="'+esc((L.purchase_info||{}).zalo||'')+'"></div>'+
  '<div><label>Email</label><input id="buyEmail" value="'+esc((L.purchase_info||{}).email||'')+'"></div>'+
  '<div><label>Ngân hàng</label><input id="buyBank" value="'+esc((L.purchase_info||{}).bank||'')+'"></div></div>';
 document.getElementById('issuedKeys').innerHTML=(L.issued_keys||[]).length?
  '<table><tr><th>Mã key</th><th>Khách</th><th>Gói</th><th>Máy</th><th>Hết hạn</th><th>Trạng thái</th><th></th></tr>'+
  L.issued_keys.map(function(k){return '<tr><td>'+esc(k.license_id)+'</td><td>'+esc(k.customer)+'</td><td>'+esc(k.plan)+
   '</td><td>'+esc(k.machine_id)+'</td><td>'+(k.expires_at?new Date(k.expires_at*1000).toLocaleDateString('vi-VN'):'Vĩnh viễn')+
   '</td><td>'+(k.revoked?'<span class="bad">Đã thu hồi'+(k.transferred?' (chuyển máy)':'')+'</span>':'<span class="good">Đang hiệu lực</span>')+
   '</td><td><button class="ghost" onclick="showKeyQR(\''+k.license_id+'\')">QR</button> '+
   (k.revoked?'':'<button class="warn" onclick="revokeLicense(\''+k.license_id+'\')">Thu hồi</button>')+'</td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa cấp key nào.</p>';
 var ss=L.sales_stats||{};
 document.getElementById('salesStats').innerHTML='<div class="big">'+fmtVND(ss.total_vnd)+'</div>'+
  '<div class="muted">Tổng doanh thu · '+(ss.count||0)+' đơn'+
  (ss.months&&ss.months.length?' · theo tháng: '+ss.months.map(function(m){
   return m+': '+fmtVND(ss.by_month[m].total_vnd)}).join(' · '):'')+'</div>';
 document.getElementById('renewals').innerHTML=(L.renewals||[]).length?
  '<h3>Sắp hết hạn / quá hạn (30 ngày)</h3>'+L.renewals.map(function(x){
   return '<div class="'+(x.days_left<0?'bad':'')+'">'+esc(x.customer)+' · gói '+esc(x.plan)+
   ' · hết hạn '+esc(x.expiry_date)+' ('+(x.days_left<0?'quá '+(-x.days_left)+' ngày':'còn '+x.days_left+' ngày')+')</div>'}).join(''):'';
 document.getElementById('customers').innerHTML=(L.customers||[]).length?
  '<table><tr><th>Khách</th><th>Điện thoại/Zalo</th><th>Email</th><th>Ghi chú</th><th></th></tr>'+
  L.customers.map(function(c){return '<tr><td><b>'+esc(c.name)+'</b></td><td>'+esc(c.phone||'')+'</td><td>'+esc(c.email||'')+
   '</td><td>'+esc(c.note||'')+'</td><td><button class="ghost" onclick="delCustomer(\''+c.id+'\')">Xoá</button></td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có khách hàng.</p>';
 document.getElementById('sales').innerHTML=(L.sales||[]).length?
  '<table><tr><th>Ngày</th><th>Khách</th><th>Gói</th><th>Hết hạn</th><th>Số tiền</th><th></th></tr>'+
  L.sales.map(function(s){return '<tr><td>'+esc(s.purchase_date)+'</td><td>'+esc(s.customer)+'</td><td>'+esc(s.plan)+
   '</td><td>'+esc(s.expiry_date||'Vĩnh viễn')+'</td><td>'+fmtVND(s.amount_vnd)+'</td><td>'+
   '<button class="ghost" onclick="receipt(\''+s.id+'\')">Phiếu thu</button> '+
   '<button class="ghost" onclick="delSale(\''+s.id+'\')">Xoá</button></td></tr>'}).join('')+'</table>'
  :'<p class="muted">Chưa có doanh thu.</p>';
 var up=L.update||{};
 if(document.activeElement.id!=='updateURL')document.getElementById('updateURL').value=up.url||'';
 document.getElementById('updateAuto').checked=!!up.auto_check;
 document.getElementById('updateStatus').innerHTML=
  'Phiên bản hiện tại: <b>v'+esc(S.version)+'</b> · Gói quy tắc: <b>'+esc(L.rules_version||'chưa nạp')+'</b>'+
  (up.latest_version?'<br>Bản mới nhất trên máy chủ: <b>'+esc(up.latest_version)+'</b>'+
   (up.download_url?' · <a href="'+esc(up.download_url)+'" target="_blank" rel="noopener">Tải bản mới</a>':'')+
   (up.note?' · '+esc(up.note):''):'')+
  (up.last_check_at?'<br>Kiểm tra gần nhất: '+new Date(up.last_check_at*1000).toLocaleString('vi-VN'):'')+
  (up.last_error?'<br><span class="bad">Lỗi kiểm tra: '+esc(up.last_error)+'</span>':'')+
  ((L.suggestions||[]).length?'<br>Lịch gợi ý theo tuổi: '+L.suggestions.map(function(x){
   return x.age_from+'–'+x.age_to+' tuổi: '+x.limit_min+' phút, ngủ '+esc(x.bedtime)}).join(' · '):'');
 var bk=L.backup||{};
 document.getElementById('backupRemind').value=bk.remind_days||0;
 document.getElementById('backupStatus').innerHTML=bk.due?
  '<div class="bad">⏰ Đến hạn sao lưu cấu hình — bấm Sao lưu mã hoá bên dưới.</div>':
  '<div class="muted">'+(bk.last_backup_at?'Sao lưu gần nhất: '+new Date(bk.last_backup_at*1000).toLocaleString('vi-VN'):'Chưa sao lưu lần nào.')+'</div>';
}
function activateLicense(){api('/api/license/activate',{Key:document.getElementById('licKey').value})
 .then(function(d){alert(d.error||'Kích hoạt thành công!');load()})}
function showIssuedKey(d){
 document.getElementById('issuedKeyBox').innerHTML=
  '<div class="kid"><b>Key đã cấp: '+esc(d.license_id)+'</b>'+(d.warning?'<div class="bad">'+esc(d.warning)+'</div>':'')+
  '<textarea readonly style="width:100%;height:90px">'+esc(d.key)+'</textarea>'+
  '<div class="row"><button class="ghost" onclick="downloadKeyFile(\''+d.license_id+'\')">Tải file bản quyền</button></div>'+
  '<div id="keyQR"></div><p class="muted">Gửi chuỗi key / file / mã QR cho khách; khách dán vào mục Kích hoạt trên máy của họ.</p></div>';
 window._lastKey=d.key;
 fetch('/api/license/qr?license_id='+encodeURIComponent(d.license_id),{headers:{'X-Token':token}})
  .then(function(r){return r.blob()}).then(function(b){
   document.getElementById('keyQR').innerHTML='<img alt="QR key" style="width:220px;background:#fff;padding:8px;border-radius:10px" src="'+URL.createObjectURL(b)+'">'});
}
function downloadKeyFile(id){var b=new Blob([JSON.stringify({key:window._lastKey},null,2)],{type:'application/json'});
 var a=document.createElement('a');a.href=URL.createObjectURL(b);a.download='quangdev-kids-ban-quyen-'+id+'.json';a.click()}
function issueLicense(){var amt=document.getElementById('licAmount').value;
 api('/api/license/issue',{Password:document.getElementById('licAdminPw').value,
  Customer:document.getElementById('licCustomer').value,Phone:document.getElementById('licPhone').value,
  Plan:document.getElementById('licPlan').value,MachineID:document.getElementById('licMachine').value,
  AmountVND:amt===''?null:+amt,RecordSale:true})
 .then(function(d){if(d.error){alert(d.error);return}showIssuedKey(d);load()})}
function transferLicense(){api('/api/license/transfer',{Password:document.getElementById('licAdminPw').value,
  LicenseID:document.getElementById('transferID').value,NewMachineID:document.getElementById('transferMachine').value})
 .then(function(d){if(d.error){alert(d.error);return}showIssuedKey(d);alert(d.note||'Đã chuyển máy');load()})}
function revokeLicense(id){if(!confirm('Thu hồi key '+id+'?'))return;
 api('/api/license/revoke',{LicenseID:id}).then(function(d){alert(d.error||'Đã thu hồi. Xuất danh sách thu hồi ký số để máy khách cập nhật.');load()})}
function showKeyQR(id){fetch('/api/license/qr?license_id='+encodeURIComponent(id),{headers:{'X-Token':token}})
 .then(function(r){return r.blob()}).then(function(b){
  document.getElementById('issuedKeyBox').innerHTML='<div class="kid"><b>QR key '+esc(id)+'</b><br>'+
  '<img alt="QR key" style="width:220px;background:#fff;padding:8px;border-radius:10px" src="'+URL.createObjectURL(b)+'"></div>'})}
function downloadJSON(path,body,name){fetch(path,{method:'POST',headers:{'Content-Type':'application/json','X-Token':token},
 body:JSON.stringify(body)}).then(function(r){if(!r.ok)return r.json().then(function(d){alert(d.error||'Lỗi')});
 return r.blob()}).then(function(b){if(!b)return;var a=document.createElement('a');
 a.href=URL.createObjectURL(b);a.download=name;a.click()})}
function exportRevocation(){downloadJSON('/api/license/export-revocation',
 {Password:document.getElementById('licAdminPw').value},'quangdev-kids-thu-hoi.json')}
function importRevocation(){var f=document.getElementById('revokeFile').files[0];if(!f)return;
 f.text().then(function(t){fetch('/api/license/import-revocation',{method:'POST',
  headers:{'Content-Type':'application/json','X-Token':token},body:t}).then(function(r){return r.json()})
  .then(function(d){alert(d.error||('Đã nạp danh sách thu hồi, thêm '+d.added+' key'));load()})})}
function savePlans(){var L=S.license||{};var plans=(L.plans||[]).map(function(p){
  return {id:p.id,name:p.name,months:p.months,price_vnd:+document.getElementById('price-'+p.id).value||0}});
 api('/api/license/plans',{Plans:plans,PurchaseInfo:{seller:document.getElementById('buySeller').value,
  zalo:document.getElementById('buyZalo').value,email:document.getElementById('buyEmail').value,
  bank:document.getElementById('buyBank').value}}).then(function(d){alert(d.error||'Đã lưu bảng giá');load()})}
function saveCustomer(){api('/api/customer/save',{Name:document.getElementById('custName').value,
 Phone:document.getElementById('custPhone').value,Email:document.getElementById('custEmail').value,
 Note:document.getElementById('custNote').value}).then(function(d){alert(d.error||'Đã thêm khách');load()})}
function delCustomer(id){api('/api/customer/delete',{ID:id}).then(function(){load()})}
function delSale(id){if(!confirm('Xoá dòng doanh thu này?'))return;
 api('/api/sale/delete',{ID:id}).then(function(){load()})}
function receipt(id){window.open('/api/sale/receipt?id='+encodeURIComponent(id)+'&token='+encodeURIComponent(token),'_blank')}
function downloadCSV(){fetch('/api/sale/csv',{headers:{'X-Token':token}}).then(function(r){return r.blob()})
 .then(function(b){var a=document.createElement('a');a.href=URL.createObjectURL(b);
 a.download='quangdev-kids-doanh-thu.csv';a.click()})}
function saveUpdate(){api('/api/update/save',{URL:document.getElementById('updateURL').value,
 AutoCheck:document.getElementById('updateAuto').checked}).then(function(d){alert(d.error||'Đã lưu URL cập nhật');load()})}
function checkUpdate(){api('/api/update/check',{}).then(function(d){
 if(d.error){alert(d.error);load();return}
 alert(d.has_update?('Có bản mới '+d.latest+' (hiện tại '+d.current+'). '+(d.note||'')):
  'Đang là bản mới nhất ('+d.current+').');load()})}
function importRules(){var f=document.getElementById('rulesFile').files[0];if(!f)return;
 f.text().then(function(t){fetch('/api/rules/import',{method:'POST',
  headers:{'Content-Type':'application/json','X-Token':token},body:t}).then(function(r){return r.json()})
  .then(function(d){alert(d.error||('Đã nạp gói quy tắc '+d.rules_version+', thêm '+d.added+' tên miền'));load()})})}
function exportRules(){downloadJSON('/api/rules/export',
 {Password:document.getElementById('licAdminPw').value,Version:document.getElementById('rulesVersion').value},
 'quangdev-kids-quy-tac.json')}
function backupEncrypted(){downloadJSON('/api/backup/encrypted',
 {Password:document.getElementById('backupPw').value,RemindDays:+document.getElementById('backupRemind').value||0},
 'quangdev-kids-backup-ma-hoa.json');setTimeout(load,800)}
function restoreEncrypted(){var f=document.getElementById('restoreEncFile').files[0];if(!f)return;
 var pw=document.getElementById('backupPw').value;
 if(!pw){alert('Nhập mật khẩu sao lưu trước');return}
 f.text().then(function(t){api('/api/restore/encrypted',{Password:pw,Content:t})
  .then(function(d){alert(d.error||'Đã khôi phục cấu hình');load()})})}
</script></body></html>`

const childHTML = `<!DOCTYPE html><html lang="vi"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>QuangDev Kids — Bé</title>
<link rel="manifest" href="/manifest.json"><link rel="icon" href="/icon.png">
<meta name="theme-color" content="#0b1e3a"><meta name="apple-mobile-web-app-capable" content="yes">
<style>` + sharedCSS + `
#lock{position:fixed;inset:0;background:#7f1d1d;display:none;flex-direction:column;align-items:center;justify-content:center;text-align:center;padding:24px;z-index:9}
#lock .big{font-size:64px}#count{font-size:96px;font-weight:900;line-height:1}
@media(max-width:640px){#count{font-size:64px}#lock .big{font-size:40px}}
</style></head><body>
<header><img src="/icon.png" alt="Thơm AI"><div><h1 id="title">QuangDev Kids</h1>
<div class="sub" id="deviceName"></div></div></header>
<main>
<section class="card" style="text-align:center"><h2>Thời gian chơi còn lại hôm nay</h2>
<div id="count">--:--</div><div id="status" class="muted"></div><div id="licenseNotice" class="bad" style="font-size:20px"></div><div id="reminder" class="bad" style="font-size:24px"></div></section>
<section class="card"><h2>Lịch hôm nay</h2><div id="plan" style="font-size:20px"></div></section>
<section class="card"><h2>⭐ Nhiệm vụ của con</h2><div id="points" style="font-size:22px"></div><div id="tasks"></div></section>
<section class="card"><h2>Xin thêm giờ chơi</h2>
<div class="row"><div><label>Số phút</label><input id="reqMin" type="number" value="15" min="5" max="120"></div>
<div><label>Lý do</label><input id="reqReason" placeholder="Con đã làm xong bài tập"></div>
<button class="ok" onclick="requestTime()">Gửi bố mẹ duyệt</button></div></section>
</main>
<div id="lock"><div class="big">🔒 Hết giờ rồi!</div><p id="lockReason" style="font-size:26px"></p>
<p>Bố mẹ nhập mã PIN để mở khóa:</p>
<div class="row" style="justify-content:center"><input id="pin" type="password" inputmode="numeric" style="font-size:28px;text-align:center">
<button class="ok" onclick="unlock()">Mở khóa</button></div>
<button class="ghost" onclick="requestTime()">Xin thêm giờ</button></div>
<script>
var code=location.pathname.split('/').pop(),remainSec=0,reminded={};
function fmt(s){var m=Math.floor(s/60),x=s%60;return m+':'+(x<10?'0':'')+x}
function poll(){fetch('/api/child?code='+encodeURIComponent(code)).then(function(r){return r.json()}).then(function(d){
 if(d.error){document.getElementById('status').textContent=d.error;return}
 var st=d.state;remainSec=st.remain_sec;
 document.getElementById('title').textContent='Chào '+d.kid_name+'!';
 document.getElementById('deviceName').textContent=d.device;
 document.getElementById('count').textContent=fmt(remainSec);
 document.getElementById('status').textContent='Hôm nay đã chơi '+st.used_min+'/'+st.limit_min+' phút';
 document.getElementById('licenseNotice').textContent=d.license_notice||'';
 document.getElementById('plan').innerHTML='📚 Giờ học: '+st.plan.study_start+'–'+st.plan.study_end+
  '<br>🎮 Được chơi: '+st.plan.play_start+'–'+st.plan.play_end+' (tối đa '+st.limit_min+' phút)'+
  '<br>🌙 Giờ đi ngủ: '+st.plan.bedtime+(st.special_day?'<br>🗓️ Hôm nay: <b>'+st.special_day+'</b>':'');
 document.getElementById('points').innerHTML='Điểm của con: <b>'+(d.points||0)+'</b> · '+(d.badge||'');
 document.getElementById('tasks').innerHTML=(d.tasks&&d.tasks.length)?d.tasks.map(function(t){
  if(t.status==='cho-duyet')return '<div class="kid">⏳ <b>'+t.title+'</b> ('+t.points+' điểm) — đang chờ bố mẹ duyệt</div>';
  return '<div class="kid"><b>'+t.title+'</b> · '+t.points+' điểm'+(t.due?' · hạn '+t.due:'')+
  '<div class="row"><input id="note-'+t.id+'" placeholder="Con ghi chú (tuỳ chọn)">'+
  '<label>📷 Ảnh <input type="file" id="photo-'+t.id+'" accept="image/*" capture="environment"></label>'+
  '<button class="ok" onclick="doneTask(\''+t.id+'\')">✅ Con đã làm xong</button></div></div>'}).join('')
  :'<p class="muted">Chưa có nhiệm vụ nào. Con chơi ngoan nhé!</p>';
 var lock=document.getElementById('lock');
 if(st.locked){lock.style.display='flex';document.getElementById('lockReason').textContent=st.lock_reason}
 else lock.style.display='none';
 [15,5,1].forEach(function(m){if(!st.locked&&remainSec<=m*60&&remainSec>(m-1)*60&&!reminded[m]){reminded[m]=1;
  document.getElementById('reminder').textContent='⏰ Còn '+m+' phút nữa là hết giờ chơi!';
  if(window.speechSynthesis){var u=new SpeechSynthesisUtterance('Còn '+m+' phút nữa là hết giờ chơi');u.lang='vi-VN';speechSynthesis.speak(u)}}});
}).catch(function(){document.getElementById('status').textContent='Mất kết nối tới máy bố mẹ...'})}
function requestTime(){fetch('/api/child/request',{method:'POST',headers:{'Content-Type':'application/json'},
 body:JSON.stringify({Code:code,Min:+document.getElementById('reqMin').value||15,Reason:document.getElementById('reqReason').value})})
 .then(function(){alert('Đã gửi bố mẹ, chờ duyệt nhé!')})}

function doneTask(id){var note=document.getElementById('note-'+id).value;
 var f=document.getElementById('photo-'+id).files[0];
 function send(photo){fetch('/api/child/task-done',{method:'POST',headers:{'Content-Type':'application/json'},
  body:JSON.stringify({Code:code,TaskID:id,Note:note,Photo:photo||''})}).then(function(r){return r.json()})
  .then(function(d){alert(d.error||'Đã gửi bố mẹ duyệt, giỏi lắm!');poll()})}
 if(f){var rd=new FileReader();rd.onload=function(){send(rd.result)};rd.readAsDataURL(f)}else send('')}
function unlock(){fetch('/api/child/unlock',{method:'POST',headers:{'Content-Type':'application/json'},
 body:JSON.stringify({Code:code,PIN:document.getElementById('pin').value})}).then(function(r){return r.json()})
 .then(function(d){if(d.error)alert(d.error);else{document.getElementById('pin').value='';poll()}})}
poll();setInterval(poll,10000);
setInterval(function(){if(remainSec>0){remainSec--;document.getElementById('count').textContent=fmt(remainSec)}},1000);
` + remoteJS + `
</script></body></html>`
