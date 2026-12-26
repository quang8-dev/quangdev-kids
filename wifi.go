package main

// v0.8 (bổ sung) — trung tâm quản lý Wi-Fi trên laptop bố mẹ:
// mạng laptop đang nối, quét mạng xung quanh gợi ý kênh ít nhiễu,
// kiểm tra tốc độ/latency, trạng thái Wi-Fi từng thiết bị, lịch Wi-Fi.
//
// Chỉ đọc thông tin Wi-Fi của chính laptop và mạng nhà bố mẹ khai báo;
// không thử mật khẩu Wi-Fi xung quanh, không phá sóng/ngắt thiết bị
// người khác. Số liệu băng tần/RSSI từng thiết bị chỉ có khi modem cung
// cấp danh sách client; hệ điều hành không cho đọc thì ghi rõ giới hạn.

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type WifiCurrent struct {
	Connected   bool   `json:"connected"`
	SSID        string `json:"ssid,omitempty"`
	BSSID       string `json:"bssid,omitempty"`
	Band        string `json:"band,omitempty"`
	Channel     int    `json:"channel,omitempty"`
	SignalPct   int    `json:"signal_pct,omitempty"`
	RSSI        int    `json:"rssi,omitempty"` // dBm ước lượng từ % tín hiệu
	LinkMbps    int    `json:"link_mbps,omitempty"`
	Radio       string `json:"radio,omitempty"`
	Security    string `json:"security,omitempty"`
	Source      string `json:"source"`
	Limitations string `json:"limitations,omitempty"`
}

type WifiNetwork struct {
	SSID      string `json:"ssid"`
	BSSID     string `json:"bssid,omitempty"`
	Band      string `json:"band,omitempty"`
	Channel   int    `json:"channel,omitempty"`
	SignalPct int    `json:"signal_pct,omitempty"`
	Security  string `json:"security,omitempty"`
}

type WifiHistoryEntry struct {
	At         time.Time `json:"at"`
	SSID       string    `json:"ssid,omitempty"`
	Band       string    `json:"band,omitempty"`
	Channel    int       `json:"channel,omitempty"`
	SignalPct  int       `json:"signal_pct,omitempty"`
	ModemMs    float64   `json:"modem_ms,omitempty"`
	InternetMs float64   `json:"internet_ms,omitempty"`
	DownMbps   float64   `json:"down_mbps,omitempty"`
}

type WifiSchedule struct {
	Enabled  bool   `json:"enabled"`
	OffTime  string `json:"off_time"` // "22:00" tắt Wi-Fi (giờ ngủ)
	OnTime   string `json:"on_time"`  // "06:00" mở lại
	Band     string `json:"band"`     // all | 2.4 | 5
	LastDone string `json:"last_done,omitempty"`
}

// signalPctToRSSI ước lượng dBm từ % tín hiệu Windows (xấp xỉ tuyến tính).
func signalPctToRSSI(pct int) int {
	if pct <= 0 {
		return 0
	}
	return pct/2 - 100
}

func kvLines(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		k := strings.TrimSpace(strings.ToLower(line[:i]))
		v := strings.TrimSpace(line[i+1:])
		if k != "" && v != "" {
			if _, dup := out[k]; !dup {
				out[k] = v
			}
		}
	}
	return out
}

var pctRe = regexp.MustCompile(`(\d{1,3})\s*%`)

// parseNetshInterfaces đọc `netsh wlan show interfaces` (Windows).
func parseNetshInterfaces(text string) WifiCurrent {
	kv := kvLines(text)
	c := WifiCurrent{Source: "Windows netsh wlan"}
	c.SSID = kv["ssid"]
	c.BSSID = strings.ToUpper(kv["bssid"])
	c.Band = kv["band"]
	c.Radio = kv["radio type"]
	c.Security = kv["authentication"]
	if v, err := strconv.Atoi(kv["channel"]); err == nil {
		c.Channel = v
	}
	if m := pctRe.FindStringSubmatch(kv["signal"]); m != nil {
		c.SignalPct, _ = strconv.Atoi(m[1])
		c.RSSI = signalPctToRSSI(c.SignalPct)
	}
	for _, k := range []string{"receive rate (mbps)", "transmit rate (mbps)"} {
		if f, err := strconv.ParseFloat(kv[k], 64); err == nil && int(f) > c.LinkMbps {
			c.LinkMbps = int(f)
		}
	}
	c.Connected = c.SSID != "" && !strings.Contains(strings.ToLower(kv["state"]), "disconnected")
	if c.Band == "" && c.Channel > 0 {
		if c.Channel <= 14 {
			c.Band = "2.4GHz"
		} else {
			c.Band = "5GHz"
		}
	}
	if !c.Connected {
		c.Limitations = "Laptop chưa nối Wi-Fi (có thể đang dùng dây mạng) nên không đọc được SSID/kênh/tín hiệu."
	}
	return c
}

// parseNetshNetworks đọc `netsh wlan show networks mode=bssid`.
func parseNetshNetworks(text string) []WifiNetwork {
	var out []WifiNetwork
	var cur *WifiNetwork
	flush := func() {
		if cur != nil && cur.SSID != "" {
			out = append(out, *cur)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		lower := strings.ToLower(trim)
		switch {
		case strings.HasPrefix(lower, "ssid ") && strings.Contains(trim, ":"):
			flush()
			cur = &WifiNetwork{SSID: strings.TrimSpace(trim[strings.Index(trim, ":")+1:])}
		case cur == nil:
			continue
		case strings.HasPrefix(lower, "authentication"):
			cur.Security = strings.TrimSpace(trim[strings.Index(trim, ":")+1:])
		case strings.HasPrefix(lower, "bssid"):
			// Một SSID nhiều BSSID: tách thành từng mạng để gợi ý kênh đúng.
			bssid := strings.ToUpper(strings.TrimSpace(trim[strings.Index(trim, ":")+1:]))
			if cur.BSSID != "" {
				clone := *cur
				flush()
				cur = &WifiNetwork{SSID: clone.SSID, Security: clone.Security}
			}
			cur.BSSID = bssid
		case strings.HasPrefix(lower, "signal"):
			if m := pctRe.FindStringSubmatch(trim); m != nil {
				cur.SignalPct, _ = strconv.Atoi(m[1])
			}
		case strings.HasPrefix(lower, "band"):
			cur.Band = strings.TrimSpace(trim[strings.Index(trim, ":")+1:])
		case strings.HasPrefix(lower, "channel"):
			cur.Channel, _ = strconv.Atoi(strings.TrimSpace(trim[strings.Index(trim, ":")+1:]))
		}
	}
	flush()
	for i := range out {
		if out[i].Band == "" && out[i].Channel > 0 {
			if out[i].Channel <= 14 {
				out[i].Band = "2.4GHz"
			} else {
				out[i].Band = "5GHz"
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SignalPct > out[j].SignalPct })
	return out
}

// parseNmcliWifi đọc `nmcli -t -f ACTIVE,SSID,CHAN,SIGNAL,SECURITY dev wifi` (Linux).
func parseNmcliWifi(text string) (WifiCurrent, []WifiNetwork) {
	cur := WifiCurrent{Source: "Linux nmcli"}
	var nets []WifiNetwork
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		parts := strings.Split(line, ":")
		if len(parts) < 5 {
			continue
		}
		ch, _ := strconv.Atoi(parts[2])
		sig, _ := strconv.Atoi(parts[3])
		band := "2.4GHz"
		if ch > 14 {
			band = "5GHz"
		}
		n := WifiNetwork{SSID: parts[1], Channel: ch, SignalPct: sig, Security: parts[4], Band: band}
		if n.SSID != "" {
			nets = append(nets, n)
		}
		if parts[0] == "yes" {
			cur = WifiCurrent{Connected: true, SSID: n.SSID, Band: band, Channel: ch,
				SignalPct: sig, RSSI: signalPctToRSSI(sig), Security: n.Security, Source: "Linux nmcli"}
		}
	}
	if !cur.Connected {
		cur.Limitations = "Không đọc được Wi-Fi laptop đang nối (nmcli không có dữ liệu hoặc laptop dùng dây mạng)."
	}
	return cur, nets
}

func runWifiCmd(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.Output()
	return string(out), err
}

// laptopWifi đọc Wi-Fi laptop theo hệ điều hành; lỗi thì trả giới hạn rõ.
func laptopWifi() (WifiCurrent, []WifiNetwork) {
	switch runtime.GOOS {
	case "windows":
		cur := WifiCurrent{Source: "Windows netsh wlan"}
		if out, err := runWifiCmd("netsh", "wlan", "show", "interfaces"); err == nil {
			cur = parseNetshInterfaces(out)
		} else {
			cur.Limitations = "Windows không cho đọc Wi-Fi qua netsh (thiếu card Wi-Fi hoặc dịch vụ WLAN tắt)."
		}
		var nets []WifiNetwork
		if out, err := runWifiCmd("netsh", "wlan", "show", "networks", "mode=bssid"); err == nil {
			nets = parseNetshNetworks(out)
		}
		return cur, nets
	case "linux":
		if out, err := runWifiCmd("nmcli", "-t", "-f", "ACTIVE,SSID,CHAN,SIGNAL,SECURITY", "dev", "wifi"); err == nil {
			return parseNmcliWifi(out)
		}
		return WifiCurrent{Source: "Linux", Limitations: "Máy Linux này không có nmcli nên chưa đọc được Wi-Fi laptop; trên laptop Windows phần mềm đọc qua netsh."}, nil
	default:
		return WifiCurrent{Source: runtime.GOOS, Limitations: "Hệ điều hành này chưa hỗ trợ đọc Wi-Fi laptop; số liệu thiết bị vẫn xem qua quét mạng + modem."}, nil
	}
}

// recommendChannel gợi ý kênh ít nhiễu: 2.4GHz xét 1/6/11 tính chồng lấn,
// 5GHz chọn kênh ít mạng nhất. Trả kênh + lý do tiếng Việt.
func recommendChannel(nets []WifiNetwork, band string) (int, string) {
	if strings.HasPrefix(band, "5") {
		count := map[int]int{}
		for _, n := range nets {
			if strings.HasPrefix(n.Band, "5") && n.Channel > 0 {
				count[n.Channel]++
			}
		}
		candidates := []int{36, 40, 44, 48, 149, 153, 157, 161}
		best, bestScore := 36, 1<<30
		for _, ch := range candidates {
			if count[ch] < bestScore {
				best, bestScore = ch, count[ch]
			}
		}
		return best, fmt.Sprintf("Băng tần 5GHz: kênh %d đang ít mạng xung quanh nhất (%d mạng). Đổi kênh trong modem tại mục Wi-Fi nâng cao nếu tín hiệu chập chờn.", best, bestScore)
	}
	score := map[int]float64{1: 0, 6: 0, 11: 0}
	for _, n := range nets {
		if n.Channel == 0 || n.Channel > 14 {
			continue
		}
		w := float64(n.SignalPct) / 100
		if w == 0 {
			w = 0.3
		}
		for ch := range score {
			d := n.Channel - ch
			if d < 0 {
				d = -d
			}
			if d < 5 {
				score[ch] += w * float64(5-d) / 5
			}
		}
	}
	best, bestScore := 1, 1e18
	for _, ch := range []int{1, 6, 11} {
		if score[ch] < bestScore {
			best, bestScore = ch, score[ch]
		}
	}
	return best, fmt.Sprintf("Băng tần 2.4GHz: kênh %d ít nhiễu nhất trong 3 kênh chuẩn 1/6/11 (điểm nhiễu %.1f). Đổi kênh trong modem nếu Wi-Fi hay rớt.", best, bestScore)
}

// tcpLatencyMs đo thời gian nối TCP tới host:port, trung bình n lần.
func tcpLatencyMs(addr string, n int) float64 {
	var total float64
	ok := 0
	for i := 0; i < n; i++ {
		start := time.Now()
		conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			continue
		}
		conn.Close()
		total += float64(time.Since(start).Microseconds()) / 1000
		ok++
	}
	if ok == 0 {
		return 0
	}
	return total / float64(ok)
}

// internetSpeedMbps tải thử 1MB từ Cloudflare speed test (chỉ khi bố mẹ bấm).
func internetSpeedMbps() (float64, float64) {
	client := &http.Client{Timeout: 15 * time.Second}
	start := time.Now()
	resp, err := client.Get("https://speed.cloudflare.com/__down?bytes=1000000")
	if err != nil {
		return 0, 0
	}
	defer resp.Body.Close()
	n, _ := io.Copy(io.Discard, io.LimitReader(resp.Body, 4*1024*1024))
	sec := time.Since(start).Seconds()
	if sec <= 0 || n == 0 {
		return 0, 0
	}
	return float64(n) * 8 / sec / 1e6, sec * 1000
}

type WifiDeviceView struct {
	Name      string   `json:"name"`
	MAC       string   `json:"mac"`
	IP        string   `json:"ip,omitempty"`
	Online    bool     `json:"online"`
	Owner     string   `json:"owner,omitempty"`
	Band      string   `json:"band,omitempty"`
	Channel   int      `json:"channel,omitempty"`
	RSSI      int      `json:"rssi,omitempty"`
	Connected string   `json:"connected,omitempty"` // nối từ lúc nào (lần cuối thấy online liên tục gần nhất)
	Source    string   `json:"source"`
	Alerts    []string `json:"alerts,omitempty"`
}

// wifiDeviceAlerts: tín hiệu yếu + rớt mạng liên tục (nhiều sự kiện
// online/offline trong 24 giờ).
func wifiDeviceAlerts(rssi int, history []NetEvent, now time.Time) []string {
	var out []string
	if rssi != 0 && rssi <= -75 {
		out = append(out, fmt.Sprintf("Tín hiệu yếu (%d dBm): đặt modem gần hơn hoặc thêm bộ phát phụ.", rssi))
	}
	flaps := 0
	for _, e := range history {
		if now.Sub(e.At) <= 24*time.Hour {
			flaps++
		}
	}
	if flaps >= 6 {
		out = append(out, fmt.Sprintf("Rớt/nối lại %d lần trong 24 giờ: kiểm tra vị trí modem, kênh nhiễu hoặc nguồn điện thiết bị.", flaps))
	}
	return out
}

// wifiDevicesView hợp nhất thiết bị quét mạng + client modem cung cấp.
func (a *App) wifiDevicesView(clients []ModemClient, now time.Time) []WifiDeviceView {
	byMAC := map[string]ModemClient{}
	for _, c := range clients {
		byMAC[c.MAC] = c
	}
	var out []WifiDeviceView
	seen := map[string]bool{}
	for _, d := range a.store.NetDevices {
		v := WifiDeviceView{Name: d.Name, MAC: d.MAC, IP: d.IP, Online: d.Online,
			Owner: d.OwnerType, Source: "quét mạng gia đình"}
		if v.Name == "" {
			v.Name = d.Hostname
		}
		if v.Name == "" {
			v.Name = d.Vendor + " " + d.KindGuess
		}
		if d.Online {
			v.Connected = "đang online, thấy gần nhất " + d.LastSeen.Format("15:04 02/01")
		} else {
			v.Connected = "offline từ " + d.LastSeen.Format("15:04 02/01")
		}
		if c, ok := byMAC[d.MAC]; ok {
			v.Band, v.Channel, v.RSSI = c.Band, c.Channel, c.RSSI
			v.Source = "quét mạng + " + c.Source
			if c.IP != "" {
				v.IP = c.IP
			}
			seen[d.MAC] = true
		}
		v.Alerts = wifiDeviceAlerts(v.RSSI, d.History, now)
		out = append(out, v)
	}
	for _, c := range clients {
		if seen[c.MAC] {
			continue
		}
		v := WifiDeviceView{Name: c.Hostname, MAC: c.MAC, IP: c.IP, Online: true,
			Band: c.Band, Channel: c.Channel, RSSI: c.RSSI, Source: c.Source,
			Connected: "modem đang thấy thiết bị này"}
		if v.Name == "" {
			v.Name = "Thiết bị modem thấy"
		}
		v.Alerts = wifiDeviceAlerts(v.RSSI, nil, now)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ---- Lịch Wi-Fi (giờ ngủ tắt, sáng mở) ----

func wifiScheduleDue(s WifiSchedule, now time.Time) (action string, due bool) {
	if !s.Enabled {
		return "", false
	}
	hm := now.Format("15:04")
	key := now.Format("2006-01-02") + " "
	if s.OffTime != "" && hm == s.OffTime && s.LastDone != key+"off" {
		return "off", true
	}
	if s.OnTime != "" && hm == s.OnTime && s.LastDone != key+"on" {
		return "on", true
	}
	return "", false
}

func (a *App) wifiScheduleLoop() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for range t.C {
		a.mu.Lock()
		action, due := wifiScheduleDue(a.store.WifiSchedule, time.Now())
		if due {
			band := a.store.WifiSchedule.Band
			if band == "" {
				band = "all"
			}
			ad, err := a.newModemAdapter()
			if err == nil {
				err = ad.control("wifi-radio", map[string][]string{
					"band": {band}, "enable": {map[bool]string{true: "1", false: "0"}[action == "on"]},
				})
			}
			result := "Tự động thành công"
			if err != nil {
				result = "Chưa tự động được (" + err.Error() + "); bố mẹ tắt/mở thủ công tại " + a.currentProfile().Menus.WifiSchedule
			}
			a.store.WifiSchedule.LastDone = time.Now().Format("2006-01-02") + " " + action
			a.modemLog("lich-wifi-"+action, a.currentProfile().Name, result)
			a.saveLocked()
		}
		a.mu.Unlock()
	}
}

// ---- API trung tâm Wi-Fi ----

func (a *App) wifiCenterAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	cur, nets := laptopWifi()
	ch24, why24 := recommendChannel(nets, "2.4GHz")
	ch5, why5 := recommendChannel(nets, "5GHz")
	a.mu.Lock()
	defer a.mu.Unlock()
	// Client modem: chỉ đọc khi đã cấu hình đủ, lỗi thì ghi giới hạn.
	var clients []ModemClient
	modemNote := ""
	if ad, err := a.newModemAdapter(); err == nil {
		if cs, err := ad.listClients(); err == nil {
			clients = cs
		} else {
			modemNote = "Modem chưa cung cấp danh sách client tự động (" + err.Error() + "); băng tần/RSSI từng thiết bị chưa có, xem thủ công tại: " + a.currentProfile().Menus.Devices
		}
	} else {
		modemNote = "Chưa đọc được client từ modem (" + err.Error() + "); trạng thái thiết bị lấy từ quét mạng gia đình, chưa có băng tần/RSSI."
	}
	hist := a.store.WifiHistory
	if len(hist) > 100 {
		hist = hist[len(hist)-100:]
	}
	writeJSON(w, map[string]any{
		"current": cur, "networks": nets,
		"recommend_24": map[string]any{"channel": ch24, "why": why24},
		"recommend_5":  map[string]any{"channel": ch5, "why": why5},
		"devices":      a.wifiDevicesView(clients, time.Now()),
		"modem_note":   modemNote,
		"history":      hist,
		"schedule":     a.store.WifiSchedule,
		"profile":      a.currentProfile().Name,
	})
}

func (a *App) wifiSpeedAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	modemIP := a.store.Modem.IP
	a.mu.Unlock()
	if base, err := modemBaseURL(modemIP); err == nil {
		modemIP = strings.TrimPrefix(strings.TrimPrefix(base, "http://"), "https://")
	}
	modemMs := tcpLatencyMs(modemIP+":80", 3)
	if modemMs == 0 {
		modemMs = tcpLatencyMs(modemIP+":443", 3)
	}
	internetMs := tcpLatencyMs("1.1.1.1:443", 3)
	down, _ := internetSpeedMbps()
	cur, _ := laptopWifi()
	entry := WifiHistoryEntry{At: time.Now(), SSID: cur.SSID, Band: cur.Band,
		Channel: cur.Channel, SignalPct: cur.SignalPct,
		ModemMs: modemMs, InternetMs: internetMs, DownMbps: down}
	a.mu.Lock()
	a.store.WifiHistory = append(a.store.WifiHistory, entry)
	if len(a.store.WifiHistory) > 500 {
		a.store.WifiHistory = a.store.WifiHistory[len(a.store.WifiHistory)-500:]
	}
	a.modemLog("do-toc-do", cur.SSID, fmt.Sprintf("modem %.0fms, internet %.0fms, tải %.1f Mbps", modemMs, internetMs, down))
	a.saveLocked()
	a.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "entry": entry,
		"message": "Đo xong: tới modem và internet như biểu đồ lịch sử. Tốc độ tải đo thử 1MB, chỉ để tham khảo."})
}

func (a *App) wifiScheduleAPI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in WifiSchedule
	readJSON(r, &in)
	for _, t := range []string{in.OffTime, in.OnTime} {
		if t != "" {
			if _, err := time.Parse("15:04", t); err != nil {
				w.WriteHeader(400)
				writeJSON(w, map[string]any{"error": "Giờ lịch Wi-Fi cần dạng HH:MM, ví dụ 22:00"})
				return
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	in.LastDone = a.store.WifiSchedule.LastDone
	a.store.WifiSchedule = in
	a.modemLog("lich-wifi-luu", a.currentProfile().Name,
		fmt.Sprintf("bật=%v tắt %s mở %s băng tần %s", in.Enabled, in.OffTime, in.OnTime, in.Band))
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true,
		"message": "Đã lưu lịch Wi-Fi. Đến giờ phần mềm gửi lệnh qua hồ sơ modem; modem chưa kiểm chứng sẽ ghi nhật ký + hướng dẫn thủ công tại: " + a.currentProfile().Menus.WifiSchedule})
}
