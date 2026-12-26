package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGuestExpiryAndDNS(t *testing.T) {
	a, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	g := GuestProfile{
		ID: "guest-1", Name: "Cô Lan", IPs: []string{"192.168.1.50"},
		MACs: []string{"AA:BB:CC:DD:EE:01"}, StartAt: now.Add(-time.Hour),
		ExpiresAt: now.Add(time.Hour), FilterCats: guestDefaultCats(),
	}
	a.store.Guests = []GuestProfile{g}
	// Còn hạn: trang thường qua, trang người lớn bị chặn theo nhóm khách.
	if d := a.decideGuest("vnexpress.net", &a.store.Guests[0], now); d.Blocked {
		t.Fatalf("khách còn hạn phải vào được trang thường: %+v", d)
	}
	if d := a.decideGuest("pornhub.com", &a.store.Guests[0], now); !d.Blocked {
		t.Fatal("nhóm người lớn phải chặn cho khách")
	}
	// Hết hạn: chặn mọi tên miền.
	a.store.Guests[0].ExpiresAt = now.Add(-time.Minute)
	if d := a.decideGuest("vnexpress.net", &a.store.Guests[0], now); !d.Blocked || d.Category != "Khách hết hạn" {
		t.Fatalf("khách hết hạn phải bị chặn hết: %+v", d)
	}
	// Ngoài khung giờ cũng bị chặn.
	a.store.Guests[0].ExpiresAt = now.Add(24 * time.Hour)
	a.store.Guests[0].WindowStart = "23:00"
	a.store.Guests[0].WindowEnd = "23:30"
	if active, _ := guestActiveAt(&a.store.Guests[0], now); active && now.Hour() != 23 {
		t.Fatal("ngoài khung giờ khách phải không active")
	}
	// enforceGuests ghi nhật ký hết hạn + cắt mạng.
	a.store.Guests[0].WindowStart, a.store.Guests[0].WindowEnd = "", ""
	a.store.Guests[0].ExpiresAt = now.Add(-time.Minute)
	a.enforceGuests(now)
	if !a.store.Guests[0].Expired || !a.store.Guests[0].CutDone {
		t.Fatal("enforceGuests phải đánh dấu hết hạn + đã cắt")
	}
	found := false
	for _, l := range a.store.GuestLogs {
		if l.Action == "het-han" {
			found = true
		}
	}
	if !found {
		t.Fatal("phải có nhật ký khách hết hạn")
	}
	// Nhận diện khách theo IP.
	if got := a.guestByIP("192.168.1.50"); got == nil || got.Name != "Cô Lan" {
		t.Fatal("guestByIP phải tìm thấy khách")
	}
}

func TestGuestWifiQRString(t *testing.T) {
	s := wifiQRString("NhaKhach", "mat;khau:123", "WPA")
	if s != `WIFI:T:WPA;S:NhaKhach;P:mat\;khau\:123;;` {
		t.Fatalf("chuỗi QR Wi-Fi sai: %s", s)
	}
}

func TestVideoRules(t *testing.T) {
	a, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	kid := Kid{ID: "kid-1", Name: "Bé Na", Age: 8, Plans: defaultPlans()}
	a.store.Kids = []Kid{kid}
	now := time.Now()

	// Chặn TikTok + YouTube trẻ em.
	a.store.VideoRules = []VideoRule{{KidID: "kid-1", YouTubeMode: "tre-em", BlockTikTok: true}}
	if d := a.decideFilter("www.tiktok.com", &a.store.Kids[0], nil); !d.Blocked || d.Category != "TikTok" {
		t.Fatalf("TikTok phải bị chặn: %+v", d)
	}
	if d := a.decideFilter("www.youtube.com", &a.store.Kids[0], nil); d.SafeSearch != "restrict.youtube.com" {
		t.Fatalf("YouTube trẻ em phải ép Restricted Mode: %+v", d)
	}
	if d := a.decideFilter("www.youtubekids.com", &a.store.Kids[0], nil); d.Blocked {
		t.Fatalf("YouTube Kids phải được qua: %+v", d)
	}
	// Chặn hẳn YouTube (hết Shorts).
	a.store.VideoRules[0].YouTubeMode = "chan"
	if d := a.decideFilter("www.youtube.com", &a.store.Kids[0], nil); !d.Blocked {
		t.Fatal("chặn hẳn YouTube phải chặn youtube.com")
	}
	// Tên miền được duyệt thắng chặn video.
	a.store.VideoRules[0].ApprovedDomains = []string{"youtube.com"}
	if d := a.decideFilter("www.youtube.com", &a.store.Kids[0], nil); d.Blocked || !d.Whitelisted {
		t.Fatalf("tên miền duyệt riêng phải cho qua: %+v", d)
	}
	a.store.VideoRules[0].ApprovedDomains = nil
	// Giới hạn phút video theo agent báo về.
	a.store.VideoRules[0].YouTubeMode = "mac-dinh"
	a.store.VideoRules[0].VideoLimitMin = 30
	a.store.AppUsage = []AppUsageEntry{
		{KidID: "kid-1", Day: now.Format("2006-01-02"), Package: "com.google.android.youtube", Name: "YouTube", Sec: 31 * 60},
	}
	if got := a.videoUsedMinToday("kid-1", now); got != 31 {
		t.Fatalf("phút video hôm nay = %d, muốn 31", got)
	}
	if d := a.decideFilter("www.youtube.com", &a.store.Kids[0], nil); !d.Blocked || d.Category != "Hết giờ xem video" {
		t.Fatalf("hết giờ video phải chặn: %+v", d)
	}
	// Nhóm youtube/tiktok riêng trong lọc DNS.
	a.store.VideoRules = nil
	kid2 := Kid{ID: "kid-2", Name: "Bé Bo", FilterCats: map[string]bool{"tiktok": true}}
	if d := a.decideFilter("m.tiktok.com", &kid2, nil); !d.Blocked || d.Category != "TikTok" {
		t.Fatalf("nhóm TikTok phải chặn: %+v", d)
	}
}

func TestLoginLockoutAndRemote(t *testing.T) {
	a, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	// Sai 5 lần -> khoá, lần 6 đúng mật khẩu vẫn bị 429.
	for i := 0; i < maxLoginFails; i++ {
		code, _ := callJSON(t, h, "/api/login", "", "", map[string]any{"Password": "sai-mat-khau"})
		if code != 401 {
			t.Fatalf("lần sai %d: mã %d, muốn 401", i+1, code)
		}
	}
	code, out := callJSON(t, h, "/api/login", "", "", map[string]any{"Password": defaultAdminPassword})
	if code != 429 {
		t.Fatalf("sau %d lần sai phải khoá 429, được %d %v", maxLoginFails, code, out)
	}
	if len(a.store.LoginLogs) == 0 {
		t.Fatal("phải ghi nhật ký đăng nhập")
	}
	// Mật khẩu mạnh.
	if strongPassword("ngan1") || strongPassword("chutoanbo") || !strongPassword("MatKhauManh2026") {
		t.Fatal("strongPassword sai")
	}
	// Nhận diện từ xa: IP công cộng + forwarded; LAN/Tailscale không.
	req := httptest.NewRequest("POST", "/api/login", nil)
	req.RemoteAddr = "8.8.8.8:5555"
	if !isRemoteRequest(req) {
		t.Fatal("IP công cộng phải là từ xa")
	}
	req.RemoteAddr = "192.168.1.20:5555"
	if isRemoteRequest(req) {
		t.Fatal("IP LAN không phải từ xa")
	}
	req.RemoteAddr = "100.101.102.103:5555"
	if isRemoteRequest(req) {
		t.Fatal("IP Tailscale coi như mạng riêng")
	}
	req.Header.Set("X-Forwarded-For", "8.8.8.8")
	if !isRemoteRequest(req) {
		t.Fatal("qua tunnel (X-Forwarded-For) phải là từ xa")
	}
	// Từ xa + mật khẩu mặc định -> 403.
	a2, _ := loadApp(t.TempDir())
	h2 := a2.routes()
	body := strings.NewReader(`{"Password":"` + defaultAdminPassword + `"}`)
	r := httptest.NewRequest("POST", "/api/login", body)
	r.RemoteAddr = "8.8.8.8:5555"
	w := httptest.NewRecorder()
	h2.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("từ xa với mật khẩu mặc định phải 403, được %d", w.Code)
	}
}

func TestAssistantOfflineAndGeminiOptIn(t *testing.T) {
	a, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	a.store.Kids = []Kid{{ID: "kid-1", Name: "Bé Na", Age: 8, Plans: defaultPlans()}}
	if a.store.UsageSec["kid-1"] == nil {
		a.store.UsageSec["kid-1"] = map[string]int{}
	}
	a.store.UsageSec["kid-1"][now.Format("2006-01-02")] = 45 * 60
	a.store.NetDevices = []NetDevice{{ID: "net-1", IP: "192.168.1.99", MAC: "AA:BB:CC:DD:EE:99", Vendor: "Xiaomi", Online: true}}

	ans := a.aiAnswerOffline("Tuần này bé xem gì nhiều nhất?", now)
	if !strings.Contains(ans, "Bé Na") || !strings.Contains(ans, "offline") {
		t.Fatalf("trợ lý offline phải trả lời từ dữ liệu thật: %s", ans)
	}
	ans = a.aiAnswerOffline("Có thiết bị lạ nào không?", now)
	if !strings.Contains(ans, "192.168.1.99") {
		t.Fatalf("trợ lý phải nêu thiết bị lạ: %s", ans)
	}
	ans = a.aiAnswerOffline("Gợi ý lịch cho bé", now)
	if !strings.Contains(ans, "mốc tham khảo") {
		t.Fatalf("gợi ý lịch phải có mốc theo tuổi: %s", ans)
	}
	// Gemini chưa bật: hỏi Gemini vẫn trả offline, không gọi mạng.
	h := a.routes()
	code, login := callJSON(t, h, "/api/login", "", "", map[string]any{"Password": defaultAdminPassword})
	if code != 200 {
		t.Fatalf("đăng nhập lỗi %d", code)
	}
	tok := login["token"].(string)
	called := false
	a.geminiFn = func(key, model, prompt string) (string, error) {
		called = true
		return "Trả lời Gemini giả lập", nil
	}
	code, out := callJSON(t, h, "/api/ai/ask", tok, "", map[string]any{"Question": "Bé xem gì?", "UseGemini": true})
	if code != 200 || out["source"] != "offline" || called {
		t.Fatalf("Gemini chưa bật không được gọi: %d %v called=%v", code, out, called)
	}
	// Bật Gemini + key: mới gọi, kèm tóm tắt số liệu.
	enc, _ := a.encryptModemPassword("key-gia-lap")
	a.store.AI = AIConfig{Enabled: true, Model: "gemini-2.5-flash", GeminiKeyEnc: enc}
	code, out = callJSON(t, h, "/api/ai/ask", tok, "", map[string]any{"Question": "Bé xem gì?", "UseGemini": true})
	if code != 200 || out["source"] != "gemini" || !called {
		t.Fatalf("Gemini đã bật phải gọi: %d %v called=%v", code, out, called)
	}
}
