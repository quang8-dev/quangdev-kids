package main

// Chặn trang nhạy cảm (v0.2): máy chủ DNS lọc tích hợp.
//
// Thiết bị của bé đặt DNS trỏ về IP laptop chạy QuangDev Kids. Truy vấn
// hợp lệ được chuyển tiếp lên DNS thượng nguồn an toàn Cloudflare for
// Families (1.1.1.3 / 1.0.0.3 — chặn sẵn nội dung người lớn + mã độc),
// đó là lớp chặn chính. Danh sách tên miền tích hợp theo nhóm, danh sách
// cấm riêng và SafeSearch là lớp bổ sung chạy ngay trên laptop.
// Danh sách trắng của bố mẹ có ưu tiên cao nhất, không bao giờ bị chặn.
//
// Nhật ký chỉ lưu trên máy này: mặc định chỉ ghi tên miền bị chặn,
// không ghi lịch sử truy cập hợp lệ (bố mẹ bật thêm nếu muốn).

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// --- Nhóm nội dung ---

type FilterCategory struct {
	ID      string
	Label   string
	Desc    string
	Domains []string
}

var filterCategories = []FilterCategory{
	{ID: "nguoi-lon", Label: "Trang người lớn", Desc: "Nội dung 18+, khiêu dâm", Domains: []string{
		"pornhub.com", "xvideos.com", "xnxx.com", "xhamster.com", "redtube.com",
		"youporn.com", "onlyfans.com", "chaturbate.com", "livejasmin.com",
		"spankbang.com", "tnaflix.com", "beeg.com", "motherless.com",
		"fuq.com", "tube8.com", "sex.com", "adultfriendfinder.com",
		"stripchat.com", "bongacams.com", "cam4.com", "myfreecams.com",
		"nhentai.net", "hanime.tv", "javhd.com", "javlibrary.com",
	}},
	{ID: "co-bac", Label: "Cờ bạc, cá cược", Desc: "Cá độ, casino, xổ số trực tuyến", Domains: []string{
		"bet365.com", "188bet.com", "fun88.com", "w88.com", "m88.com",
		"bk8.com", "fb88.com", "shbet.com", "new88.com", "789bet.com",
		"hi88.com", "may88.com", "xo88.com", "debet.com", "kubet.com",
		"thabet.com", "sv388.com", "daga.com", "casino.com", "pokerstars.com",
		"888casino.com", "1xbet.com", "melbet.com", "mostbet.com",
	}},
	{ID: "lua-dao-ma-doc", Label: "Lừa đảo, mã độc", Desc: "Trang giả mạo, tải phần mềm độc hại, rút gọn link nguy hiểm", Domains: []string{
		"bit.ly", "tinyurl.com", "cutt.ly", "shorturl.at", "rb.gy",
		"adf.ly", "linkvertise.com", "ouo.io", "shorte.st", "bc.vc",
		"free-robux.com", "robux-free.com", "v-bucks-free.com",
		"downloadmoreram.com", "youareanidiot.org",
	}},
	{ID: "youtube", Label: "YouTube", Desc: "Chặn riêng YouTube (kể cả Shorts vì Shorts nằm trong youtube.com)", Domains: []string{
		"youtube.com", "youtu.be", "youtube-nocookie.com",
		"youtubei.googleapis.com", "youtube.googleapis.com", "ytimg.com",
		"googlevideo.com",
	}},
	{ID: "tiktok", Label: "TikTok", Desc: "Chặn riêng TikTok và máy chủ video của TikTok", Domains: []string{
		"tiktok.com", "tiktokv.com", "tiktokcdn.com", "musical.ly",
		"byteoversea.com", "ibytedtos.com",
	}},
	{ID: "mang-xa-hoi", Label: "Mạng xã hội", Desc: "Facebook, TikTok, Instagram...", Domains: []string{
		"facebook.com", "fb.com", "instagram.com", "tiktok.com",
		"twitter.com", "x.com", "snapchat.com", "threads.net",
		"reddit.com", "pinterest.com", "tumblr.com", "discord.com",
		"telegram.org", "zalo.me", "messenger.com", "whatsapp.com",
		"weibo.com", "vk.com", "bigo.tv", "likee.video",
	}},
	{ID: "video-giai-tri", Label: "Video, giải trí", Desc: "YouTube, Netflix, phim trực tuyến...", Domains: []string{
		"youtube.com", "youtu.be", "netflix.com", "twitch.tv",
		"dailymotion.com", "vimeo.com", "phimmoi.net", "bilutv.com",
		"hulu.com", "disneyplus.com", "hbomax.com", "max.com",
		"iq.com", "wetv.vip", "fptplay.vn", "vieon.vn", "galaxyplay.vn",
	}},
	{ID: "game", Label: "Game trực tuyến", Desc: "Roblox, Steam, Garena...", Domains: []string{
		"roblox.com", "steampowered.com", "steamcommunity.com",
		"garena.com", "lienquan.garena.vn", "minecraft.net",
		"epicgames.com", "ea.com", "ubisoft.com", "battle.net",
		"leagueoflegends.com", "valorant.com", "pubg.com",
		"freefiremobile.com", "genshin.hoyoverse.com", "y8.com",
		"poki.com", "crazygames.com", "miniclip.com", "friv.com",
	}},
}

func categoryByID(id string) *FilterCategory {
	for i := range filterCategories {
		if filterCategories[i].ID == id {
			return &filterCategories[i]
		}
	}
	return nil
}

// Mặc định: chặn người lớn + cờ bạc + lừa đảo/mã độc; mạng xã hội,
// video, game để bố mẹ tự bật theo tuổi bé.
func defaultFilterCats() map[string]bool {
	return map[string]bool{
		"nguoi-lon": true, "co-bac": true, "lua-dao-ma-doc": true,
		"mang-xa-hoi": false, "video-giai-tri": false, "game": false,
		"youtube": false, "tiktok": false,
	}
}

// --- Cấu hình + nhật ký ---

type FilterConfig struct {
	Enabled      bool     `json:"enabled"`
	Port         int      `json:"port"`          // cổng DNS, mặc định 53
	FallbackPort int      `json:"fallback_port"` // cổng dự phòng khi cổng chính bận
	Upstream     []string `json:"upstream"`      // DNS thượng nguồn an toàn
	SafeSearch   bool     `json:"safesearch"`
	LogAllowed   bool     `json:"log_allowed"` // ghi cả truy cập hợp lệ (mặc định tắt)
	CustomBlock  []string `json:"custom_block"`
	Whitelist    []string `json:"whitelist"`
}

func defaultFilterConfig() FilterConfig {
	return FilterConfig{
		Enabled: true, Port: 53, FallbackPort: 5353,
		Upstream:   []string{"1.1.1.3", "1.0.0.3"}, // Cloudflare for Families
		SafeSearch: true,
	}
}

type BlockEntry struct {
	At       time.Time `json:"at"`
	Domain   string    `json:"domain"`
	Category string    `json:"category"` // nhãn nhóm hoặc quy tắc
	KidID    string    `json:"kid_id"`
	KidName  string    `json:"kid_name"`
	Device   string    `json:"device"`
	ClientIP string    `json:"client_ip"`
	MAC      string    `json:"mac,omitempty"`
	Blocked  bool      `json:"blocked"`
}

const maxBlockLog = 2000

// --- Chuẩn hoá + khớp tên miền ---

func normalizeDomain(s string) (string, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "*.")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s = s[:i]
	}
	s = strings.Trim(s, ". ")
	if s == "" || !strings.Contains(s, ".") {
		return "", fmt.Errorf("tên miền không đúng dạng, ví dụ: trangcanchan.com")
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 {
			return "", fmt.Errorf("tên miền không đúng dạng: %s", s)
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", fmt.Errorf("tên miền chứa ký tự không hợp lệ: %s", s)
			}
		}
	}
	return s, nil
}

// domainMatches: khớp chính xác hoặc tên miền con (a.b.com khớp b.com).
func domainMatches(domain, rule string) bool {
	return domain == rule || strings.HasSuffix(domain, "."+rule)
}

func matchAny(domain string, rules []string) (string, bool) {
	for _, r := range rules {
		if domainMatches(domain, r) {
			return r, true
		}
	}
	return "", false
}

// SafeSearch bắt buộc qua ghi đè DNS.
func safeSearchTarget(domain string) (string, bool) {
	switch {
	case domain == "google.com" || strings.HasPrefix(domain, "google.") ||
		strings.Contains(domain, ".google.") || domain == "www.google.com":
		return "forcesafesearch.google.com", true
	case domainMatches(domain, "bing.com"):
		return "strict.bing.com", true
	case domainMatches(domain, "youtube.com") || domainMatches(domain, "youtube-nocookie.com") ||
		domainMatches(domain, "youtubei.googleapis.com") || domainMatches(domain, "youtube.googleapis.com"):
		return "restrict.youtube.com", true
	case domainMatches(domain, "duckduckgo.com"):
		return "safe.duckduckgo.com", true
	}
	return "", false
}

// --- Quyết định chặn / cho qua ---

type FilterDecision struct {
	Domain      string `json:"domain"`
	Blocked     bool   `json:"blocked"`
	Category    string `json:"category"`
	Rule        string `json:"rule"`
	Reason      string `json:"reason"`
	SafeSearch  string `json:"safesearch,omitempty"` // tên miền đích ghi đè
	Whitelisted bool   `json:"whitelisted"`
}

// catsFor: thiết bị có thiết lập riêng thì dùng của thiết bị,
// không thì theo bé, không có bé thì mặc định an toàn.
func catsFor(kid *Kid, dev *Device) map[string]bool {
	if dev != nil && dev.FilterCats != nil {
		return dev.FilterCats
	}
	if kid != nil && kid.FilterCats != nil {
		return kid.FilterCats
	}
	return defaultFilterCats()
}

func (a *App) decideFilter(domain string, kid *Kid, dev *Device) FilterDecision {
	d := FilterDecision{Domain: domain}
	// 0. Kiểm soát YouTube/TikTok theo bé (v0.6).
	if vd, decided := a.decideVideo(domain, kid, time.Now()); decided {
		// Danh sách trắng chung vẫn thắng chặn video.
		if vd.Blocked {
			if rule, ok := matchAny(domain, a.store.Filter.Whitelist); ok {
				return FilterDecision{Domain: domain, Whitelisted: true, Rule: rule,
					Category: "Danh sách trắng", Reason: "Trang nằm trong danh sách trắng của bố mẹ, luôn cho qua"}
			}
		}
		return vd
	}
	// 1. Danh sách trắng ưu tiên cao nhất — không bao giờ chặn.
	if rule, ok := matchAny(domain, a.store.Filter.Whitelist); ok {
		d.Whitelisted = true
		d.Rule = rule
		d.Category = "Danh sách trắng"
		d.Reason = "Trang nằm trong danh sách trắng của bố mẹ, luôn cho qua"
		return d
	}
	// 2. Danh sách cấm riêng của bố mẹ.
	if rule, ok := matchAny(domain, a.store.Filter.CustomBlock); ok {
		d.Blocked = true
		d.Rule = rule
		d.Category = "Danh sách cấm riêng"
		d.Reason = "Bố mẹ đã cấm riêng trang này"
		return d
	}
	// 3. Nhóm nội dung đang bật cho bé/thiết bị.
	cats := catsFor(kid, dev)
	for _, cat := range filterCategories {
		if !cats[cat.ID] {
			continue
		}
		if rule, ok := matchAny(domain, cat.Domains); ok {
			d.Blocked = true
			d.Rule = rule
			d.Category = cat.Label
			d.Reason = "Thuộc nhóm " + cat.Label + " đang bật chặn"
			return d
		}
		// Tên miền bổ sung từ gói quy tắc ký số (v0.7).
		if rule, ok := matchAny(domain, a.store.ExtraFilterDomains[cat.ID]); ok {
			d.Blocked = true
			d.Rule = rule
			d.Category = cat.Label
			d.Reason = "Thuộc nhóm " + cat.Label + " (gói quy tắc cập nhật) đang bật chặn"
			return d
		}
	}
	// 4. SafeSearch bắt buộc.
	if a.store.Filter.SafeSearch {
		if target, ok := safeSearchTarget(domain); ok {
			d.SafeSearch = target
			d.Category = "SafeSearch"
			d.Reason = "Tìm kiếm an toàn bắt buộc, chuyển sang " + target
			return d
		}
	}
	d.Category = "Cho qua"
	d.Reason = "Không thuộc nhóm bị chặn; vẫn qua DNS thượng nguồn an toàn (Cloudflare for Families)"
	return d
}

// deviceByIP tìm thiết bị của bé theo IP nguồn truy vấn DNS.
func (a *App) deviceByIP(ip string) *Device {
	for i := range a.store.Devices {
		if a.store.Devices[i].IP != "" && a.store.Devices[i].IP == ip {
			return &a.store.Devices[i]
		}
	}
	return nil
}

func (a *App) addBlockLog(e BlockEntry) {
	// Chống ghi lặp: cùng thiết bị + tên miền trong 60 giây chỉ ghi 1 lần.
	for i := len(a.store.BlockLog) - 1; i >= 0; i-- {
		prev := a.store.BlockLog[i]
		if e.At.Sub(prev.At) > time.Minute {
			break
		}
		if prev.Domain == e.Domain && prev.ClientIP == e.ClientIP && prev.Blocked == e.Blocked {
			return
		}
	}
	a.store.BlockLog = append(a.store.BlockLog, e)
	if e.Blocked {
		a.notifyEvent("trang-chan", "🛡️ Đã chặn trang nhạy cảm",
			e.KidName+" "+e.Device+" cố vào "+e.Domain+" ("+e.Category+")")
	}
	if len(a.store.BlockLog) > maxBlockLog {
		a.store.BlockLog = a.store.BlockLog[len(a.store.BlockLog)-maxBlockLog:]
	}
}

// --- Máy chủ DNS ---

type dnsServer struct {
	mu      sync.Mutex
	conn    *net.UDPConn
	port    int
	running bool
	lastErr string
	queries int64
	blocked int64
}

func lanIPs() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				out = append(out, ip4.String())
			}
		}
	}
	sort.Strings(out)
	return out
}

// blockPageIP: IP laptop để trang bị chặn trỏ về (trang thông báo HTTP).
func blockPageIP() net.IP {
	if ips := lanIPs(); len(ips) > 0 {
		return net.ParseIP(ips[0]).To4()
	}
	return net.IPv4(127, 0, 0, 1)
}

// startDNS (khởi động lại) máy chủ lọc theo cấu hình. Lỗi cổng/quyền
// được ghi vào trạng thái để giao diện báo rõ, không làm sập phần mềm.
func (a *App) startDNS() {
	a.dns.mu.Lock()
	defer a.dns.mu.Unlock()
	if a.dns.conn != nil {
		a.dns.conn.Close()
		a.dns.conn = nil
	}
	a.dns.running = false
	cfg := a.store.Filter
	if !cfg.Enabled {
		a.dns.lastErr = "Bộ lọc đang tắt"
		return
	}
	ports := []int{cfg.Port}
	if cfg.FallbackPort > 0 && cfg.FallbackPort != cfg.Port {
		ports = append(ports, cfg.FallbackPort)
	}
	var errs []string
	for _, p := range ports {
		conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: p})
		if err != nil {
			errs = append(errs, fmt.Sprintf("cổng %d: %v", p, err))
			continue
		}
		a.dns.conn = conn
		a.dns.port = p
		a.dns.running = true
		if p != cfg.Port {
			a.dns.lastErr = "Cổng " + strconv.Itoa(cfg.Port) + " bận/thiếu quyền (" +
				strings.Join(errs, "; ") + "), đã chạy cổng dự phòng " + strconv.Itoa(p) +
				". Thiết bị bé đặt DNS về IP laptop; nếu thiết bị không cho chọn cổng DNS thì cần giải phóng cổng 53 (tắt chia sẻ mạng/ICS) hoặc chạy phần mềm bằng quyền quản trị."
		} else {
			a.dns.lastErr = ""
		}
		go a.serveDNS(conn)
		return
	}
	a.dns.lastErr = "Không mở được cổng DNS (" + strings.Join(errs, "; ") +
		"). Trên Windows cổng 53 có thể bị dịch vụ chia sẻ mạng (ICS) giữ; hãy tắt ICS hoặc chạy phần mềm bằng quyền quản trị (chuột phải → Run as administrator)."
}

func (a *App) serveDNS(conn *net.UDPConn) {
	buf := make([]byte, 4096)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return // đã đóng khi khởi động lại/tắt
		}
		packet := append([]byte{}, buf[:n]...)
		go func() {
			if resp := a.processDNS(addr.IP.String(), packet); resp != nil {
				conn.WriteToUDP(resp, addr)
			}
		}()
	}
}

type dnsQuestion struct {
	Name  string
	QType uint16
	End   int // vị trí kết thúc phần question trong gói
}

func parseDNSQuestion(pkt []byte) (dnsQuestion, error) {
	if len(pkt) < 12 {
		return dnsQuestion{}, fmt.Errorf("gói quá ngắn")
	}
	if binary.BigEndian.Uint16(pkt[4:6]) < 1 {
		return dnsQuestion{}, fmt.Errorf("không có câu hỏi")
	}
	var labels []string
	i := 12
	for {
		if i >= len(pkt) {
			return dnsQuestion{}, fmt.Errorf("tên miền hỏng")
		}
		l := int(pkt[i])
		if l == 0 {
			i++
			break
		}
		if l&0xC0 != 0 || i+1+l > len(pkt) {
			return dnsQuestion{}, fmt.Errorf("tên miền hỏng")
		}
		labels = append(labels, string(pkt[i+1:i+1+l]))
		i += 1 + l
	}
	if i+4 > len(pkt) {
		return dnsQuestion{}, fmt.Errorf("thiếu qtype")
	}
	return dnsQuestion{
		Name:  strings.ToLower(strings.Join(labels, ".")),
		QType: binary.BigEndian.Uint16(pkt[i : i+2]),
		End:   i + 4,
	}, nil
}

func encodeDNSName(name string) []byte {
	var out []byte
	for _, label := range strings.Split(strings.Trim(name, "."), ".") {
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	return append(out, 0)
}

// buildDNSAnswer tạo phản hồi: giữ nguyên question, gắn các bản ghi trả lời.
// answers: mỗi phần tử là (type, rdata).
func buildDNSAnswer(query []byte, q dnsQuestion, answers [][2]any) []byte {
	resp := append([]byte{}, query[:q.End]...)
	// flags: QR=1, RD giữ nguyên, RA=1, RCODE=0
	flags := binary.BigEndian.Uint16(resp[2:4])
	flags |= 0x8080
	flags &^= 0x000F
	binary.BigEndian.PutUint16(resp[2:4], flags)
	binary.BigEndian.PutUint16(resp[4:6], 1)
	binary.BigEndian.PutUint16(resp[6:8], uint16(len(answers)))
	binary.BigEndian.PutUint16(resp[8:10], 0)
	binary.BigEndian.PutUint16(resp[10:12], 0)
	for _, ans := range answers {
		rtype := ans[0].(uint16)
		rdata := ans[1].([]byte)
		resp = append(resp, 0xC0, 0x0C) // con trỏ tới tên trong question
		var hdr [10]byte
		binary.BigEndian.PutUint16(hdr[0:2], rtype)
		binary.BigEndian.PutUint16(hdr[2:4], 1)  // class IN
		binary.BigEndian.PutUint32(hdr[4:8], 60) // TTL 60 giây
		binary.BigEndian.PutUint16(hdr[8:10], uint16(len(rdata)))
		resp = append(resp, hdr[:]...)
		resp = append(resp, rdata...)
	}
	return resp
}

func (a *App) forwardDNS(query []byte) ([]byte, error) {
	if a.forwardFn != nil { // móc kiểm thử
		return a.forwardFn(query)
	}
	a.mu.Lock()
	upstreams := append([]string{}, a.store.Filter.Upstream...)
	a.mu.Unlock()
	if len(upstreams) == 0 {
		upstreams = []string{"1.1.1.3", "1.0.0.3"}
	}
	var lastErr error
	for _, up := range upstreams {
		host := up
		if !strings.Contains(host, ":") {
			host += ":53"
		}
		conn, err := net.DialTimeout("udp", host, 3*time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err := conn.Write(query); err != nil {
			lastErr = err
			conn.Close()
			continue
		}
		buf := make([]byte, 4096)
		n, err := conn.Read(buf)
		conn.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return buf[:n], nil
	}
	return nil, lastErr
}

// resolveViaUpstream hỏi thượng nguồn một tên miền (cho SafeSearch).
func (a *App) resolveViaUpstream(name string, qtype uint16, id uint16) []byte {
	q := make([]byte, 12)
	binary.BigEndian.PutUint16(q[0:2], id)
	binary.BigEndian.PutUint16(q[2:4], 0x0100) // RD
	binary.BigEndian.PutUint16(q[4:6], 1)
	q = append(q, encodeDNSName(name)...)
	var tail [4]byte
	binary.BigEndian.PutUint16(tail[0:2], qtype)
	binary.BigEndian.PutUint16(tail[2:4], 1)
	q = append(q, tail[:]...)
	resp, err := a.forwardDNS(q)
	if err != nil {
		return nil
	}
	return resp
}

// extractAnswers lấy các bản ghi trả lời (type, rdata) từ phản hồi thượng nguồn.
func extractAnswers(resp []byte) [][2]any {
	q, err := parseDNSQuestion(resp)
	if err != nil {
		return nil
	}
	ancount := int(binary.BigEndian.Uint16(resp[6:8]))
	i := q.End
	var out [][2]any
	skipName := func() bool {
		for i < len(resp) {
			l := int(resp[i])
			if l == 0 {
				i++
				return true
			}
			if l&0xC0 == 0xC0 {
				i += 2
				return true
			}
			i += 1 + l
		}
		return false
	}
	for n := 0; n < ancount && i < len(resp); n++ {
		if !skipName() || i+10 > len(resp) {
			break
		}
		rtype := binary.BigEndian.Uint16(resp[i : i+2])
		rdlen := int(binary.BigEndian.Uint16(resp[i+8 : i+10]))
		i += 10
		if i+rdlen > len(resp) {
			break
		}
		rdata := append([]byte{}, resp[i:i+rdlen]...)
		i += rdlen
		if rtype == 1 || rtype == 28 { // A / AAAA giữ nguyên được
			out = append(out, [2]any{rtype, rdata})
		}
	}
	return out
}

// processDNS xử lý một gói truy vấn và trả gói phản hồi (nil = bỏ qua).
func (a *App) processDNS(clientIP string, query []byte) []byte {
	q, err := parseDNSQuestion(query)
	if err != nil {
		return nil
	}

	a.mu.Lock()
	dev := a.deviceByIP(clientIP)
	var kid *Kid
	if dev != nil {
		kid = a.kidByID(dev.KidID)
	}
	guest := a.guestByIP(clientIP)
	var decision FilterDecision
	if dev == nil && guest != nil {
		decision = a.decideGuest(q.Name, guest, time.Now())
	} else {
		decision = a.decideFilter(q.Name, kid, dev)
	}
	logAllowed := a.store.Filter.LogAllowed
	a.mu.Unlock()

	a.dns.mu.Lock()
	a.dns.queries++
	if decision.Blocked {
		a.dns.blocked++
	}
	a.dns.mu.Unlock()

	record := func(blocked bool, category string) {
		e := BlockEntry{
			At: time.Now(), Domain: q.Name, Category: category,
			ClientIP: clientIP, Blocked: blocked,
		}
		if dev != nil {
			e.Device = dev.Name
			e.KidID = dev.KidID
			e.MAC = dev.MAC
		} else {
			e.Device = "Thiết bị chưa khai báo"
			a.mu.Lock()
			if nd := a.netDeviceByIP(clientIP); nd != nil {
				e.MAC = nd.MAC
				if nd.Name != "" {
					e.Device = nd.Name
				} else if nd.Hostname != "" {
					e.Device = nd.Hostname
				}
				if nd.KidID != "" {
					e.KidID = nd.KidID
					if k := a.kidByID(nd.KidID); k != nil && e.KidName == "" {
						e.KidName = k.Name
					}
				}
			}
			a.mu.Unlock()
		}
		if kid != nil {
			e.KidName = kid.Name
		}
		if dev == nil && guest != nil {
			e.Device = "Khách " + guest.Name
			e.KidName = "Khách " + guest.Name
		}
		a.mu.Lock()
		a.addBlockLog(e)
		a.saveLocked()
		a.mu.Unlock()
	}

	switch {
	case decision.Blocked:
		record(true, decision.Category)
		var answers [][2]any
		if q.QType == 1 { // A → trang chặn trên laptop
			answers = append(answers, [2]any{uint16(1), []byte(blockPageIP())})
		}
		// AAAA/HTTPS/khác: trả rỗng (NODATA) để trình duyệt không lách qua IPv6.
		return buildDNSAnswer(query, q, answers)
	case decision.SafeSearch != "":
		// Ghi đè: CNAME sang đích SafeSearch + địa chỉ thật của đích.
		answers := [][2]any{{uint16(5), encodeDNSName(decision.SafeSearch)}}
		if q.QType == 1 || q.QType == 28 {
			if resp := a.resolveViaUpstream(decision.SafeSearch, q.QType,
				binary.BigEndian.Uint16(query[0:2])); resp != nil {
				answers = append(answers, extractAnswers(resp)...)
			}
		}
		return buildDNSAnswer(query, q, answers)
	default:
		if logAllowed {
			record(false, classifyDomain(q.Name))
		}
		resp, err := a.forwardDNS(query)
		if err != nil {
			// Thượng nguồn không tới được: SERVFAIL để thiết bị thử DNS phụ.
			fail := append([]byte{}, query[:q.End]...)
			flags := binary.BigEndian.Uint16(fail[2:4]) | 0x8082
			binary.BigEndian.PutUint16(fail[2:4], flags)
			binary.BigEndian.PutUint16(fail[6:8], 0)
			return fail
		}
		return resp
	}
}

type dnsStatus struct {
	Enabled  bool     `json:"enabled"`
	Running  bool     `json:"running"`
	Port     int      `json:"port"`
	Error    string   `json:"error"`
	Queries  int64    `json:"queries"`
	Blocked  int64    `json:"blocked"`
	LANIPs   []string `json:"lan_ips"`
	Upstream []string `json:"upstream"`
}

func (a *App) getDNSStatus() dnsStatus {
	a.dns.mu.Lock()
	defer a.dns.mu.Unlock()
	return dnsStatus{
		Enabled: a.store.Filter.Enabled, Running: a.dns.running,
		Port: a.dns.port, Error: a.dns.lastErr,
		Queries: a.dns.queries, Blocked: a.dns.blocked,
		LANIPs: lanIPs(), Upstream: a.store.Filter.Upstream,
	}
}
