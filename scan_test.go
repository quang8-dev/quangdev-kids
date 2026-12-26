package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseScanRange(t *testing.T) {
	hosts, normalized, err := parseScanRange("192.168.1.0/24")
	if err != nil || normalized != "192.168.1.0/24" || len(hosts) != 254 {
		t.Fatalf("mạng /24: hosts=%d normalized=%s err=%v", len(hosts), normalized, err)
	}
	if hosts[0] != "192.168.1.1" || hosts[253] != "192.168.1.254" {
		t.Fatalf("dải host sai: %s .. %s", hosts[0], hosts[253])
	}
	hosts, _, err = parseScanRange("10.0.0.5")
	if err != nil || len(hosts) != 1 {
		t.Fatalf("IP đơn: hosts=%v err=%v", hosts, err)
	}
	for _, bad := range []string{"8.8.8.0/24", "1.1.1.1", "192.168.0.0/16", "khong-phai-ip", "172.32.0.0/24"} {
		if _, _, err := parseScanRange(bad); err == nil {
			t.Fatalf("dải %q phải bị từ chối (ngoài mạng nhà/quá rộng)", bad)
		}
	}
}

func TestVendorByMAC(t *testing.T) {
	cases := map[string]string{
		"34:CE:00:11:22:33": "Xiaomi",
		"00:17:F2:11:22:33": "Apple",
		"5C:3C:27:11:22:33": "Samsung",
		"00:1E:75:11:22:33": "LG",
		"00:19:C6:11:22:33": "ZTE (modem Viettel)",
		"00:18:82:11:22:33": "Huawei (modem Viettel)",
		"44:19:B6:11:22:33": "EZVIZ / Hikvision (camera)",
		"50:C7:BF:11:22:33": "TP-Link",
		"02:11:22:33:44:55": "MAC ngẫu nhiên (điện thoại/TV tự sinh)",
		"AA:11:22:33:44:55": "MAC ngẫu nhiên (điện thoại/TV tự sinh)",
		"00:99:88:11:22:33": "Chưa rõ hãng",
	}
	for mac, want := range cases {
		if got := vendorByMAC(mac); got != want {
			t.Errorf("vendorByMAC(%s) = %q, muốn %q", mac, got, want)
		}
	}
}

func TestGuessKind(t *testing.T) {
	cases := []struct {
		host, vendor string
		ports        []int
		ip           string
		want         string
	}{
		{"", "EZVIZ / Hikvision (camera)", []int{554, 8000}, "192.168.1.60", "camera"},
		{"IPC-cam-sau", "", []int{80}, "192.168.1.61", "camera"},
		{"LGwebOSTV", "LG", []int{3000}, "192.168.1.70", "tv"},
		{"", "Sony", []int{8009}, "192.168.1.71", "tv"},
		{"iPhone-cua-be", "Apple", []int{62078}, "192.168.1.80", "dien-thoai"},
		{"Redmi-Note-13", "Xiaomi", nil, "192.168.1.81", "dien-thoai"},
		{"", "ZTE (modem Viettel)", []int{80}, "192.168.1.1", "modem"},
		{"DESKTOP-ABC", "Intel", []int{445, 3389}, "192.168.1.90", "may-tinh"},
		{"", "Chưa rõ hãng", nil, "192.168.1.99", "khac"},
	}
	for _, c := range cases {
		kind, why := guessKind(c.host, c.vendor, c.ports, c.ip, "192.168.1.1")
		if kind != c.want || why == "" {
			t.Errorf("guessKind(%q,%q,%v) = %q (%q), muốn %q", c.host, c.vendor, c.ports, kind, why, c.want)
		}
	}
	// IP modem đã khai báo thắng mọi đoán khác.
	if kind, _ := guessKind("", "Xiaomi", []int{554}, "192.168.1.1", "192.168.1.1"); kind != "modem" {
		t.Errorf("IP modem phải đoán modem, được %q", kind)
	}
}

func TestParseARPTable(t *testing.T) {
	linux := "IP address       HW type     Flags       HW address            Mask     Device\n" +
		"192.168.1.1      0x1         0x2         00:19:c6:aa:bb:cc     *        wlan0\n" +
		"192.168.1.50     0x1         0x0         00:00:00:00:00:00     *        wlan0\n" +
		"192.168.1.60     0x1         0x2         44:19:b6:11:22:33     *        wlan0\n"
	m := parseARPTable(linux)
	if m["192.168.1.1"] != "00:19:C6:AA:BB:CC" || m["192.168.1.60"] != "44:19:B6:11:22:33" {
		t.Fatalf("ARP Linux sai: %v", m)
	}
	if _, ok := m["192.168.1.50"]; ok {
		t.Fatal("mục ARP chưa hoàn chỉnh (flags 0x0) phải bị bỏ")
	}
	windows := "Interface: 192.168.1.10 --- 0x6\n" +
		"  Internet Address      Physical Address      Type\n" +
		"  192.168.1.1           00-19-c6-aa-bb-cc     dynamic\n" +
		"  192.168.1.255         ff-ff-ff-ff-ff-ff     static\n" +
		"  224.0.0.22            01-00-5e-00-00-16     static\n"
	m = parseARPTable(windows)
	if m["192.168.1.1"] != "00:19:C6:AA:BB:CC" {
		t.Fatalf("ARP Windows sai: %v", m)
	}
	if _, ok := m["192.168.1.255"]; ok {
		t.Fatal("MAC broadcast phải bị bỏ")
	}
}

func TestApplyScanResultsAlertAndOffline(t *testing.T) {
	app, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	arp := map[string]string{
		"192.168.1.1":  "00:19:C6:AA:BB:CC",
		"192.168.1.60": "44:19:B6:11:22:33",
	}
	results := []probeResult{
		{IP: "192.168.1.1", Online: true, OpenPorts: []int{80}},
		{IP: "192.168.1.60", Online: true, OpenPorts: []int{554}, Hostname: "IPC-sau-nha"},
		{IP: "192.168.1.61", Online: false},
	}
	app.applyScanResults(results, arp, now)
	if len(app.store.NetDevices) != 2 {
		t.Fatalf("phải thấy 2 thiết bị, được %d", len(app.store.NetDevices))
	}
	if len(app.store.NetAlerts) != 2 {
		t.Fatalf("thiết bị mới phải cảnh báo lạ, được %d cảnh báo", len(app.store.NetAlerts))
	}
	cam := app.netDeviceByMAC("44:19:B6:11:22:33")
	if cam == nil || cam.KindGuess != "camera" || !cam.Online {
		t.Fatalf("camera đoán sai: %+v", cam)
	}
	// Bố mẹ lưu + ghi chú + tin cậy -> quét lại không cảnh báo nữa.
	cam.Name = "Camera sau nhà"
	cam.Note = "Lắp ở hiên, của nhà mình"
	cam.OwnerType = "nguoi-nha"
	cam.Trusted = true
	cam.Saved = true
	app.applyScanResults(results, arp, now.Add(5*time.Minute))
	if len(app.store.NetAlerts) != 2 {
		t.Fatalf("quét lại không được cảnh báo trùng, được %d", len(app.store.NetAlerts))
	}
	if cam.Name != "Camera sau nhà" || cam.Note == "" {
		t.Fatal("tên/ghi chú đã lưu bị mất khi quét lại")
	}
	// Camera tắt: offline + lịch sử ghi nhận.
	results[1].Online = false
	app.applyScanResults(results, arp, now.Add(10*time.Minute))
	if cam.Online {
		t.Fatal("thiết bị không thấy nữa phải offline")
	}
	last := cam.History[len(cam.History)-1]
	if last.Online {
		t.Fatal("lịch sử phải ghi sự kiện offline")
	}
	// Bật lại: online + lịch sử.
	results[1].Online = true
	app.applyScanResults(results, arp, now.Add(15*time.Minute))
	if !cam.Online || !cam.History[len(cam.History)-1].Online {
		t.Fatal("thiết bị bật lại phải online kèm lịch sử")
	}
}

func TestAssignNetDeviceToKid(t *testing.T) {
	app, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	kid := Kid{ID: "kid-1", Name: "Bé Na", Plans: defaultPlans(), BonusMin: map[string]int{}}
	app.store.Kids = append(app.store.Kids, kid)
	now := time.Now()
	app.applyScanResults(
		[]probeResult{{IP: "192.168.1.70", Online: true, OpenPorts: []int{8009}, Hostname: "AndroidTV"}},
		map[string]string{"192.168.1.70": "00:1E:75:11:22:33"}, now)
	nd := app.store.NetDevices[0]

	// Gán qua logic API (mô phỏng bằng handler thật ở test tích hợp);
	// ở đây kiểm tra dữ liệu nền: MAC/IP/kind đoán đủ để gán.
	if nd.MAC == "" || nd.IP == "" || nd.KindGuess != "tv" {
		t.Fatalf("thiết bị quét thiếu dữ liệu để gán: %+v", nd)
	}
}

func TestClassifyDomain(t *testing.T) {
	cases := map[string]string{
		"www.youtube.com":      "YouTube",
		"m.facebook.com":       "Mạng xã hội",
		"www.roblox.com":       "Game trực tuyến",
		"olm.vn":               "Học tập",
		"vio.edu.vn":           "Học tập",
		"www.google.com":       "Tìm kiếm",
		"vnexpress.net":        "Tin tức",
		"shopee.vn":            "Mua sắm",
		"chat.zalo.me":         "Mạng xã hội",
		"trang-la.example.com": "Khác",
	}
	for domain, want := range cases {
		if got := classifyDomain(domain); got != want {
			t.Errorf("classifyDomain(%s) = %q, muốn %q", domain, got, want)
		}
	}
}

func TestUsageByDevice(t *testing.T) {
	now := time.Now()
	log := []BlockEntry{
		{At: now, Domain: "youtube.com", Category: "Video, giải trí", ClientIP: "192.168.1.70", Device: "TV bé"},
		{At: now.Add(time.Minute), Domain: "facebook.com", Category: "Mạng xã hội", ClientIP: "192.168.1.70", Device: "TV bé", Blocked: true},
		{At: now.Add(2 * time.Minute), Domain: "olm.vn", Category: "Học tập", ClientIP: "192.168.1.71", Device: "Tablet bé"},
	}
	usage := usageByDevice(log)
	if len(usage) != 2 {
		t.Fatalf("phải có 2 thiết bị, được %d", len(usage))
	}
	var tv *usageSummary
	for i := range usage {
		if usage[i].ClientIP == "192.168.1.70" {
			tv = &usage[i]
		}
	}
	if tv == nil || tv.Total != 2 || tv.Blocked != 1 ||
		tv.Groups["YouTube"] != 1 || tv.Groups["Mạng xã hội"] != 1 {
		t.Fatalf("tổng hợp sử dụng sai: %+v", tv)
	}
	if !strings.Contains(tv.Recent[0].Domain, "facebook") {
		t.Fatal("recent phải mới nhất trước")
	}
}

// Nhật ký sử dụng qua DNS: bật ghi truy cập thì tên miền hợp lệ được
// ghi kèm nhóm nội dung + tên thiết bị đã lưu; tắt thì không ghi.
func TestDNSUsageLog(t *testing.T) {
	app, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app.store.Kids = append(app.store.Kids, Kid{ID: "kid-1", Name: "Bé Na",
		Plans: defaultPlans(), BonusMin: map[string]int{}})
	app.store.Devices = append(app.store.Devices, Device{ID: "dev-1", KidID: "kid-1",
		Name: "TV của Bé Na", Kind: "tv", IP: "192.168.1.70", Code: "ABC123"})
	app.forwardFn = func(query []byte) ([]byte, error) {
		q, err := parseDNSQuestion(query)
		if err != nil {
			return nil, err
		}
		return buildDNSAnswer(query, q, [][2]any{{uint16(1), []byte{1, 2, 3, 4}}}), nil
	}
	makeQuery := func(name string) []byte {
		q := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
		q = append(q, encodeDNSName(name)...)
		return append(q, 0, 1, 0, 1)
	}
	// Mặc định tắt ghi truy cập hợp lệ.
	app.processDNS("192.168.1.70", makeQuery("olm.vn"))
	if len(app.store.BlockLog) != 0 {
		t.Fatal("mặc định không được ghi truy cập hợp lệ")
	}
	// Bố mẹ bật ghi: ghi kèm nhóm Học tập + tên thiết bị/bé.
	app.store.Filter.LogAllowed = true
	app.processDNS("192.168.1.70", makeQuery("olm.vn"))
	if len(app.store.BlockLog) != 1 {
		t.Fatalf("bật ghi truy cập phải ghi 1 dòng, được %d", len(app.store.BlockLog))
	}
	e := app.store.BlockLog[0]
	if e.Category != "Học tập" || e.Device != "TV của Bé Na" || e.KidName != "Bé Na" || e.Blocked {
		t.Fatalf("dòng nhật ký sử dụng sai: %+v", e)
	}
	usage := usageByDevice(app.store.BlockLog)
	if len(usage) != 1 || usage[0].Groups["Học tập"] != 1 {
		t.Fatalf("tổng hợp sử dụng từ nhật ký DNS sai: %+v", usage)
	}
}
