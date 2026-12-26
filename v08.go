package main

// v0.8 — thư viện hồ sơ modem/router đa nhà mạng + đa hãng, tự nhận diện
// modem tại gateway, adapter điều khiển theo họ modem (best-effort).
//
// An toàn: chỉ thao tác modem nhà bố mẹ khai báo (IP mạng riêng), không
// thử mật khẩu mặc định hàng loạt, không quét/thử đăng nhập thiết bị khác.
// Họ modem chưa kiểm chứng trên máy thật đều ghi "khung chờ kiểm chứng";
// adapter chỉ báo thành công khi modem phản hồi dấu hiệu thành công rõ
// ràng, còn lại chuyển hướng dẫn thủ công từng bước + nhật ký + nút mở lại.

import (
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Mức hỗ trợ tự động của một hồ sơ modem.
const (
	SupportFramework = "khung-cho-kiem-chung" // có adapter, chưa kiểm chứng máy thật
	SupportManual    = "thu-cong"             // chỉ hướng dẫn thủ công
)

type ModemMenus struct {
	MACFilter    string `json:"mac_filter"`
	DNS          string `json:"dns"`
	Devices      string `json:"devices"`
	WifiSchedule string `json:"wifi_schedule"`
	WifiSettings string `json:"wifi_settings"`
	GuestWifi    string `json:"guest_wifi"`
	QoS          string `json:"qos"`
	Reboot       string `json:"reboot"`
}

type ModemProfile struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	ISP         string     `json:"isp,omitempty"` // nhà mạng, rỗng = hãng bán lẻ
	Models      string     `json:"models"`
	DefaultIP   string     `json:"default_ip"`
	DefaultUser string     `json:"default_user"`
	Family      string     `json:"family"` // họ adapter
	Support     string     `json:"support"`
	Menus       ModemMenus `json:"menus"`
	Note        string     `json:"note,omitempty"`
	keywords    []string   // dấu hiệu nhận diện trang quản trị (không xuất JSON)
}

var modemProfiles = []ModemProfile{
	// ---- Nhà mạng Việt Nam ----
	{ID: "viettel-zte", Name: "Viettel — ZTE", ISP: "Viettel", Models: "F670Y, F680, F660, F671Y", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "zte", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "WLAN → MAC Filter (hoặc Security → MAC Filtering)", DNS: "Network → LAN → DHCP Server → DNS", Devices: "Status → LAN/WLAN Client", WifiSchedule: "WLAN → WLAN Schedule (tuỳ firmware)", WifiSettings: "WLAN → Basic / SSID Settings", GuestWifi: "WLAN → Guest Network (tuỳ model)", QoS: "Application → QoS (tuỳ firmware)", Reboot: "Management → System Management → Reboot"},
		Note:     "Modem Viettel cấp phổ biến nhất; tài khoản quản trị xem nhãn dưới đáy modem hoặc hợp đồng.",
		keywords: []string{"zte", "f670", "f680", "f660"}},
	{ID: "viettel-huawei", Name: "Viettel — Huawei", ISP: "Viettel", Models: "HG8145V5, HG8045, HG8245", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "huawei", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "WLAN → WLAN MAC Filter", DNS: "LAN → DHCP Server Configuration → DNS", Devices: "Status → User Device Information", WifiSchedule: "WLAN → WLAN Schedule (tuỳ firmware)", WifiSettings: "WLAN → WLAN Basic Configuration", GuestWifi: "WLAN → Guest Network (tuỳ model)", QoS: "QoS (tuỳ firmware)", Reboot: "System Tools → Reboot"},
		keywords: []string{"huawei", "hg8145", "hg8045", "hg8245", "echolife"}},
	{ID: "vnpt-igate", Name: "VNPT — iGate", ISP: "VNPT", Models: "GW040, GW240, GW020, GW040-H", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "igate", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Wireless → MAC Filter", DNS: "Advanced Setup → LAN → DNS", Devices: "Device Info → ARP / Wireless Clients", WifiSchedule: "Wireless → Advanced (tuỳ firmware)", WifiSettings: "Wireless → Basic", GuestWifi: "Wireless → Guest/Virtual AP (tuỳ model)", QoS: "Advanced Setup → QoS", Reboot: "Management → Reboot"},
		keywords: []string{"igate", "gw040", "gw240", "vnpt"}},
	{ID: "fpt", Name: "FPT — GPON FPT", ISP: "FPT", Models: "G-97RG6M, G-93RG1, AC1000F", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "fpt", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Wi-Fi → MAC Filter / Access Control", DNS: "Network → LAN → DHCP → DNS", Devices: "Status → Connected Devices", WifiSchedule: "Wi-Fi → Schedule (tuỳ firmware)", WifiSettings: "Wi-Fi → Basic Settings", GuestWifi: "Wi-Fi → Guest Network", QoS: "Advanced → QoS (tuỳ firmware)", Reboot: "System → Reboot"},
		keywords: []string{"fpt", "g-97rg6m", "g-93rg1", "ac1000f"}},
	{ID: "mobifone", Name: "MobiFone — modem cấp kèm", ISP: "MobiFone", Models: "ZTE/Huawei OEM tuỳ gói cước", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "zte", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "WLAN/Wireless → MAC Filter", DNS: "Network/LAN → DHCP → DNS", Devices: "Status → Client List", WifiSchedule: "WLAN → Schedule (tuỳ firmware)", WifiSettings: "WLAN/Wireless → Basic", GuestWifi: "Guest Network (tuỳ model)", QoS: "QoS (tuỳ firmware)", Reboot: "Management/System → Reboot"},
		Note:     "Xem nhãn modem để biết hãng thật (ZTE/Huawei) rồi chọn hồ sơ tương ứng nếu nhận diện được.",
		keywords: []string{"mobifone"}},
	{ID: "cmc", Name: "CMC Telecom — modem cấp kèm", ISP: "CMC", Models: "ZTE/Huawei/TP-Link OEM tuỳ gói", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "generic", Support: SupportManual,
		Menus:    ModemMenus{MACFilter: "Wireless/WLAN → MAC Filter", DNS: "LAN → DHCP → DNS", Devices: "Status → Client List", WifiSchedule: "Wireless → Schedule (tuỳ firmware)", WifiSettings: "Wireless → Basic", GuestWifi: "Guest Network (tuỳ model)", QoS: "QoS (tuỳ firmware)", Reboot: "System → Reboot"},
		keywords: []string{"cmc"}},
	{ID: "sctv", Name: "SCTV — modem cấp kèm", ISP: "SCTV", Models: "ZTE/Huawei OEM tuỳ gói", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "generic", Support: SupportManual,
		Menus:    ModemMenus{MACFilter: "Wireless/WLAN → MAC Filter", DNS: "LAN → DHCP → DNS", Devices: "Status → Client List", WifiSchedule: "Wireless → Schedule (tuỳ firmware)", WifiSettings: "Wireless → Basic", GuestWifi: "Guest Network (tuỳ model)", QoS: "QoS (tuỳ firmware)", Reboot: "System → Reboot"},
		keywords: []string{"sctv"}},
	// ---- Hãng bán lẻ phổ biến ----
	{ID: "tplink-archer", Name: "TP-Link — Archer/Deco", Models: "Archer C/A/AX, Deco (web)", DefaultIP: "192.168.0.1", DefaultUser: "admin", Family: "tplink", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Advanced → Security → Access Control (Blacklist)", DNS: "Advanced → Network → DHCP Server → Primary DNS", Devices: "Basic → Network Map → Clients", WifiSchedule: "Advanced → Wireless → Wireless Schedule", WifiSettings: "Basic → Wireless", GuestWifi: "Basic → Guest Network", QoS: "Advanced → QoS", Reboot: "Advanced → System Tools → Reboot"},
		keywords: []string{"tp-link", "tplink", "archer", "deco"}},
	{ID: "asus", Name: "ASUS — RT/GT/TUF", Models: "RT-AX, RT-AC, GT, TUF Gaming", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "asus", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Wireless → Wireless MAC Filter", DNS: "LAN → DHCP Server → DNS Server", Devices: "Network Map → View List", WifiSchedule: "Wireless → Professional → Enable wireless scheduler", WifiSettings: "Wireless → General", GuestWifi: "Guest Network", QoS: "Adaptive QoS → QoS", Reboot: "Administration → Reboot"},
		Note:     "ASUS còn có AiProtection/Parental Controls sẵn trong router, dùng bổ sung rất tốt.",
		keywords: []string{"asus", "rt-ax", "rt-ac", "asuswrt"}},
	{ID: "xiaomi", Name: "Xiaomi / Redmi Router", Models: "AX3000, AX6000, Redmi AX5/AX6", DefaultIP: "192.168.31.1", DefaultUser: "admin", Family: "xiaomi", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Cài đặt nâng cao → Kiểm soát truy cập (Access control)", DNS: "Cài đặt → Cài đặt mạng → DHCP → DNS", Devices: "Thiết bị kết nối", WifiSchedule: "Cài đặt Wi-Fi → Hẹn giờ Wi-Fi", WifiSettings: "Cài đặt Wi-Fi", GuestWifi: "Wi-Fi khách (tuỳ model)", QoS: "QoS / Ưu tiên thiết bị (tuỳ model)", Reboot: "Cài đặt hệ thống → Khởi động lại"},
		keywords: []string{"xiaomi", "miwifi", "redmi"}},
	{ID: "tenda", Name: "Tenda", Models: "AC, F, RX series", DefaultIP: "192.168.0.1", DefaultUser: "admin", Family: "tenda", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Advanced → MAC Filter / Access Control", DNS: "Advanced → DHCP Server → DNS", Devices: "Connected Devices", WifiSchedule: "Wi-Fi Settings → Wi-Fi Schedule", WifiSettings: "Wi-Fi Settings", GuestWifi: "Guest Network", QoS: "Bandwidth Control / QoS", Reboot: "System Settings → Reboot"},
		keywords: []string{"tenda"}},
	{ID: "mercusys", Name: "Mercusys", Models: "MR, MW, Halo", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "mercusys", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Advanced → Security → Access Control", DNS: "Advanced → Network → DHCP Server → DNS", Devices: "Connected Devices", WifiSchedule: "Advanced → Wireless → Wireless Schedule (tuỳ model)", WifiSettings: "Wireless", GuestWifi: "Guest Network", QoS: "Advanced → QoS (tuỳ model)", Reboot: "Advanced → System Tools → Reboot"},
		keywords: []string{"mercusys"}},
	{ID: "dlink", Name: "D-Link", Models: "DIR, DWR, COVR", DefaultIP: "192.168.0.1", DefaultUser: "admin", Family: "dlink", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Features → Firewall → MAC Filtering", DNS: "Settings → Network → DHCP → DNS", Devices: "Home → Connected Clients", WifiSchedule: "Settings → Wireless → Schedule (tuỳ model)", WifiSettings: "Settings → Wireless", GuestWifi: "Settings → Wireless → Guest Zone", QoS: "Features → QoS Engine", Reboot: "Management → System Admin → Reboot"},
		keywords: []string{"d-link", "dlink", "dir-"}},
	{ID: "linksys", Name: "Linksys", Models: "EA, MR (Velop), WRT", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "linksys", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Security → MAC Filtering", DNS: "Connectivity → Local Network → DHCP → DNS", Devices: "Network Map / Devices", WifiSchedule: "Wi-Fi Settings → Schedule (tuỳ model)", WifiSettings: "Wi-Fi Settings", GuestWifi: "Guest Access", QoS: "Media Prioritization", Reboot: "Troubleshooting → Diagnostics → Reboot"},
		keywords: []string{"linksys", "velop"}},
	{ID: "netgear", Name: "Netgear", Models: "R, RAX, Orbi", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "netgear", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "Advanced → Security → Access Control", DNS: "Advanced → Setup → LAN Setup → DNS / Internet Setup", Devices: "Attached Devices", WifiSchedule: "Advanced → Advanced Setup → Wireless Settings → Schedule", WifiSettings: "Wireless", GuestWifi: "Guest Network", QoS: "Dynamic QoS", Reboot: "Advanced → Administration → Reboot"},
		keywords: []string{"netgear", "orbi", "nighthawk"}},
	{ID: "mikrotik", Name: "MikroTik RouterOS", Models: "hAP, RB, CCR (WebFig/REST)", DefaultIP: "192.168.88.1", DefaultUser: "admin", Family: "mikrotik", Support: SupportFramework,
		Menus:    ModemMenus{MACFilter: "IP → Firewall → Filter Rules / Wireless → Access List", DNS: "IP → DHCP Server → Networks → DNS", Devices: "IP → DHCP Server → Leases / Wireless → Registration", WifiSchedule: "System → Scheduler + Wireless interface", WifiSettings: "Wireless → Interfaces", GuestWifi: "Wireless → Virtual AP + DHCP riêng", QoS: "Queues → Simple Queues", Reboot: "System → Reboot"},
		Note:     "RouterOS có REST API chính thức; adapter dùng REST, vẫn cần kiểm chứng trên máy thật của bố mẹ.",
		keywords: []string{"mikrotik", "routeros", "webfig"}},
	{ID: "unifi", Name: "Ubiquiti UniFi", Models: "UniFi Gateway/AP + Controller", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "unifi", Support: SupportManual,
		Menus:    ModemMenus{MACFilter: "UniFi Controller → Clients → Block", DNS: "Settings → Networks → DHCP → DNS Server", Devices: "Clients", WifiSchedule: "Settings → WiFi → Schedule", WifiSettings: "Settings → WiFi", GuestWifi: "Settings → WiFi → Guest Hotspot", QoS: "Settings → Traffic Management / Smart Queues", Reboot: "Devices → Restart"},
		Note:     "UniFi quản lý qua Controller riêng; v0.8 hướng dẫn thủ công trong Controller, chưa gọi API Controller.",
		keywords: []string{"unifi", "ubiquiti"}},
	{ID: "aruba", Name: "Aruba Instant On", Models: "AP11/AP22/AP25, 1930 switch", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "aruba", Support: SupportManual,
		Menus:    ModemMenus{MACFilter: "Instant On Portal/App → Clients → Block", DNS: "Networks → DHCP → DNS", Devices: "Clients", WifiSchedule: "Networks → Schedule", WifiSettings: "Networks → Wi-Fi", GuestWifi: "Guest Network", QoS: "Application Categories / Bandwidth limit", Reboot: "Devices → Restart"},
		Note:     "Aruba Instant On quản lý qua portal/app hãng; v0.8 hướng dẫn thủ công.",
		keywords: []string{"aruba", "instant on"}},
	{ID: "khac", Name: "Khác / chưa rõ hãng", Models: "Modem/router bất kỳ", DefaultIP: "192.168.1.1", DefaultUser: "admin", Family: "generic", Support: SupportManual,
		Menus:    ModemMenus{MACFilter: "Wireless/WLAN → MAC Filter hoặc Access Control", DNS: "LAN → DHCP → DNS", Devices: "Status → Client/Connected Devices", WifiSchedule: "Wireless → Schedule (nếu có)", WifiSettings: "Wireless/WLAN → Basic", GuestWifi: "Guest Network (nếu có)", QoS: "QoS/Bandwidth Control (nếu có)", Reboot: "System/Management → Reboot"},
		keywords: []string{}},
}

func modemProfileByID(id string) *ModemProfile {
	for i := range modemProfiles {
		if modemProfiles[i].ID == id {
			return &modemProfiles[i]
		}
	}
	return nil
}

// currentProfile: hồ sơ đang chọn; dữ liệu cũ chỉ có Brand thì suy ra.
func (a *App) currentProfile() *ModemProfile {
	if p := modemProfileByID(a.store.Modem.Profile); p != nil {
		return p
	}
	if p := modemProfileByID(a.store.Modem.Brand); p != nil {
		return p
	}
	return modemProfileByID("khac")
}

func supportLabel(s string) string {
	if s == SupportFramework {
		return "Tự động khung chờ kiểm chứng trên modem thật"
	}
	return "Hướng dẫn thủ công từng bước"
}

// ---- Adapter theo họ modem ----

type familySpec struct {
	loginPath, userField, passField string
	macPath, dnsPath, devicesPath   string
	wifiPath, rebootPath            string
	basicAuth                       bool // đăng nhập HTTP Basic thay vì form
}

var familySpecs = map[string]familySpec{
	"zte":      {loginPath: "/", userField: "Username", passField: "Password", macPath: "/wlan_mac_filter.cgi", dnsPath: "/lan_dhcp.cgi", devicesPath: "/status_client.cgi", wifiPath: "/wlan_basic.cgi", rebootPath: "/management_reboot.cgi"},
	"huawei":   {loginPath: "/login.cgi", userField: "Username", passField: "Password", macPath: "/html/wlan/macfilter.cgi", dnsPath: "/html/lan/dhcp.cgi", devicesPath: "/html/status/client.cgi", wifiPath: "/html/wlan/basic.cgi", rebootPath: "/html/system/reboot.cgi"},
	"igate":    {loginPath: "/login.cgi", userField: "username", passField: "password", macPath: "/wireless/macfilter.cgi", dnsPath: "/lan/dhcp.cgi", devicesPath: "/status/clients.cgi", wifiPath: "/wireless/basic.cgi", rebootPath: "/management/reboot.cgi", basicAuth: true},
	"fpt":      {loginPath: "/login.cgi", userField: "username", passField: "password", macPath: "/wifi/macfilter.cgi", dnsPath: "/network/lan/dhcp.cgi", devicesPath: "/status/devices.cgi", wifiPath: "/wifi/basic.cgi", rebootPath: "/system/reboot.cgi"},
	"tplink":   {loginPath: "/cgi-bin/luci/;stok=/login", userField: "username", passField: "password", macPath: "/cgi-bin/luci/;stok=/admin/access_control", dnsPath: "/cgi-bin/luci/;stok=/admin/dhcp", devicesPath: "/cgi-bin/luci/;stok=/admin/clients", wifiPath: "/cgi-bin/luci/;stok=/admin/wireless", rebootPath: "/cgi-bin/luci/;stok=/admin/reboot"},
	"asus":     {loginPath: "/login.cgi", userField: "login_username", passField: "login_passwd", macPath: "/apply.cgi", dnsPath: "/apply.cgi", devicesPath: "/update_clients.asp", wifiPath: "/apply.cgi", rebootPath: "/apply.cgi"},
	"xiaomi":   {loginPath: "/cgi-bin/luci/api/xqsystem/login", userField: "username", passField: "password", macPath: "/cgi-bin/luci/api/xqnetwork/macfilter", dnsPath: "/cgi-bin/luci/api/xqnetwork/dhcp", devicesPath: "/cgi-bin/luci/api/xqnetwork/devicelist", wifiPath: "/cgi-bin/luci/api/xqnetwork/wifi", rebootPath: "/cgi-bin/luci/api/xqsystem/reboot"},
	"tenda":    {loginPath: "/login/Auth", userField: "username", passField: "password", macPath: "/goform/setMacFilter", dnsPath: "/goform/setDhcp", devicesPath: "/goform/getClientList", wifiPath: "/goform/setWifi", rebootPath: "/goform/reboot"},
	"mercusys": {loginPath: "/cgi-bin/luci/;stok=/login", userField: "username", passField: "password", macPath: "/cgi-bin/luci/;stok=/admin/access_control", dnsPath: "/cgi-bin/luci/;stok=/admin/dhcp", devicesPath: "/cgi-bin/luci/;stok=/admin/clients", wifiPath: "/cgi-bin/luci/;stok=/admin/wireless", rebootPath: "/cgi-bin/luci/;stok=/admin/reboot"},
	"dlink":    {loginPath: "/login.cgi", userField: "username", passField: "password", macPath: "/macfilter.cgi", dnsPath: "/network.cgi", devicesPath: "/clients.cgi", wifiPath: "/wireless.cgi", rebootPath: "/reboot.cgi"},
	"linksys":  {loginPath: "/login.cgi", userField: "username", passField: "password", macPath: "/security/macfilter.cgi", dnsPath: "/connectivity/lan.cgi", devicesPath: "/devices.cgi", wifiPath: "/wifi/settings.cgi", rebootPath: "/troubleshooting/reboot.cgi"},
	"netgear":  {loginPath: "/start.htm", userField: "username", passField: "password", macPath: "/access_control.cgi", dnsPath: "/lan_setup.cgi", devicesPath: "/attached_devices.cgi", wifiPath: "/wireless.cgi", rebootPath: "/reboot.cgi", basicAuth: true},
	"mikrotik": {loginPath: "/rest/system/identity", macPath: "/rest/ip/firewall/filter", dnsPath: "/rest/ip/dhcp-server/network", devicesPath: "/rest/ip/dhcp-server/lease", wifiPath: "/rest/interface/wireless", rebootPath: "/rest/system/reboot", basicAuth: true},
	"generic":  {loginPath: "/", userField: "username", passField: "password", macPath: "/macfilter.cgi", dnsPath: "/dhcp.cgi", devicesPath: "/clients.cgi", wifiPath: "/wireless.cgi", rebootPath: "/reboot.cgi"},
}

// modemBaseURL chuẩn hoá địa chỉ modem bố mẹ khai báo. Chỉ chấp nhận IP
// mạng riêng/loopback (modem nhà), không cho trỏ ra internet.
func modemBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("chưa điền IP modem")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("địa chỉ modem không hợp lệ")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if ip == nil {
		if !strings.HasSuffix(host, ".local") && strings.Contains(host, ".") {
			return "", fmt.Errorf("chỉ thao tác modem trong mạng nhà (IP mạng riêng), không trỏ ra internet")
		}
	} else if !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
		return "", fmt.Errorf("chỉ thao tác modem trong mạng nhà (IP mạng riêng), không trỏ ra internet")
	}
	return strings.TrimSuffix(u.Scheme+"://"+u.Host, "/"), nil
}

type modemAdapter struct {
	profile *ModemProfile
	spec    familySpec
	base    string
	user    string
	pass    string
	client  *http.Client
}

func (a *App) newModemAdapter() (*modemAdapter, error) {
	p := a.currentProfile()
	if p.Support != SupportFramework {
		return nil, fmt.Errorf("hồ sơ %s hiện ở mức hướng dẫn thủ công", p.Name)
	}
	base, err := modemBaseURL(a.store.Modem.IP)
	if err != nil {
		return nil, err
	}
	pw, err := a.decryptModemPassword(a.store.Modem.PasswordEnc)
	if err != nil || pw == "" || strings.TrimSpace(a.store.Modem.Username) == "" {
		return nil, fmt.Errorf("chưa điền tài khoản/mật khẩu quản trị modem")
	}
	jar, _ := cookiejar.New(nil)
	return &modemAdapter{
		profile: p, spec: familySpecs[p.Family], base: base,
		user: a.store.Modem.Username, pass: pw,
		client: &http.Client{Timeout: 8 * time.Second, Jar: jar,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}, // modem nhà hay dùng chứng thư tự ký
	}, nil
}

var successMarkers = []string{"success", "thành công", "apply ok", "\"code\":0", "\"code\": 0", "saved", "đã lưu", "logout"}

func looksSuccess(status int, body string) bool {
	if status < 200 || status >= 400 {
		return false
	}
	t := strings.ToLower(body)
	for _, bad := range []string{"login failed", "sai mật khẩu", "invalid password", "authentication failed", "permission denied"} {
		if strings.Contains(t, bad) {
			return false
		}
	}
	for _, m := range successMarkers {
		if strings.Contains(t, m) {
			return true
		}
	}
	return false
}

func (ad *modemAdapter) post(path string, form url.Values) (int, string, error) {
	req, err := http.NewRequest("POST", ad.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if ad.spec.basicAuth {
		req.SetBasicAuth(ad.user, ad.pass)
	}
	resp, err := ad.client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	return resp.StatusCode, string(b), nil
}

func (ad *modemAdapter) get(path string) (int, string, error) {
	req, err := http.NewRequest("GET", ad.base+path, nil)
	if err != nil {
		return 0, "", err
	}
	if ad.spec.basicAuth {
		req.SetBasicAuth(ad.user, ad.pass)
	}
	resp, err := ad.client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	return resp.StatusCode, string(b), nil
}

// login đăng nhập web quản trị đúng một lần bằng thông tin bố mẹ đã nhập
// (không thử mật khẩu mặc định hàng loạt).
func (ad *modemAdapter) login() error {
	if ad.spec.basicAuth {
		st, body, err := ad.get(ad.spec.loginPath)
		if err != nil {
			return err
		}
		if st == 401 || st == 403 {
			return fmt.Errorf("modem từ chối tài khoản/mật khẩu quản trị")
		}
		_ = body
		return nil
	}
	form := url.Values{ad.spec.userField: {ad.user}, ad.spec.passField: {ad.pass}}
	st, body, err := ad.post(ad.spec.loginPath, form)
	if err != nil {
		return err
	}
	if !looksSuccess(st, body) {
		return fmt.Errorf("đăng nhập tự động chưa khớp firmware modem này (HTTP %d)", st)
	}
	return nil
}

func (ad *modemAdapter) setMACBlock(mac string, cut bool) error {
	if err := ad.login(); err != nil {
		return err
	}
	action := "add-blacklist"
	if !cut {
		action = "remove-blacklist"
	}
	form := url.Values{"mac": {mac}, "action": {action}, "mode": {"blacklist"}, "enable": {"1"}}
	st, body, err := ad.post(ad.spec.macPath, form)
	if err != nil {
		return err
	}
	if !looksSuccess(st, body) {
		return fmt.Errorf("modem chưa xác nhận lọc MAC (HTTP %d) — firmware có thể khác đường dẫn", st)
	}
	return nil
}

func (ad *modemAdapter) setDNS(primary, secondary string) error {
	if err := ad.login(); err != nil {
		return err
	}
	form := url.Values{"dns1": {primary}, "dns2": {secondary}, "primary_dns": {primary}, "secondary_dns": {secondary}}
	st, body, err := ad.post(ad.spec.dnsPath, form)
	if err != nil {
		return err
	}
	if !looksSuccess(st, body) {
		return fmt.Errorf("modem chưa xác nhận đổi DNS (HTTP %d)", st)
	}
	return nil
}

type ModemClient struct {
	MAC      string `json:"mac"`
	IP       string `json:"ip,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	Band     string `json:"band,omitempty"` // 2.4GHz | 5GHz nếu modem cung cấp
	Channel  int    `json:"channel,omitempty"`
	RSSI     int    `json:"rssi,omitempty"` // dBm nếu modem cung cấp
	Source   string `json:"source"`
}

var (
	macFindRe  = regexp.MustCompile(`(?i)\b([0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	ipv4FindRe = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	rssiRe     = regexp.MustCompile(`(?i)(?:rssi|signal|tín hiệu)[^-\d]{0,12}(-\d{2,3})`)
	bandRe     = regexp.MustCompile(`(?i)\b(2\.4|5)\s*ghz\b`)
	chanRe     = regexp.MustCompile(`(?i)(?:channel|kênh|chan)[^\d]{0,8}(\d{1,3})`)
)

// parseModemClients tách danh sách client từ trang modem trả về (HTML/JSON
// tuỳ hãng): mỗi dòng/đoạn chứa MAC kèm IP/băng tần/RSSI gần đó nếu có.
func parseModemClients(body, source string) []ModemClient {
	var out []ModemClient
	seen := map[string]bool{}
	lines := strings.FieldsFunc(body, func(r rune) bool { return r == '\n' || r == ';' })
	for _, line := range lines {
		m := macFindRe.FindString(line)
		if m == "" {
			continue
		}
		mac, err := normalizeMAC(m)
		if err != nil || mac == "" || seen[mac] {
			continue
		}
		seen[mac] = true
		c := ModemClient{MAC: mac, Source: source}
		if ip := ipv4FindRe.FindString(line); ip != "" {
			c.IP = ip
		}
		if b := bandRe.FindStringSubmatch(line); b != nil {
			c.Band = b[1] + "GHz"
		}
		if r := rssiRe.FindStringSubmatch(line); r != nil {
			c.RSSI, _ = strconv.Atoi(r[1])
		}
		if ch := chanRe.FindStringSubmatch(line); ch != nil {
			c.Channel, _ = strconv.Atoi(ch[1])
		}
		out = append(out, c)
	}
	return out
}

func (ad *modemAdapter) listClients() ([]ModemClient, error) {
	if err := ad.login(); err != nil {
		return nil, err
	}
	st, body, err := ad.get(ad.spec.devicesPath)
	if err != nil {
		return nil, err
	}
	if st < 200 || st >= 400 {
		return nil, fmt.Errorf("modem trả HTTP %d khi đọc danh sách thiết bị", st)
	}
	return parseModemClients(body, "modem "+ad.profile.Name), nil
}

// control gửi lệnh điều khiển Wi-Fi/QoS/khởi động lại theo họ modem.
func (ad *modemAdapter) control(action string, form url.Values) error {
	if err := ad.login(); err != nil {
		return err
	}
	path := ad.spec.wifiPath
	if action == "reboot" {
		path = ad.spec.rebootPath
	}
	if form == nil {
		form = url.Values{}
	}
	form.Set("action", action)
	st, body, err := ad.post(path, form)
	if err != nil {
		return err
	}
	if !looksSuccess(st, body) {
		return fmt.Errorf("modem chưa xác nhận lệnh %s (HTTP %d)", action, st)
	}
	return nil
}

// ---- Nhận diện modem tại gateway ----

type ModemDetectResult struct {
	IP         string   `json:"ip"`
	Port       int      `json:"port,omitempty"`
	Title      string   `json:"title,omitempty"`
	Server     string   `json:"server,omitempty"`
	ProfileIDs []string `json:"profile_ids,omitempty"`
	Message    string   `json:"message"`
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// matchProfiles đoán hồ sơ từ tiêu đề/Server/nội dung trang quản trị.
func matchProfiles(text string) []string {
	t := strings.ToLower(text)
	type scored struct {
		id    string
		score int
	}
	var ss []scored
	for _, p := range modemProfiles {
		score := 0
		for _, kw := range p.keywords {
			if kw != "" && strings.Contains(t, kw) {
				score += len(kw)
			}
		}
		if score > 0 {
			ss = append(ss, scored{p.ID, score})
		}
	}
	sort.Slice(ss, func(i, j int) bool { return ss[i].score > ss[j].score })
	out := []string{}
	for _, s := range ss {
		out = append(out, s.id)
	}
	return out
}

func probeModem(ip string, port int) *ModemDetectResult {
	scheme := "http"
	if port == 443 {
		scheme = "https"
	}
	client := &http.Client{Timeout: 3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Get(fmt.Sprintf("%s://%s:%d/", scheme, ip, port))
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	title := ""
	if m := titleRe.FindSubmatch(body); m != nil {
		title = strings.TrimSpace(string(m[1]))
	}
	server := resp.Header.Get("Server")
	ids := matchProfiles(title + " " + server + " " + string(body))
	return &ModemDetectResult{IP: ip, Port: port, Title: title, Server: server, ProfileIDs: ids}
}

// gatewayCandidates: IP modem bố mẹ khai báo + địa chỉ .1 của dải mạng
// laptop đang nối (gateway thường gặp). Chỉ dò các địa chỉ này.
func (a *App) gatewayCandidates() []string {
	seen := map[string]bool{}
	var out []string
	add := func(ip string) {
		if ip != "" && !seen[ip] {
			seen[ip] = true
			out = append(out, ip)
		}
	}
	if base, err := modemBaseURL(a.store.Modem.IP); err == nil {
		if u, err := url.Parse(base); err == nil {
			add(u.Hostname())
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, ad := range addrs {
		ipnet, ok := ad.(*net.IPNet)
		if !ok {
			continue
		}
		ip4 := ipnet.IP.To4()
		if ip4 == nil || !ip4.IsPrivate() {
			continue
		}
		add(fmt.Sprintf("%d.%d.%d.1", ip4[0], ip4[1], ip4[2]))
	}
	return out
}

func (a *App) detectModem() []ModemDetectResult {
	var out []ModemDetectResult
	for _, ip := range a.gatewayCandidates() {
		ports := []int{80, 443, 8080}
		// Modem bố mẹ khai báo kèm cổng riêng thì dò cổng đó trước.
		if base, err := modemBaseURL(a.store.Modem.IP); err == nil {
			if u, err := url.Parse(base); err == nil && u.Hostname() == ip && u.Port() != "" {
				if p, err := strconv.Atoi(u.Port()); err == nil {
					ports = append([]int{p}, ports...)
				}
			}
		}
		for _, port := range ports {
			if r := probeModem(ip, port); r != nil {
				if len(r.ProfileIDs) > 0 {
					names := []string{}
					for _, id := range r.ProfileIDs {
						if p := modemProfileByID(id); p != nil {
							names = append(names, p.Name)
						}
					}
					r.Message = "Đoán hãng/model: " + strings.Join(names, " · ") + ". Bố mẹ chọn hồ sơ khớp nhãn modem rồi lưu."
				} else {
					r.Message = "Có trang quản trị nhưng chưa nhận diện được hãng; chọn hồ sơ theo nhãn dưới đáy modem hoặc hồ sơ Khác."
				}
				out = append(out, *r)
				break // một cổng trả lời là đủ cho địa chỉ này
			}
		}
	}
	return out
}

// ---- Hướng dẫn thủ công theo hồ sơ ----

func (a *App) profileManualSteps(action, mac string, cut bool) []string {
	p := a.currentProfile()
	ip := a.store.Modem.IP
	if ip == "" {
		ip = p.DefaultIP
	}
	switch action {
	case "dns":
		return []string{
			"Mở trình duyệt vào http://" + ip + " và đăng nhập quản trị modem " + p.Name + ".",
			"Vào mục: " + p.Menus.DNS + ".",
			"Đặt DNS chính 1.1.1.3, DNS phụ 1.0.0.3 (Cloudflare for Families chặn trang người lớn/mã độc cho cả nhà), bấm Save/Apply.",
			"Khởi động lại modem hoặc ngắt/nối lại Wi-Fi trên thiết bị để nhận DNS mới.",
			"Muốn quay lại: xoá DNS đã đặt, để modem tự nhận DNS nhà mạng.",
		}
	case "reboot":
		return []string{
			"Mở trình duyệt vào http://" + ip + " và đăng nhập quản trị modem " + p.Name + ".",
			"Vào mục: " + p.Menus.Reboot + ", bấm Reboot/Restart và xác nhận.",
			"Cả nhà mất mạng khoảng 2–5 phút trong lúc modem khởi động lại.",
		}
	case "wifi":
		return []string{
			"Mở trình duyệt vào http://" + ip + " và đăng nhập quản trị modem " + p.Name + ".",
			"Bật/tắt băng tần, đổi tên/mật khẩu Wi-Fi tại: " + p.Menus.WifiSettings + ".",
			"Wi-Fi khách tại: " + p.Menus.GuestWifi + "; lịch tắt/mở Wi-Fi tại: " + p.Menus.WifiSchedule + "; ưu tiên băng thông tại: " + p.Menus.QoS + ".",
			"Đổi tên/mật khẩu Wi-Fi xong mọi thiết bị sẽ rớt mạng và phải nối lại bằng thông tin mới.",
		}
	default: // cắt/mở MAC
		act := "thêm MAC vào danh sách chặn (Blacklist/Deny)"
		if !cut {
			act = "xoá MAC khỏi danh sách chặn"
		}
		return []string{
			"Mở trình duyệt vào http://" + ip + " và đăng nhập quản trị modem " + p.Name + ".",
			"Vào mục: " + p.Menus.MACFilter + ".",
			"Chọn chế độ Blacklist/Deny rồi " + act + ": " + mac + ".",
			"Bấm Apply/Save; chỉ thiết bị đó mất Wi-Fi, thiết bị khác không ảnh hưởng.",
			"Muốn mở lại: quay lại mục lọc MAC và xoá MAC " + mac + " khỏi danh sách chặn, hoặc bấm nút Mở mạng trong phần mềm.",
		}
	}
}

// tryAutoMACFilterV08: adapter theo hồ sơ đang chọn.
func (a *App) tryAutoMACFilterV08(mac string, cut bool) (bool, string) {
	ad, err := a.newModemAdapter()
	if err != nil {
		return false, err.Error()
	}
	if err := ad.setMACBlock(mac, cut); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// ---- API v0.8 ----

func (a *App) modemProfilesAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	type view struct {
		ModemProfile
		SupportLabel string `json:"support_label"`
	}
	out := []view{}
	for _, p := range modemProfiles {
		out = append(out, view{p, supportLabel(p.Support)})
	}
	writeJSON(w, map[string]any{"profiles": out, "current": a.currentProfile().ID})
}

func (a *App) modemDetectAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	res := a.detectModem()
	a.modemLog("nhan-dien", "gateway", fmt.Sprintf("Dò %d địa chỉ, thấy %d trang quản trị", len(a.gatewayCandidates()), len(res)))
	a.saveLocked()
	writeJSON(w, map[string]any{"results": res})
}

func (a *App) modemDNSAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ Primary, Secondary string }
	readJSON(r, &in)
	if in.Primary == "" {
		in.Primary = "1.1.1.3"
	}
	if in.Secondary == "" {
		in.Secondary = "1.0.0.3"
	}
	if net.ParseIP(in.Primary) == nil || net.ParseIP(in.Secondary) == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "DNS phải là địa chỉ IP hợp lệ"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	ad, err := a.newModemAdapter()
	if err == nil {
		err = ad.setDNS(in.Primary, in.Secondary)
	}
	if err == nil {
		a.modemLog("doi-dns", a.currentProfile().Name, "Tự động thành công: "+in.Primary+"/"+in.Secondary)
		a.saveLocked()
		writeJSON(w, ModemResult{OK: true, Message: "Đã đổi DNS modem thành " + in.Primary + " / " + in.Secondary + ". Thiết bị nối lại Wi-Fi sẽ nhận DNS mới."})
		return
	}
	a.modemLog("doi-dns", a.currentProfile().Name, "Thủ công ("+err.Error()+")")
	a.saveLocked()
	writeJSON(w, ModemResult{Manual: true, Message: "Chưa tự động được (" + err.Error() + "). Làm theo hướng dẫn dưới đây:", Steps: a.profileManualSteps("dns", "", true)})
}

func (a *App) modemDevicesAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	ad, err := a.newModemAdapter()
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "message": err.Error() + ". Xem danh sách thiết bị thủ công tại: " + a.currentProfile().Menus.Devices, "clients": []ModemClient{}})
		return
	}
	clients, err := ad.listClients()
	if err != nil {
		a.modemLog("danh-sach-thiet-bi", a.currentProfile().Name, "Lỗi: "+err.Error())
		a.saveLocked()
		writeJSON(w, map[string]any{"ok": false, "message": err.Error() + ". Xem thủ công tại: " + a.currentProfile().Menus.Devices, "clients": []ModemClient{}})
		return
	}
	a.modemLog("danh-sach-thiet-bi", a.currentProfile().Name, fmt.Sprintf("Modem thấy %d thiết bị", len(clients)))
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "clients": clients,
		"message": fmt.Sprintf("Modem %s thấy %d thiết bị. Băng tần/RSSI chỉ có khi modem cung cấp trong danh sách client.", a.currentProfile().Name, len(clients))})
}

// modemControlAPI: reboot / wifi-radio / wifi-ssid / guest-wifi / qos.
// Mọi lệnh nguy hiểm bắt buộc Confirm=true từ giao diện bố mẹ.
func (a *App) modemControlAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Action   string
		Confirm  bool
		Band     string // 2.4 | 5 | all
		Enable   bool
		SSID     string
		Password string
		MAC      string
		Priority string // cao | thuong | thap (QoS)
	}
	readJSON(r, &in)
	dangerous := map[string]bool{"reboot": true, "wifi-radio": true, "wifi-ssid": true}
	if dangerous[in.Action] && !in.Confirm {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thao tác này cần bố mẹ xác nhận (cả nhà có thể mất mạng tạm thời)"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	form := url.Values{}
	manualAction := "wifi"
	switch in.Action {
	case "reboot":
		manualAction = "reboot"
	case "wifi-radio":
		form.Set("band", in.Band)
		form.Set("enable", map[bool]string{true: "1", false: "0"}[in.Enable])
	case "wifi-ssid":
		if strings.TrimSpace(in.SSID) == "" {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": "Chưa nhập tên Wi-Fi mới"})
			return
		}
		form.Set("ssid", in.SSID)
		if in.Password != "" {
			if len(in.Password) < 8 {
				w.WriteHeader(400)
				writeJSON(w, map[string]any{"error": "Mật khẩu Wi-Fi cần ít nhất 8 ký tự"})
				return
			}
			form.Set("wifi_password", in.Password)
			// Lưu mã hoá để bố mẹ xem lại/QR; không ghi log mật khẩu.
			if enc, err := a.encryptModemPassword(in.Password); err == nil {
				a.store.GuestWifi.PassEnc = enc
			}
		}
		a.store.GuestWifi.SSID = in.SSID
	case "guest-wifi":
		form.Set("guest_enable", map[bool]string{true: "1", false: "0"}[in.Enable])
	case "qos":
		mac, err := normalizeMAC(in.MAC)
		if err != nil || mac == "" {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": "QoS cần địa chỉ MAC thiết bị hợp lệ"})
			return
		}
		form.Set("mac", mac)
		form.Set("priority", in.Priority)
	default:
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Lệnh modem không hỗ trợ: " + in.Action})
		return
	}
	ad, err := a.newModemAdapter()
	if err == nil {
		err = ad.control(in.Action, form)
	}
	if err == nil {
		a.modemLog(in.Action, a.currentProfile().Name, "Tự động thành công")
		a.saveLocked()
		writeJSON(w, ModemResult{OK: true, Message: "Modem đã xác nhận lệnh " + in.Action + "."})
		return
	}
	a.modemLog(in.Action, a.currentProfile().Name, "Thủ công ("+err.Error()+")")
	a.saveLocked()
	writeJSON(w, ModemResult{Manual: true,
		Message: "Chưa tự động được trên hồ sơ này (" + err.Error() + "). Hồ sơ " + a.currentProfile().Name + " ở mức " + supportLabel(a.currentProfile().Support) + "; làm thủ công theo hướng dẫn:",
		Steps:   a.profileManualSteps(manualAction, "", true)})
}
