package main

// v0.6 giai đoạn 3: chế độ khách, kiểm soát YouTube/TikTok,
// điều khiển từ xa ngoài nhà an toàn, trợ lý Thơm AI.
//
// Giới hạn nói rõ:
// - YouTube/TikTok kiểm soát ở mức tên miền DNS + Restricted Mode +
//   giới hạn app qua agent Android. DNS không thấy đường dẫn nên
//   không chặn riêng /shorts mà vẫn mở youtube.com được; muốn hết
//   Shorts thì chặn cả YouTube hoặc dùng YouTube Kids/giám sát.
//   Danh sách kênh được duyệt không lọc được ở DNS (kênh nằm trong
//   cùng tên miền youtube.com) — lưu để bố mẹ quản lý + hướng dẫn
//   dùng YouTube Kids/Supervised; tên miền riêng được duyệt thì
//   cho qua như danh sách trắng theo bé.
// - Điều khiển từ xa khuyên dùng Tailscale (mạng riêng ảo), không
//   mở cổng modem trực tiếp ra internet. Phần mềm không tự đăng ký
//   tài khoản/dịch vụ cho Phùng.
// - Trợ lý AI mặc định trả lời offline trên dữ liệu local. Gemini là
//   tuỳ chọn bố mẹ tự bật + tự nhập API key; chỉ khi bấm hỏi mới gửi
//   câu hỏi + tóm tắt số liệu, không gửi dữ liệu trẻ em khi chưa bật.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	qrcode "quangdev-kids/internal/qrcode"
)

// ---------- Chế độ khách ----------

type GuestProfile struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Note         string          `json:"note"`
	MACs         []string        `json:"macs"`
	IPs          []string        `json:"ips"`
	NetDeviceIDs []string        `json:"net_device_ids"`
	StartAt      time.Time       `json:"start_at"`
	ExpiresAt    time.Time       `json:"expires_at"`   // tự hết hạn
	WindowStart  string          `json:"window_start"` // khung giờ dùng mỗi ngày, rỗng = cả ngày
	WindowEnd    string          `json:"window_end"`
	FilterCats   map[string]bool `json:"filter_cats,omitempty"`
	Expired      bool            `json:"expired"`
	CutDone      bool            `json:"cut_done"`
}

type GuestLog struct {
	At        time.Time `json:"at"`
	GuestID   string    `json:"guest_id"`
	GuestName string    `json:"guest_name"`
	Action    string    `json:"action"` // tao | sua | het-han | cat-mang | mo-mang | xoa | gia-han
	Detail    string    `json:"detail"`
}

type GuestWifi struct {
	SSID     string `json:"ssid"`
	Security string `json:"security"` // WPA | WEP | nopass
	PassEnc  string `json:"pass_enc"` // mã hoá AES-GCM, chỉ giải khi bố mẹ mở QR
}

func guestDefaultCats() map[string]bool {
	return map[string]bool{
		"nguoi-lon": true, "co-bac": true, "lua-dao-ma-doc": true,
		"mang-xa-hoi": false, "video-giai-tri": false, "game": false,
		"youtube": false, "tiktok": false,
	}
}

// guestActiveAt: khách còn được dùng mạng tại thời điểm now không.
func guestActiveAt(g *GuestProfile, now time.Time) (bool, string) {
	if !g.ExpiresAt.IsZero() && !now.Before(g.ExpiresAt) {
		return false, "đã hết hạn lúc " + g.ExpiresAt.Format("15:04 02/01/2006")
	}
	if !g.StartAt.IsZero() && now.Before(g.StartAt) {
		return false, "chưa tới giờ bắt đầu " + g.StartAt.Format("15:04 02/01/2006")
	}
	if g.WindowStart != "" && g.WindowEnd != "" {
		s, ok1 := parseHM(g.WindowStart)
		e, ok2 := parseHM(g.WindowEnd)
		if ok1 && ok2 {
			cur := now.Hour()*60 + now.Minute()
			if cur < s || cur >= e {
				return false, "ngoài khung giờ khách (" + g.WindowStart + "–" + g.WindowEnd + ")"
			}
		}
	}
	return true, ""
}

func (a *App) guestByIP(ip string) *GuestProfile {
	for i := range a.store.Guests {
		g := &a.store.Guests[i]
		for _, x := range g.IPs {
			if x == ip {
				return g
			}
		}
		if nd := a.netDeviceByIP(ip); nd != nil {
			for _, id := range g.NetDeviceIDs {
				if id == nd.ID {
					return g
				}
			}
			for _, mac := range g.MACs {
				if mac != "" && strings.EqualFold(mac, nd.MAC) {
					return g
				}
			}
		}
	}
	return nil
}

func (a *App) guestLog(g *GuestProfile, action, detail string) {
	a.store.GuestLogs = append(a.store.GuestLogs, GuestLog{
		At: time.Now(), GuestID: g.ID, GuestName: g.Name, Action: action, Detail: detail,
	})
	if len(a.store.GuestLogs) > 500 {
		a.store.GuestLogs = a.store.GuestLogs[len(a.store.GuestLogs)-500:]
	}
}

// decideGuest: quyết định DNS cho thiết bị khách.
func (a *App) decideGuest(domain string, g *GuestProfile, now time.Time) FilterDecision {
	d := FilterDecision{Domain: domain}
	if ok, why := guestActiveAt(g, now); !ok {
		d.Blocked = true
		d.Category = "Khách hết hạn"
		d.Reason = "Chế độ khách của " + g.Name + " " + why
		return d
	}
	if rule, ok := matchAny(domain, a.store.Filter.Whitelist); ok {
		d.Whitelisted = true
		d.Rule = rule
		d.Category = "Danh sách trắng"
		d.Reason = "Trang nằm trong danh sách trắng của bố mẹ"
		return d
	}
	if rule, ok := matchAny(domain, a.store.Filter.CustomBlock); ok {
		d.Blocked = true
		d.Rule = rule
		d.Category = "Danh sách cấm riêng"
		d.Reason = "Bố mẹ đã cấm riêng trang này"
		return d
	}
	cats := g.FilterCats
	if cats == nil {
		cats = guestDefaultCats()
	}
	for _, cat := range filterCategories {
		if !cats[cat.ID] {
			continue
		}
		if rule, ok := matchAny(domain, cat.Domains); ok {
			d.Blocked = true
			d.Rule = rule
			d.Category = cat.Label
			d.Reason = "Nhóm " + cat.Label + " đang bật chặn cho khách"
			return d
		}
	}
	if a.store.Filter.SafeSearch {
		if target, ok := safeSearchTarget(domain); ok {
			d.SafeSearch = target
			d.Category = "SafeSearch"
			d.Reason = "Tìm kiếm an toàn bắt buộc, chuyển sang " + target
			return d
		}
	}
	d.Category = "Cho qua"
	d.Reason = "Khách còn hạn, không thuộc nhóm bị chặn"
	return d
}

// enforceGuests: khách vừa hết hạn thì cắt mạng MAC + nhật ký + thông báo.
// Gọi định kỳ ngoài khoá chính khi thao tác modem (chậm) — ở đây giữ
// đơn giản: thu thập việc cần cắt dưới khoá, cắt ngoài khoá.
func (a *App) enforceGuests(now time.Time) {
	type cutJob struct {
		guest *GuestProfile
		mac   string
	}
	a.mu.Lock()
	var jobs []cutJob
	changed := false
	for i := range a.store.Guests {
		g := &a.store.Guests[i]
		active, why := guestActiveAt(g, now)
		if !active && !g.Expired {
			g.Expired = true
			changed = true
			a.guestLog(g, "het-han", "Tự hết hạn: "+why)
			a.notifyEvent("khach-het-han", "👋 Khách hết hạn dùng mạng",
				g.Name+" "+why+", phần mềm tự cắt mạng thiết bị khách")
		}
		if active && g.Expired {
			g.Expired = false
			g.CutDone = false
			changed = true
			a.guestLog(g, "gia-han", "Khách được dùng lại (gia hạn/đổi khung giờ)")
		}
		if g.Expired && !g.CutDone {
			for _, mac := range g.MACs {
				if mac != "" {
					jobs = append(jobs, cutJob{g, mac})
				}
			}
			g.CutDone = true
			changed = true
		}
	}
	if changed {
		a.saveLocked()
	}
	a.mu.Unlock()
	for _, j := range jobs {
		a.mu.Lock()
		dev := &Device{Name: "Khách " + j.guest.Name, MAC: j.mac}
		res := a.cutDeviceNet(dev, true)
		a.guestLog(j.guest, "cat-mang", j.mac+": "+res.Message)
		a.saveLocked()
		a.mu.Unlock()
	}
}

func (a *App) guestLoop() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		a.enforceGuests(time.Now())
	}
}

func (a *App) saveGuest(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID           string
		Name         string
		Note         string
		MACs         []string
		IPs          []string
		NetDeviceIDs []string
		Hours        float64 // số giờ được dùng kể từ bây giờ (khi tạo/gia hạn)
		ExpiresAt    string  // RFC3339, ưu tiên hơn Hours
		WindowStart  string
		WindowEnd    string
		FilterCats   map[string]bool
	}
	if err := readJSON(r, &in); err != nil || strings.TrimSpace(in.Name) == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu tên khách"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	// Gán thiết bị từ quét mạng: lấy MAC/IP, đánh dấu chủ là khách.
	macs := []string{}
	for _, m := range in.MACs {
		if nm, err := normalizeMAC(m); err == nil && nm != "" {
			macs = append(macs, nm)
		}
	}
	ips := append([]string{}, in.IPs...)
	for _, id := range in.NetDeviceIDs {
		if nd := a.netDeviceByID(id); nd != nil {
			if nd.MAC != "" {
				macs = append(macs, nd.MAC)
			}
			if nd.IP != "" {
				ips = append(ips, nd.IP)
			}
			nd.OwnerType = "khach"
			nd.Saved = true
			if nd.Name == "" {
				nd.Name = "Khách " + in.Name
			}
		}
	}
	var g *GuestProfile
	if in.ID != "" {
		for i := range a.store.Guests {
			if a.store.Guests[i].ID == in.ID {
				g = &a.store.Guests[i]
			}
		}
	}
	if g == nil {
		a.store.Guests = append(a.store.Guests, GuestProfile{ID: randID("guest-"), StartAt: now})
		g = &a.store.Guests[len(a.store.Guests)-1]
	}
	g.Name = strings.TrimSpace(in.Name)
	g.Note = in.Note
	g.MACs = macs
	g.IPs = ips
	g.NetDeviceIDs = in.NetDeviceIDs
	g.WindowStart = in.WindowStart
	g.WindowEnd = in.WindowEnd
	if in.FilterCats != nil {
		g.FilterCats = in.FilterCats
	}
	if g.FilterCats == nil {
		g.FilterCats = guestDefaultCats()
	}
	if in.ExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, in.ExpiresAt); err == nil {
			g.ExpiresAt = t
		}
	} else if in.Hours > 0 {
		g.ExpiresAt = now.Add(time.Duration(in.Hours * float64(time.Hour)))
	} else if g.ExpiresAt.IsZero() {
		g.ExpiresAt = now.Add(4 * time.Hour) // mặc định 4 giờ
	}
	if active, _ := guestActiveAt(g, now); active {
		g.Expired = false
		g.CutDone = false
	}
	a.guestLog(g, "sua", fmt.Sprintf("Lưu khách, hết hạn %s, %d thiết bị", g.ExpiresAt.Format("15:04 02/01/2006"), len(g.MACs)))
	a.audit(r, "khach", "Lưu hồ sơ khách "+g.Name)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "guest": g})
}

func (a *App) deleteGuest(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.store.Guests {
		if a.store.Guests[i].ID == in.ID {
			g := a.store.Guests[i]
			a.guestLog(&g, "xoa", "Bố mẹ xoá hồ sơ khách")
			a.store.Guests = append(a.store.Guests[:i], a.store.Guests[i+1:]...)
			break
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func wifiQRString(ssid, pass, security string) string {
	esc := func(s string) string {
		r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, ":", `\:`, `"`, `\"`)
		return r.Replace(s)
	}
	if security == "" {
		security = "WPA"
	}
	if security == "nopass" {
		return "WIFI:T:nopass;S:" + esc(ssid) + ";;"
	}
	return "WIFI:T:" + security + ";S:" + esc(ssid) + ";P:" + esc(pass) + ";;"
}

func (a *App) saveGuestWifi(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ SSID, Password, Security string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.store.GuestWifi.SSID = strings.TrimSpace(in.SSID)
	a.store.GuestWifi.Security = in.Security
	if in.Password != "" {
		enc, err := a.encryptModemPassword(in.Password) // dùng chung khoá local AES-GCM
		if err != nil {
			w.WriteHeader(500)
			writeJSON(w, map[string]any{"error": "Không mã hoá được mật khẩu Wi-Fi khách"})
			return
		}
		a.store.GuestWifi.PassEnc = enc
	}
	a.audit(r, "khach-wifi", "Cập nhật Wi-Fi khách "+a.store.GuestWifi.SSID)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// guestWifiQR: chỉ trả QR khi bố mẹ đã đăng nhập bấm mở.
func (a *App) guestWifiQR(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	gw := a.store.GuestWifi
	a.mu.Unlock()
	if gw.SSID == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Chưa nhập SSID Wi-Fi khách"})
		return
	}
	pass, _ := a.decryptModemPassword(gw.PassEnc)
	png, err := qrcode.Encode(wifiQRString(gw.SSID, pass, gw.Security), qrcode.Medium, 320)
	if err != nil {
		w.WriteHeader(500)
		writeJSON(w, map[string]any{"error": "Không tạo được mã QR"})
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

func recentGuestLogs(logs []GuestLog) []GuestLog {
	if len(logs) > 50 {
		logs = logs[len(logs)-50:]
	}
	out := append([]GuestLog{}, logs...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

func guestsView(gs []GuestProfile, now time.Time) []map[string]any {
	out := []map[string]any{}
	for i := range gs {
		g := &gs[i]
		active, why := guestActiveAt(g, now)
		out = append(out, map[string]any{
			"id": g.ID, "name": g.Name, "note": g.Note, "macs": g.MACs, "ips": g.IPs,
			"net_device_ids": g.NetDeviceIDs, "expires_at": g.ExpiresAt,
			"window_start": g.WindowStart, "window_end": g.WindowEnd,
			"filter_cats": g.FilterCats, "active": active, "why": why,
		})
	}
	return out
}

// ---------- Kiểm soát YouTube / TikTok ----------

type VideoRule struct {
	KidID            string   `json:"kid_id"`
	YouTubeMode      string   `json:"youtube_mode"` // mac-dinh | han-che | tre-em | chan
	BlockTikTok      bool     `json:"block_tiktok"`
	BlockShorts      bool     `json:"block_shorts"` // xem giới hạn DNS trong hướng dẫn
	VideoLimitMin    int      `json:"video_limit_min"`
	ApprovedChannels []string `json:"approved_channels"` // tên/link kênh bố mẹ duyệt (quản lý + hướng dẫn)
	ApprovedDomains  []string `json:"approved_domains"`  // tên miền riêng được duyệt, cho qua như danh sách trắng theo bé
}

func (a *App) videoRuleFor(kidID string) *VideoRule {
	for i := range a.store.VideoRules {
		if a.store.VideoRules[i].KidID == kidID {
			return &a.store.VideoRules[i]
		}
	}
	return nil
}

var youtubeDomains = []string{"youtube.com", "youtu.be", "youtube-nocookie.com", "youtubei.googleapis.com", "youtube.googleapis.com"}
var tiktokDomains = []string{"tiktok.com", "tiktokv.com", "tiktokcdn.com", "musical.ly"}

// videoUsedMinToday: phút xem video hôm nay theo agent Android báo về
// (ứng dụng YouTube/TikTok). Không có agent thì bằng 0 — ghi rõ ước lượng.
func (a *App) videoUsedMinToday(kidID string, now time.Time) int {
	day := now.Format("2006-01-02")
	sec := 0
	for _, u := range a.store.AppUsage {
		if u.KidID != kidID || u.Day != day {
			continue
		}
		s := strings.ToLower(u.Package + " " + u.Name)
		if strings.Contains(s, "youtube") || strings.Contains(s, "tiktok") || strings.Contains(s, "musical") {
			sec += u.Sec
		}
	}
	return sec / 60
}

// decideVideo: lớp kiểm soát YouTube/TikTok theo bé, xét trước nhóm chung.
// Trả về (quyết định, true) nếu lớp này quyết định xong.
func (a *App) decideVideo(domain string, kid *Kid, now time.Time) (FilterDecision, bool) {
	if kid == nil {
		return FilterDecision{}, false
	}
	rule := a.videoRuleFor(kid.ID)
	if rule == nil {
		return FilterDecision{}, false
	}
	d := FilterDecision{Domain: domain}
	if r, ok := matchAny(domain, rule.ApprovedDomains); ok {
		d.Whitelisted = true
		d.Rule = r
		d.Category = "Trang bố mẹ duyệt cho bé"
		d.Reason = "Tên miền nằm trong danh sách bố mẹ duyệt riêng cho " + kid.Name
		return d, true
	}
	isYT := false
	if _, ok := matchAny(domain, youtubeDomains); ok {
		isYT = true
	}
	isTT := false
	if _, ok := matchAny(domain, tiktokDomains); ok {
		isTT = true
	}
	if !isYT && !isTT {
		return FilterDecision{}, false
	}
	// Giới hạn phút video/ngày (theo agent báo về).
	if rule.VideoLimitMin > 0 && a.videoUsedMinToday(kid.ID, now) >= rule.VideoLimitMin {
		d.Blocked = true
		d.Category = "Hết giờ xem video"
		d.Reason = fmt.Sprintf("%s đã xem video %d/%d phút hôm nay (agent Android báo về)", kid.Name, a.videoUsedMinToday(kid.ID, now), rule.VideoLimitMin)
		return d, true
	}
	if isTT && rule.BlockTikTok {
		d.Blocked = true
		d.Category = "TikTok"
		d.Reason = "Bố mẹ chặn TikTok cho " + kid.Name
		return d, true
	}
	if isYT {
		switch rule.YouTubeMode {
		case "chan":
			d.Blocked = true
			d.Category = "YouTube"
			d.Reason = "Bố mẹ chặn YouTube cho " + kid.Name + " (chặn cả Shorts vì Shorts nằm trong youtube.com)"
			return d, true
		case "tre-em":
			// DNS không chuyển youtube.com sang YouTube Kids được
			// (chứng chỉ TLS không khớp). Cách khả thi: ép Restricted
			// Mode mạnh nhất + cho qua youtubekids.com, hướng dẫn cài
			// app YouTube Kids / tài khoản giám sát.
			if domainMatches(domain, "youtubekids.com") {
				d.Category = "YouTube Kids"
				d.Reason = "Chế độ trẻ em: cho qua YouTube Kids"
				return d, true
			}
			d.SafeSearch = "restrict.youtube.com"
			d.Category = "YouTube trẻ em (Restricted Mode)"
			d.Reason = "Ép chế độ hạn chế mạnh nhất của YouTube; nên cài thêm app YouTube Kids cho bé"
			return d, true
		case "han-che":
			d.SafeSearch = "restrict.youtube.com"
			d.Category = "YouTube Restricted Mode"
			d.Reason = "YouTube chế độ hạn chế cho " + kid.Name
			return d, true
		}
		if rule.BlockShorts {
			// Không chặn riêng /shorts ở DNS được; ép Restricted Mode
			// (Shorts bị hạn chế mạnh) và ghi rõ trong giao diện.
			d.SafeSearch = "restrict.youtube.com"
			d.Category = "Chặn Shorts (Restricted Mode)"
			d.Reason = "DNS không chặn riêng đường dẫn /shorts được nên ép Restricted Mode; muốn hết hẳn Shorts hãy chọn chặn YouTube hoặc YouTube Kids"
			return d, true
		}
	}
	return FilterDecision{}, false
}

func (a *App) saveVideoRule(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in VideoRule
	if err := readJSON(r, &in); err != nil || in.KidID == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu bé"})
		return
	}
	if in.YouTubeMode == "" {
		in.YouTubeMode = "mac-dinh"
	}
	domains := []string{}
	for _, d := range in.ApprovedDomains {
		if nd, err := normalizeDomain(d); err == nil {
			domains = append(domains, nd)
		}
	}
	in.ApprovedDomains = domains
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.kidByID(in.KidID) == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Không tìm thấy bé"})
		return
	}
	found := false
	for i := range a.store.VideoRules {
		if a.store.VideoRules[i].KidID == in.KidID {
			a.store.VideoRules[i] = in
			found = true
		}
	}
	if !found {
		a.store.VideoRules = append(a.store.VideoRules, in)
	}
	a.audit(r, "video", "Lưu kiểm soát YouTube/TikTok cho "+a.kidName(in.KidID))
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- Điều khiển từ xa + đăng nhập an toàn ----------

type RemoteConfig struct {
	Method     string    `json:"method"` // tailscale | cloudflare-tunnel | wireguard | chua
	Hostname   string    `json:"hostname"`
	Note       string    `json:"note"`
	LastCheck  time.Time `json:"last_check"`
	LastResult string    `json:"last_result"`
}

type LoginLog struct {
	At       time.Time `json:"at"`
	Username string    `json:"username"`
	IP       string    `json:"ip"`
	OK       bool      `json:"ok"`
	Remote   bool      `json:"remote"`
	Detail   string    `json:"detail"`
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return host
}

func isTailscaleIP(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

// isRemoteRequest: truy cập từ ngoài mạng nhà (IP công cộng hoặc qua
// tunnel có X-Forwarded-For). Tailscale coi như mạng riêng tin cậy.
func isRemoteRequest(r *http.Request) bool {
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Cf-Connecting-Ip") != "" {
		return true
	}
	ip := net.ParseIP(clientIP(r))
	if ip == nil || ip.IsLoopback() || isTailscaleIP(ip) {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 2 {
		return false // TEST-NET-1, không bao giờ là khách thật
	}
	return !isPrivateIPv4(ip)
}

const (
	maxLoginFails = 5
	loginLockFor  = 15 * time.Minute
)

// loginLockRemaining: còn bị khoá đăng nhập bao lâu (0 = không khoá).
// Gọi khi đang giữ a.mu.
func (a *App) loginLockRemaining(key string, now time.Time) time.Duration {
	if a.loginLocked == nil {
		a.loginLocked = map[string]time.Time{}
	}
	if until, ok := a.loginLocked[key]; ok && now.Before(until) {
		return time.Until(until)
	}
	return 0
}

func (a *App) recordLoginFail(key string, now time.Time) {
	if a.loginFails == nil {
		a.loginFails = map[string][]time.Time{}
	}
	if a.loginLocked == nil {
		a.loginLocked = map[string]time.Time{}
	}
	fails := []time.Time{}
	for _, t := range a.loginFails[key] {
		if now.Sub(t) < loginLockFor {
			fails = append(fails, t)
		}
	}
	fails = append(fails, now)
	a.loginFails[key] = fails
	if len(fails) >= maxLoginFails {
		a.loginLocked[key] = now.Add(loginLockFor)
		a.loginFails[key] = nil
	}
}

func (a *App) logLogin(username, ip string, ok, remote bool, detail string) {
	a.store.LoginLogs = append(a.store.LoginLogs, LoginLog{
		At: time.Now(), Username: username, IP: ip, OK: ok, Remote: remote, Detail: detail,
	})
	if len(a.store.LoginLogs) > 500 {
		a.store.LoginLogs = a.store.LoginLogs[len(a.store.LoginLogs)-500:]
	}
}

// strongPassword: mật khẩu mạnh cho điều khiển từ xa.
func strongPassword(pw string) bool {
	if len(pw) < 10 {
		return false
	}
	var letter, digit bool
	for _, c := range pw {
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			letter = true
		case c >= '0' && c <= '9':
			digit = true
		}
	}
	return letter && digit
}

func tailscaleIPs() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && isTailscaleIP(ipnet.IP) {
			out = append(out, ipnet.IP.String())
		}
	}
	sort.Strings(out)
	return out
}

func (a *App) remoteStatus() map[string]any {
	ts := tailscaleIPs()
	return map[string]any{
		"config":           a.store.Remote,
		"tailscale_ips":    ts,
		"tailscale_ready":  len(ts) > 0,
		"lan_ips":          lanIPs(),
		"default_password": a.store.AdminHash == hashSecret(defaultAdminPassword),
		"login_logs":       recentLoginLogs(a.store.LoginLogs),
		"warning":          "Không mở cổng (port forwarding) trên modem Viettel trỏ thẳng vào phần mềm. Khuyên dùng Tailscale: cài trên laptop + điện thoại bố mẹ, đăng nhập cùng tài khoản, mở địa chỉ 100.x của laptop. Cloudflare Tunnel/WireGuard cũng được nếu bố mẹ tự cấu hình; phần mềm không tự đăng ký tài khoản/dịch vụ.",
	}
}

func recentLoginLogs(logs []LoginLog) []LoginLog {
	if len(logs) > 50 {
		logs = logs[len(logs)-50:]
	}
	out := append([]LoginLog{}, logs...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

func (a *App) saveRemote(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in RemoteConfig
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	in.LastCheck = a.store.Remote.LastCheck
	in.LastResult = a.store.Remote.LastResult
	a.store.Remote = in
	a.audit(r, "tu-xa", "Lưu cấu hình điều khiển từ xa: "+in.Method+" "+in.Hostname)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "remote": a.remoteStatus()})
}

func (a *App) checkRemote(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	cfg := a.store.Remote
	a.mu.Unlock()
	result := ""
	ts := tailscaleIPs()
	switch {
	case len(ts) > 0:
		result = "Tailscale đang chạy trên laptop, địa chỉ riêng " + strings.Join(ts, ", ") + ". Điện thoại bố mẹ cài Tailscale cùng tài khoản rồi mở http://" + ts[0] + ":8795/ là điều khiển được từ xa."
	case cfg.Hostname != "":
		// Kiểm tra tên miền tunnel có trả lời /api/health không.
		url := "https://" + strings.TrimPrefix(strings.TrimPrefix(cfg.Hostname, "https://"), "http://") + "/api/health"
		client := &http.Client{Timeout: 8 * time.Second}
		resp, err := client.Get(url)
		if err != nil {
			result = "Chưa kết nối được " + url + " (" + err.Error() + "). Kiểm tra cloudflared/WireGuard đang chạy và tên miền đúng."
		} else {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			if resp.StatusCode == 200 && strings.Contains(string(body), "QuangDev Kids") {
				result = "Đường truy cập từ xa " + cfg.Hostname + " đang hoạt động, phần mềm trả lời đúng."
			} else {
				result = fmt.Sprintf("Tên miền có trả lời (HTTP %d) nhưng chưa chắc là QuangDev Kids, kiểm tra lại cấu hình tunnel.", resp.StatusCode)
			}
		}
	default:
		result = "Chưa thấy Tailscale trên laptop và chưa điền tên miền tunnel. Khuyên dùng Tailscale: cài trên laptop + điện thoại bố mẹ (tailscale.com), đăng nhập cùng tài khoản, rồi bấm kiểm tra lại."
	}
	a.mu.Lock()
	a.store.Remote.LastCheck = time.Now()
	a.store.Remote.LastResult = result
	a.saveLocked()
	status := a.remoteStatus()
	a.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "result": result, "remote": status})
}

// ---------- Trợ lý Thơm AI ----------

type AIConfig struct {
	Enabled      bool   `json:"enabled"` // bật Gemini (mặc định tắt)
	Model        string `json:"model"`
	GeminiKeyEnc string `json:"gemini_key_enc"`
}

// aiSummary: tóm tắt số liệu local để trợ lý offline trả lời và
// (chỉ khi bố mẹ bật + bấm hỏi) gửi kèm câu hỏi lên Gemini.
func (a *App) aiSummary(now time.Time) string {
	rep := a.weekReportFull(now)
	var b strings.Builder
	fmt.Fprintf(&b, "Dữ liệu QuangDev Kids tuần %s đến %s:\n", rep.From, rep.To)
	for _, k := range rep.Kids {
		fmt.Fprintf(&b, "- Bé %s (%d tuổi): chơi %d phút/tuần, tuần trước %d phút, vi phạm %d, chặn trang %d lượt, điểm %d.\n",
			k.Name, k.Age, k.TotalMin, k.PrevTotalMin, k.Violations, k.Blocked, k.Points)
		if len(k.Categories) > 0 {
			cats := []string{}
			for c, n := range k.Categories {
				cats = append(cats, fmt.Sprintf("%s=%d", c, n))
			}
			sort.Strings(cats)
			fmt.Fprintf(&b, "  Nhóm nội dung (lượt DNS): %s\n", strings.Join(cats, ", "))
		}
		for _, s := range k.Suggestions {
			fmt.Fprintf(&b, "  Gợi ý: %s\n", s)
		}
	}
	unknown := 0
	for _, nd := range a.store.NetDevices {
		if !nd.Saved && !nd.Trusted {
			unknown++
		}
	}
	fmt.Fprintf(&b, "- Thiết bị trong mạng nhà: %d, chưa lưu/chưa tin cậy: %d.\n", len(a.store.NetDevices), unknown)
	fmt.Fprintf(&b, "- Khách đang quản lý: %d hồ sơ. Nhật ký chặn trang: %d dòng.\n", len(a.store.Guests), len(a.store.BlockLog))
	return b.String()
}

// aiAnswerOffline: trả lời bằng phân tích dữ liệu thật, không cần mạng.
func (a *App) aiAnswerOffline(question string, now time.Time) string {
	q := strings.ToLower(question)
	rep := a.weekReportFull(now)
	var b strings.Builder
	switch {
	case strings.Contains(q, "thiết bị lạ") || strings.Contains(q, "thiet bi la") || strings.Contains(q, "lạ"):
		n := 0
		for _, nd := range a.store.NetDevices {
			if !nd.Saved && !nd.Trusted {
				n++
				name := nd.Name
				if name == "" {
					name = nd.Hostname
				}
				fmt.Fprintf(&b, "• %s — IP %s, MAC %s, hãng %s, %s.\n", name, nd.IP, nd.MAC, nd.Vendor,
					map[bool]string{true: "đang online", false: "đang offline"}[nd.Online])
			}
		}
		if n == 0 {
			b.WriteString("Không có thiết bị lạ nào chưa lưu trong mạng nhà. Mọi thiết bị quét thấy đều đã được bố mẹ lưu/tin cậy.\n")
		} else {
			fmt.Fprintf(&b, "Có %d thiết bị chưa lưu. Bố mẹ vào mục Quét mạng để đặt tên/gán chủ hoặc chặn nếu không nhận ra.\n", n)
		}
	case strings.Contains(q, "lịch") || strings.Contains(q, "gợi ý") || strings.Contains(q, "tuổi"):
		if len(rep.Kids) == 0 {
			b.WriteString("Chưa có hồ sơ bé nào. Thêm bé kèm tuổi, mình gợi ý lịch theo mốc thời gian màn hình tham khảo.\n")
		}
		for _, k := range rep.Kids {
			rec := recommendedDailyMin(k.Age)
			fmt.Fprintf(&b, "Bé %s (%d tuổi): mốc tham khảo %d phút giải trí/ngày, thực tế tuần này trung bình %d phút/ngày.\n",
				k.Name, k.Age, rec, k.TotalMin/7)
			for _, s := range k.Suggestions {
				b.WriteString("• " + s + "\n")
			}
		}
	case strings.Contains(q, "khách"):
		if len(a.store.Guests) == 0 {
			b.WriteString("Chưa có hồ sơ khách nào. Tạo ở mục Chế độ khách, gán thiết bị từ quét mạng và đặt giờ hết hạn.\n")
		}
		for i := range a.store.Guests {
			g := &a.store.Guests[i]
			active, why := guestActiveAt(g, now)
			fmt.Fprintf(&b, "• Khách %s: %s, hết hạn %s.\n", g.Name,
				map[bool]string{true: "đang được dùng mạng", false: why}[active],
				g.ExpiresAt.Format("15:04 02/01/2006"))
		}
	default: // xem gì nhiều nhất / tổng quan tuần
		if len(rep.Kids) == 0 {
			b.WriteString("Chưa có dữ liệu bé. Thêm hồ sơ bé và thiết bị, để phần mềm chạy vài ngày rồi hỏi lại nhé.\n")
		}
		for _, k := range rep.Kids {
			fmt.Fprintf(&b, "Bé %s tuần này chơi %d phút (tuần trước %d), vi phạm %d lần, bị chặn trang %d lượt.\n",
				k.Name, k.TotalMin, k.PrevTotalMin, k.Violations, k.Blocked)
			topCat, topN := "", 0
			for c, n := range k.Categories {
				if n > topN {
					topCat, topN = c, n
				}
			}
			if topCat != "" {
				fmt.Fprintf(&b, "Nhóm nội dung dùng nhiều nhất: %s (%d lượt truy vấn DNS).\n", topCat, topN)
			}
			// Ứng dụng dùng nhiều nhất hôm nay theo agent.
			if rule := a.videoRuleFor(k.KidID); rule != nil && rule.VideoLimitMin > 0 {
				fmt.Fprintf(&b, "Video hôm nay: %d/%d phút (agent báo về).\n", a.videoUsedMinToday(k.KidID, now), rule.VideoLimitMin)
			}
		}
	}
	b.WriteString("\n(Trả lời offline từ dữ liệu trên laptop, không gửi đi đâu.)")
	return b.String()
}

func (a *App) callGemini(key, model, prompt string) (string, error) {
	if a.geminiFn != nil {
		return a.geminiFn(key, model, prompt)
	}
	if model == "" {
		model = "gemini-2.5-flash"
	}
	payload, _ := json.Marshal(map[string]any{
		"contents": []map[string]any{{"parts": []map[string]any{{"text": prompt}}}},
	})
	url := "https://generativelanguage.googleapis.com/v1beta/models/" + model + ":generateContent"
	req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("không gọi được Gemini: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("Gemini trả HTTP %d, kiểm tra API key/model", resp.StatusCode)
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct{ Text string }
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil || len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("Gemini không trả nội dung")
	}
	return out.Candidates[0].Content.Parts[0].Text, nil
}

func (a *App) saveAI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Enabled bool
		Model   string
		APIKey  string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.store.AI.Enabled = in.Enabled
	if in.Model != "" {
		a.store.AI.Model = in.Model
	}
	if in.APIKey != "" {
		enc, err := a.encryptModemPassword(in.APIKey)
		if err != nil {
			w.WriteHeader(500)
			writeJSON(w, map[string]any{"error": "Không mã hoá được API key"})
			return
		}
		a.store.AI.GeminiKeyEnc = enc
	}
	a.audit(r, "tro-ly-ai", fmt.Sprintf("Cấu hình trợ lý AI: Gemini %v", in.Enabled))
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) askAI(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Question  string
		UseGemini bool
	}
	readJSON(r, &in)
	if strings.TrimSpace(in.Question) == "" {
		in.Question = "Tuần này bé xem gì nhiều nhất?"
	}
	a.mu.Lock()
	now := time.Now()
	offline := a.aiAnswerOffline(in.Question, now)
	summary := a.aiSummary(now)
	cfg := a.store.AI
	a.mu.Unlock()
	if !in.UseGemini {
		writeJSON(w, map[string]any{"answer": offline, "source": "offline"})
		return
	}
	if !cfg.Enabled || cfg.GeminiKeyEnc == "" {
		writeJSON(w, map[string]any{
			"answer": offline + "\n\nGemini chưa bật/chưa có API key nên mình trả lời offline. Bố mẹ bật Gemini và nhập API key của mình trong mục Trợ lý Thơm AI nếu muốn.",
			"source": "offline",
		})
		return
	}
	key, err := a.decryptModemPassword(cfg.GeminiKeyEnc)
	if err != nil || key == "" {
		w.WriteHeader(500)
		writeJSON(w, map[string]any{"error": "Không đọc được API key đã lưu"})
		return
	}
	prompt := "Bạn là Thơm AI, trợ lý quản lý con cái xem TV/điện thoại. Trả lời ngắn gọn tiếng Việt, dựa trên số liệu sau, không bịa thêm:\n" +
		summary + "\nCâu hỏi của bố mẹ: " + in.Question
	answer, err := a.callGemini(key, cfg.Model, prompt)
	if err != nil {
		writeJSON(w, map[string]any{"answer": offline + "\n\n(Gemini lỗi: " + err.Error() + " — đã trả lời offline thay thế.)", "source": "offline"})
		return
	}
	writeJSON(w, map[string]any{"answer": answer, "source": "gemini",
		"note": "Đã gửi câu hỏi + tóm tắt số liệu lên Gemini theo yêu cầu của bố mẹ."})
}
