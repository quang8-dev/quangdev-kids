package main

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func TestNormalizeDomain(t *testing.T) {
	good := map[string]string{
		"Facebook.COM":                      "facebook.com",
		"https://www.youtube.com/watch?v=1": "www.youtube.com",
		"*.tiktok.com":                      "tiktok.com",
		" trang.vn:8080/x ":                 "trang.vn",
	}
	for in, want := range good {
		got, err := normalizeDomain(in)
		if err != nil || got != want {
			t.Fatalf("normalizeDomain(%q) = %q, %v; muốn %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "khongcocham", "a..b.com", "trang có dấu.vn"} {
		if _, err := normalizeDomain(bad); err == nil {
			t.Fatalf("normalizeDomain(%q) phải báo lỗi", bad)
		}
	}
}

func TestDomainMatchesSubdomain(t *testing.T) {
	if !domainMatches("www.facebook.com", "facebook.com") ||
		!domainMatches("facebook.com", "facebook.com") ||
		domainMatches("notfacebook.com", "facebook.com") ||
		domainMatches("facebook.com.evil.vn", "facebook.com") {
		t.Fatal("khớp tên miền con sai")
	}
}

func TestDecideFilterCategoriesAndWhitelist(t *testing.T) {
	a := testApp(t)
	k := addKid(a)
	// Mặc định: người lớn/cờ bạc chặn, mạng xã hội/video cho qua.
	if d := a.decideFilter("www.pornhub.com", k, nil); !d.Blocked || d.Category != "Trang người lớn" {
		t.Fatalf("trang người lớn phải chặn: %+v", d)
	}
	if d := a.decideFilter("bet365.com", k, nil); !d.Blocked {
		t.Fatalf("cờ bạc phải chặn: %+v", d)
	}
	if d := a.decideFilter("facebook.com", k, nil); d.Blocked {
		t.Fatalf("mạng xã hội mặc định chưa bật thì cho qua: %+v", d)
	}
	// Bật nhóm mạng xã hội cho bé.
	k.FilterCats = defaultFilterCats()
	k.FilterCats["mang-xa-hoi"] = true
	if d := a.decideFilter("m.facebook.com", k, nil); !d.Blocked || d.Category != "Mạng xã hội" {
		t.Fatalf("bật nhóm mạng xã hội phải chặn cả tên miền con: %+v", d)
	}
	// Danh sách trắng ưu tiên cao nhất, thắng cả nhóm + cấm riêng.
	a.store.Filter.Whitelist = []string{"facebook.com"}
	a.store.Filter.CustomBlock = []string{"facebook.com"}
	if d := a.decideFilter("www.facebook.com", k, nil); d.Blocked || !d.Whitelisted {
		t.Fatalf("danh sách trắng phải thắng mọi quy tắc chặn: %+v", d)
	}
	// Cấm riêng.
	a.store.Filter.CustomBlock = []string{"trang-xau.vn"}
	if d := a.decideFilter("sub.trang-xau.vn", k, nil); !d.Blocked || d.Category != "Danh sách cấm riêng" {
		t.Fatalf("cấm riêng phải chặn: %+v", d)
	}
}

func TestDecideFilterDeviceOverride(t *testing.T) {
	a := testApp(t)
	k := addKid(a)
	k.FilterCats = defaultFilterCats() // game tắt theo bé
	dev := &Device{ID: "dev-1", KidID: k.ID, Name: "TV", FilterCats: defaultFilterCats()}
	dev.FilterCats["game"] = true
	if d := a.decideFilter("roblox.com", k, nil); d.Blocked {
		t.Fatal("theo bé game đang tắt phải cho qua")
	}
	if d := a.decideFilter("www.roblox.com", k, dev); !d.Blocked || d.Category != "Game trực tuyến" {
		t.Fatalf("thiết lập riêng của thiết bị phải thắng: %+v", d)
	}
	dev.FilterCats = nil // theo bé
	if d := a.decideFilter("roblox.com", k, dev); d.Blocked {
		t.Fatal("thiết bị theo bé phải cho qua khi bé tắt nhóm game")
	}
}

func TestSafeSearchOverride(t *testing.T) {
	a := testApp(t)
	cases := map[string]string{
		"www.google.com":  "forcesafesearch.google.com",
		"google.com.vn":   "forcesafesearch.google.com",
		"www.bing.com":    "strict.bing.com",
		"www.youtube.com": "restrict.youtube.com",
		"duckduckgo.com":  "safe.duckduckgo.com",
	}
	for domain, want := range cases {
		d := a.decideFilter(domain, nil, nil)
		if d.Blocked || d.SafeSearch != want {
			t.Fatalf("%s phải ghi đè SafeSearch %s: %+v", domain, want, d)
		}
	}
	a.store.Filter.SafeSearch = false
	if d := a.decideFilter("www.google.com", nil, nil); d.SafeSearch != "" {
		t.Fatal("tắt SafeSearch thì không ghi đè")
	}
	// Bật nhóm video thì YouTube bị chặn hẳn, không chỉ SafeSearch.
	a.store.Filter.SafeSearch = true
	k := addKid(a)
	k.FilterCats = defaultFilterCats()
	k.FilterCats["video-giai-tri"] = true
	if d := a.decideFilter("www.youtube.com", k, nil); !d.Blocked {
		t.Fatal("bật nhóm video phải chặn YouTube")
	}
}

func TestBlockLogCapAndDedupe(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	for i := 0; i < 5; i++ {
		a.addBlockLog(BlockEntry{At: now, Domain: "x.com", ClientIP: "192.168.1.9", Blocked: true})
	}
	if len(a.store.BlockLog) != 1 {
		t.Fatalf("chống ghi lặp 60 giây: được %d dòng", len(a.store.BlockLog))
	}
	for i := 0; i < maxBlockLog+50; i++ {
		a.addBlockLog(BlockEntry{At: now.Add(time.Duration(i) * time.Second),
			Domain: "trang" + strings.Repeat("a", i%7) + ".vn", ClientIP: "10.0.0.1", Blocked: true})
	}
	if len(a.store.BlockLog) > maxBlockLog {
		t.Fatalf("nhật ký phải giới hạn %d, được %d", maxBlockLog, len(a.store.BlockLog))
	}
}

// --- Xử lý gói DNS thật (chặn / cho qua / SafeSearch) ---
// Môi trường kiểm thử này chặn gửi UDP nên dùng thượng nguồn giả lập
// qua móc forwardFn; máy chủ UDP vẫn được kiểm tra mở cổng thật.

func buildQuery(id uint16, name string, qtype uint16) []byte {
	q := make([]byte, 12)
	binary.BigEndian.PutUint16(q[0:2], id)
	binary.BigEndian.PutUint16(q[2:4], 0x0100)
	binary.BigEndian.PutUint16(q[4:6], 1)
	q = append(q, encodeDNSName(name)...)
	var tail [4]byte
	binary.BigEndian.PutUint16(tail[0:2], qtype)
	binary.BigEndian.PutUint16(tail[2:4], 1)
	return append(q, tail[:]...)
}

func TestDNSServerBlockAllowSafeSearch(t *testing.T) {
	a := testApp(t)
	// Thượng nguồn giả lập trả 93.184.216.34 cho mọi tên miền.
	a.forwardFn = func(query []byte) ([]byte, error) {
		q, err := parseDNSQuestion(query)
		if err != nil {
			return nil, err
		}
		return buildDNSAnswer(query, q, [][2]any{{uint16(1), []byte{93, 184, 216, 34}}}), nil
	}
	// Máy chủ UDP mở cổng thật (cổng cao, dự phòng khi bận).
	a.store.Filter.Port = 15353
	a.store.Filter.FallbackPort = 15354
	a.startDNS()
	defer func() {
		a.dns.mu.Lock()
		if a.dns.conn != nil {
			a.dns.conn.Close()
		}
		a.dns.mu.Unlock()
	}()
	if st := a.getDNSStatus(); !st.Running {
		t.Fatalf("máy chủ DNS lọc phải chạy: %+v", st)
	}
	query := func(name string, qtype uint16) []byte {
		resp := a.processDNS("192.168.1.50", buildQuery(0x1234, name, qtype))
		if resp == nil {
			t.Fatalf("không có phản hồi DNS cho %s", name)
		}
		return resp
	}
	// Bị chặn: A trỏ về trang chặn, không phải IP thật của thượng nguồn.
	resp := query("www.pornhub.com", 1)
	ans := extractAnswers(resp)
	if len(ans) != 1 || string(ans[0][1].([]byte)) == string([]byte{93, 184, 216, 34}) {
		t.Fatalf("trang bị chặn phải trỏ về trang chặn: %v", ans)
	}
	// AAAA của trang bị chặn: rỗng, không lách qua IPv6.
	resp = query("www.pornhub.com", 28)
	if n := binary.BigEndian.Uint16(resp[6:8]); n != 0 {
		t.Fatalf("AAAA trang bị chặn phải rỗng, được %d bản ghi", n)
	}
	// Cho qua: chuyển tiếp thượng nguồn.
	resp = query("example.com", 1)
	ans = extractAnswers(resp)
	if len(ans) != 1 || string(ans[0][1].([]byte)) != string([]byte{93, 184, 216, 34}) {
		t.Fatalf("trang hợp lệ phải qua thượng nguồn: %v", ans)
	}
	// SafeSearch: CNAME forcesafesearch + địa chỉ đích.
	resp = query("www.google.com", 1)
	if !strings.Contains(string(resp), "forcesafesearch") {
		t.Fatal("Google phải bị ghi đè forcesafesearch")
	}
	// Nhật ký chỉ ghi trang bị chặn, không ghi truy cập hợp lệ.
	foundBlock, foundAllowed := false, false
	for _, e := range a.store.BlockLog {
		if e.Domain == "www.pornhub.com" && e.Blocked {
			foundBlock = true
		}
		if e.Domain == "example.com" {
			foundAllowed = true
		}
	}
	if !foundBlock || foundAllowed {
		t.Fatalf("nhật ký sai: chặn=%v hợp lệ bị ghi=%v", foundBlock, foundAllowed)
	}
	// Bật ghi truy cập hợp lệ thì mới ghi.
	a.store.Filter.LogAllowed = true
	query("example.org", 1)
	found := false
	for _, e := range a.store.BlockLog {
		if e.Domain == "example.org" && !e.Blocked {
			found = true
		}
	}
	if !found {
		t.Fatal("bật ghi truy cập hợp lệ phải ghi nhật ký")
	}
}
