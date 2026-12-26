package main

// v0.5 giai đoạn 2: giao thức agent Android/Android TV khóa cứng thiết bị của bé.
// Máy chủ (laptop) cấp mã ghép nối, agent ghép bằng mã, nhận lịch/quy tắc ứng dụng,
// báo cáo ứng dụng đã dùng, trạng thái mạng (VPN/DNS/MAC/loại mạng) và vị trí GPS
// (chỉ khi bố mẹ bật, mặc định tắt). Dữ liệu chỉ lưu local trên laptop;
// không thu nội dung tin nhắn, mật khẩu hay danh bạ.
// iPhone và TV webOS không có agent khóa cứng (giới hạn của hãng) — vẫn dùng
// trang bé + cắt Wi-Fi theo MAC + lọc DNS như các bản trước.

import (
	"crypto/rand"
	"encoding/hex"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// AppRule: quy tắc theo từng ứng dụng cho một bé.
type AppRule struct {
	Package  string `json:"package"`   // com.google.android.youtube
	Name     string `json:"name"`      // YouTube
	Mode     string `json:"mode"`      // gioi-han | cam | trang
	LimitMin int    `json:"limit_min"` // phút/ngày khi mode=gioi-han
}

type AgentCommand struct {
	Action string    `json:"action"` // lock | unlock | message
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
}

// AgentDevice: một điện thoại/TV Android của bé đã ghép nối.
type AgentDevice struct {
	ID              string         `json:"id"`
	KidID           string         `json:"kid_id"`
	Name            string         `json:"name"`
	Platform        string         `json:"platform"` // android | android-tv
	Model           string         `json:"model"`
	AppVersion      string         `json:"app_version"`
	TokenHash       string         `json:"token_hash"` // chỉ lưu bản băm, không trả về giao diện
	PairedMAC       string         `json:"paired_mac"`
	PairedAt        time.Time      `json:"paired_at"`
	LastSeen        time.Time      `json:"last_seen"`
	Battery         int            `json:"battery"`
	VPN             bool           `json:"vpn"`
	DNS             string         `json:"dns"`
	NetworkType     string         `json:"network_type"` // wifi | cellular | ethernet | none
	Foreground      string         `json:"foreground_package"`
	Locked          bool           `json:"locked"` // bố mẹ khóa riêng thiết bị này
	LockNote        string         `json:"lock_note"`
	LocationEnabled bool           `json:"location_enabled"` // bố mẹ bật mới nhận vị trí
	LastLat         float64        `json:"last_lat"`
	LastLng         float64        `json:"last_lng"`
	LastAccM        float64        `json:"last_acc_m"`
	LastLocAt       time.Time      `json:"last_loc_at"`
	InsideZone      string         `json:"inside_zone"` // tên vùng an toàn đang ở trong, "" = ngoài mọi vùng
	Commands        []AgentCommand `json:"commands,omitempty"`
}

type PairCode struct {
	Code      string    `json:"code"`
	KidID     string    `json:"kid_id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Used      bool      `json:"used"`
}

// AgentAlert: cảnh báo lách / sự kiện agent cho bố mẹ.
type AgentAlert struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	AgentID string    `json:"agent_id"`
	KidID   string    `json:"kid_id"`
	Kind    string    `json:"kind"` // vpn | doi-dns | doi-mac | mang-di-dong | het-gio-app | ra-vung | vao-vung | ghep-noi
	Detail  string    `json:"detail"`
	Ack     bool      `json:"ack"`
}

// AppUsageEntry: thời gian dùng một ứng dụng trong ngày, agent báo cáo.
type AppUsageEntry struct {
	AgentID string    `json:"agent_id"`
	KidID   string    `json:"kid_id"`
	Day     string    `json:"day"` // 2006-01-02
	Package string    `json:"package"`
	Name    string    `json:"name"`
	Sec     int       `json:"sec"`
	At      time.Time `json:"at"`
}

type SafeZone struct {
	ID      string  `json:"id"`
	KidID   string  `json:"kid_id"`
	Name    string  `json:"name"` // Nhà | Trường
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	RadiusM int     `json:"radius_m"`
}

const pairCodeTTL = 10 * time.Minute

func randToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *App) agentByID(id string) *AgentDevice {
	for i := range a.store.Agents {
		if a.store.Agents[i].ID == id {
			return &a.store.Agents[i]
		}
	}
	return nil
}

func (a *App) agentByToken(tok string) *AgentDevice {
	if tok == "" {
		return nil
	}
	h := hashSecret(tok)
	for i := range a.store.Agents {
		if a.store.Agents[i].TokenHash == h {
			return &a.store.Agents[i]
		}
	}
	return nil
}

// addAgentAlert ghi cảnh báo, chống lặp cùng agent+loại trong 30 phút
// (trừ sự kiện vào/ra vùng và ghép nối luôn ghi). Gọi khi đang giữ a.mu.
func (a *App) addAgentAlert(ag *AgentDevice, kind, detail string, now time.Time) {
	if kind != "vao-vung" && kind != "ra-vung" && kind != "ghep-noi" {
		for _, al := range a.store.AgentAlerts {
			if al.AgentID == ag.ID && al.Kind == kind && now.Sub(al.At) < 30*time.Minute {
				return
			}
		}
	}
	a.store.AgentAlerts = append(a.store.AgentAlerts, AgentAlert{
		ID: randID("al-"), At: now, AgentID: ag.ID, KidID: ag.KidID, Kind: kind, Detail: detail,
	})
	if len(a.store.AgentAlerts) > 500 {
		a.store.AgentAlerts = a.store.AgentAlerts[len(a.store.AgentAlerts)-500:]
	}
	a.notifyEvent("lach", "🕵️ Cảnh báo thiết bị của bé",
		a.kidName(ag.KidID)+" ("+ag.Name+"): "+detail)
}

// haversineM: khoảng cách mét giữa hai toạ độ.
func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	p1 := lat1 * math.Pi / 180
	p2 := lat2 * math.Pi / 180
	dp := (lat2 - lat1) * math.Pi / 180
	dl := (lng2 - lng1) * math.Pi / 180
	h := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * R * math.Asin(math.Sqrt(h))
}

// zoneOf trả tên vùng an toàn chứa điểm, "" nếu ngoài mọi vùng của bé.
func (a *App) zoneOf(kidID string, lat, lng float64) string {
	for _, z := range a.store.SafeZones {
		if z.KidID != kidID {
			continue
		}
		if haversineM(lat, lng, z.Lat, z.Lng) <= float64(z.RadiusM) {
			return z.Name
		}
	}
	return ""
}

// appRuleViews: quy tắc ứng dụng của bé kèm phút đã dùng hôm nay + trạng thái chặn.
func (a *App) appRuleViews(kid *Kid, day string) []map[string]any {
	used := map[string]int{}
	for _, u := range a.store.AppUsage {
		if u.KidID == kid.ID && u.Day == day {
			used[u.Package] += u.Sec
		}
	}
	out := []map[string]any{}
	for _, r := range kid.AppRules {
		usedMin := used[r.Package] / 60
		blocked := r.Mode == "cam" || (r.Mode == "gioi-han" && r.LimitMin > 0 && usedMin >= r.LimitMin)
		out = append(out, map[string]any{
			"package": r.Package, "name": r.Name, "mode": r.Mode,
			"limit_min": r.LimitMin, "used_min": usedMin, "blocked": blocked,
		})
	}
	return out
}

// --- API bố mẹ ---

func (a *App) agentPairCode(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		KidID string `json:"kid_id"`
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	kid := a.kidByID(in.KidID)
	if kid == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Chưa chọn bé"})
		return
	}
	now := time.Now()
	// Dọn mã cũ hết hạn/đã dùng.
	kept := a.store.PairCodes[:0]
	for _, pc := range a.store.PairCodes {
		if !pc.Used && now.Before(pc.ExpiresAt) {
			kept = append(kept, pc)
		}
	}
	a.store.PairCodes = kept
	code := randCode() + randCode()[:2] // 8 ký tự
	pc := PairCode{Code: code, KidID: kid.ID, CreatedAt: now, ExpiresAt: now.Add(pairCodeTTL)}
	a.store.PairCodes = append(a.store.PairCodes, pc)
	a.audit(r, "ghep-agent", "Tạo mã ghép nối agent cho "+kid.Name)
	a.saveLocked()
	writeJSON(w, map[string]any{
		"code": code, "kid_name": kid.Name, "expires_at": pc.ExpiresAt,
		"qr_payload": "quangdevkids://pair?code=" + code,
		"note":       "Nhập mã này trong app QuangDev Kids Agent trên điện thoại/TV Android của bé trong 10 phút. Mã dùng một lần.",
	})
}

func (a *App) agentSave(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		KidID           string `json:"kid_id"`
		LocationEnabled *bool  `json:"location_enabled"`
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	ag := a.agentByID(in.ID)
	if ag == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không thấy thiết bị agent"})
		return
	}
	if strings.TrimSpace(in.Name) != "" {
		ag.Name = strings.TrimSpace(in.Name)
	}
	if in.KidID != "" && a.kidByID(in.KidID) != nil {
		ag.KidID = in.KidID
	}
	if in.LocationEnabled != nil {
		ag.LocationEnabled = *in.LocationEnabled
		if !ag.LocationEnabled {
			ag.LastLat, ag.LastLng, ag.InsideZone = 0, 0, ""
		}
		a.audit(r, "vi-tri-agent", "Bố mẹ "+map[bool]string{true: "bật", false: "tắt"}[ag.LocationEnabled]+" xem vị trí "+ag.Name)
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) agentDelete(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.Agents[:0]
	name := ""
	for _, ag := range a.store.Agents {
		if ag.ID == in.ID {
			name = ag.Name
			continue
		}
		out = append(out, ag)
	}
	a.store.Agents = out
	a.audit(r, "go-agent", "Thu hồi ghép nối agent "+name)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) agentCommand(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID     string `json:"id"`
		Action string `json:"action"` // lock | unlock | message
		Note   string `json:"note"`
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	ag := a.agentByID(in.ID)
	if ag == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không thấy thiết bị agent"})
		return
	}
	switch in.Action {
	case "lock":
		ag.Locked, ag.LockNote = true, in.Note
	case "unlock":
		ag.Locked, ag.LockNote = false, ""
	case "message":
	default:
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Lệnh phải là lock, unlock hoặc message"})
		return
	}
	ag.Commands = append(ag.Commands, AgentCommand{Action: in.Action, Note: in.Note, At: time.Now()})
	a.audit(r, "lenh-agent", "Gửi lệnh "+in.Action+" tới "+ag.Name)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "note": "Lệnh sẽ tới thiết bị ở lần đồng bộ kế tiếp (tối đa khoảng 1 phút khi thiết bị online)."})
}

func (a *App) agentAppRule(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		KidID  string  `json:"kid_id"`
		Rule   AppRule `json:"rule"`
		Delete bool    `json:"delete"`
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	kid := a.kidByID(in.KidID)
	pkg := strings.TrimSpace(in.Rule.Package)
	if kid == nil || pkg == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu bé hoặc tên gói ứng dụng (ví dụ com.google.android.youtube)"})
		return
	}
	if !in.Delete && in.Rule.Mode != "gioi-han" && in.Rule.Mode != "cam" && in.Rule.Mode != "trang" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Chế độ phải là gioi-han, cam hoặc trang"})
		return
	}
	out := kid.AppRules[:0]
	for _, rule := range kid.AppRules {
		if rule.Package != pkg {
			out = append(out, rule)
		}
	}
	kid.AppRules = out
	if !in.Delete {
		in.Rule.Package = pkg
		if strings.TrimSpace(in.Rule.Name) == "" {
			in.Rule.Name = pkg
		}
		kid.AppRules = append(kid.AppRules, in.Rule)
	}
	a.audit(r, "quy-tac-app", "Cập nhật quy tắc ứng dụng "+pkg+" cho "+kid.Name)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) agentZoneSave(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Zone   SafeZone `json:"zone"`
		Delete bool     `json:"delete"`
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.Delete {
		out := a.store.SafeZones[:0]
		for _, z := range a.store.SafeZones {
			if z.ID != in.Zone.ID {
				out = append(out, z)
			}
		}
		a.store.SafeZones = out
		a.saveLocked()
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	if a.kidByID(in.Zone.KidID) == nil || strings.TrimSpace(in.Zone.Name) == "" ||
		in.Zone.Lat < -90 || in.Zone.Lat > 90 || in.Zone.Lng < -180 || in.Zone.Lng > 180 {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu bé/tên vùng hoặc toạ độ không hợp lệ"})
		return
	}
	if in.Zone.RadiusM < 50 {
		in.Zone.RadiusM = 200
	}
	if in.Zone.ID == "" {
		in.Zone.ID = randID("zone-")
		a.store.SafeZones = append(a.store.SafeZones, in.Zone)
	} else {
		found := false
		for i := range a.store.SafeZones {
			if a.store.SafeZones[i].ID == in.Zone.ID {
				a.store.SafeZones[i] = in.Zone
				found = true
			}
		}
		if !found {
			a.store.SafeZones = append(a.store.SafeZones, in.Zone)
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "id": in.Zone.ID})
}

func (a *App) agentAlertAck(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.store.AgentAlerts {
		if in.ID == "" || a.store.AgentAlerts[i].ID == in.ID {
			a.store.AgentAlerts[i].Ack = true
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// --- API agent (thiết bị của bé) ---

func (a *App) agentPair(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code       string `json:"code"`
		Name       string `json:"name"`
		Platform   string `json:"platform"`
		Model      string `json:"model"`
		AppVersion string `json:"app_version"`
		MAC        string `json:"mac"`
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	var pc *PairCode
	for i := range a.store.PairCodes {
		if a.store.PairCodes[i].Code == code {
			pc = &a.store.PairCodes[i]
		}
	}
	if pc == nil || pc.Used || now.After(pc.ExpiresAt) {
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": "Mã ghép nối sai, đã dùng hoặc đã hết hạn (10 phút). Bố mẹ tạo mã mới trong phần mềm."})
		return
	}
	kid := a.kidByID(pc.KidID)
	if kid == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Bé gắn với mã này không còn tồn tại"})
		return
	}
	pc.Used = true
	tok := randToken()
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Thiết bị của " + kid.Name
	}
	platform := in.Platform
	if platform != "android-tv" {
		platform = "android"
	}
	mac, _ := normalizeMAC(in.MAC)
	ag := AgentDevice{
		ID: randID("agent-"), KidID: kid.ID, Name: name, Platform: platform,
		Model: in.Model, AppVersion: in.AppVersion, TokenHash: hashSecret(tok),
		PairedMAC: mac, PairedAt: now, LastSeen: now,
	}
	a.store.Agents = append(a.store.Agents, ag)
	saved := a.agentByID(ag.ID)
	a.addAgentAlert(saved, "ghep-noi", "Thiết bị mới ghép nối agent: "+name+" ("+platform+")", now)
	a.saveLocked()
	writeJSON(w, map[string]any{
		"agent_id": ag.ID, "token": tok, "kid_id": kid.ID, "kid_name": kid.Name,
		"note": "Lưu token an toàn trên thiết bị, gửi kèm header X-Agent-Token khi đồng bộ.",
	})
}

type agentSyncIn struct {
	Battery    int    `json:"battery"`
	VPN        bool   `json:"vpn"`
	DNS        string `json:"dns"`
	MAC        string `json:"mac"`
	Network    string `json:"network_type"`
	Foreground string `json:"foreground_package"`
	Usage      []struct {
		Package string `json:"package"`
		Name    string `json:"name"`
		Sec     int    `json:"sec_today"`
	} `json:"usage"`
	Location *struct {
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
		Acc float64 `json:"acc"`
	} `json:"location"`
}

func (a *App) agentSync(w http.ResponseWriter, r *http.Request) {
	var in agentSyncIn
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	ag := a.agentByToken(r.Header.Get("X-Agent-Token"))
	if ag == nil {
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": "Token agent không hợp lệ, thiết bị cần ghép nối lại"})
		return
	}
	kid := a.kidByID(ag.KidID)
	if kid == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Bé gắn với thiết bị không còn tồn tại"})
		return
	}
	now := time.Now()
	day := now.Format("2006-01-02")
	ag.LastSeen = now
	ag.Battery = in.Battery
	ag.VPN = in.VPN
	ag.DNS = strings.TrimSpace(in.DNS)
	ag.NetworkType = in.Network
	ag.Foreground = in.Foreground

	// Phát hiện lách.
	if in.VPN {
		a.addAgentAlert(ag, "vpn", "Đang bật VPN — có thể lách lọc trang nhạy cảm", now)
	}
	if ag.DNS != "" && !strings.Contains(ag.DNS, "1.1.1.3") && !strings.Contains(ag.DNS, "1.0.0.3") {
		a.addAgentAlert(ag, "doi-dns", "DNS riêng tư đang đặt là "+ag.DNS+" — có thể lách lọc trang", now)
	}
	if mac, err := normalizeMAC(in.MAC); err == nil && mac != "" {
		if ag.PairedMAC != "" && mac != ag.PairedMAC {
			a.addAgentAlert(ag, "doi-mac", "Địa chỉ MAC đã đổi ("+ag.PairedMAC+" → "+mac+") — có thể là MAC ngẫu nhiên để lách cắt mạng", now)
		} else if ag.PairedMAC == "" {
			ag.PairedMAC = mac
		}
	}
	if in.Network == "cellular" {
		a.addAgentAlert(ag, "mang-di-dong", "Đang dùng mạng di động thay Wi-Fi nhà — cắt Wi-Fi không còn tác dụng", now)
	}

	// Báo cáo ứng dụng đã dùng hôm nay (ghi đè theo agent+ngày+gói).
	for _, u := range in.Usage {
		pkg := strings.TrimSpace(u.Package)
		if pkg == "" || u.Sec < 0 {
			continue
		}
		found := false
		for i := range a.store.AppUsage {
			e := &a.store.AppUsage[i]
			if e.AgentID == ag.ID && e.Day == day && e.Package == pkg {
				e.Sec, e.Name, e.At = u.Sec, u.Name, now
				found = true
			}
		}
		if !found {
			a.store.AppUsage = append(a.store.AppUsage, AppUsageEntry{
				AgentID: ag.ID, KidID: kid.ID, Day: day, Package: pkg, Name: u.Name, Sec: u.Sec, At: now,
			})
		}
	}
	if len(a.store.AppUsage) > 5000 {
		a.store.AppUsage = a.store.AppUsage[len(a.store.AppUsage)-5000:]
	}

	// Vị trí: chỉ nhận khi bố mẹ đã bật cho thiết bị này.
	if in.Location != nil && ag.LocationEnabled {
		ag.LastLat, ag.LastLng, ag.LastAccM, ag.LastLocAt = in.Location.Lat, in.Location.Lng, in.Location.Acc, now
		zone := a.zoneOf(kid.ID, in.Location.Lat, in.Location.Lng)
		if zone != ag.InsideZone {
			if zone != "" {
				a.addAgentAlert(ag, "vao-vung", "Đã vào vùng an toàn: "+zone, now)
			} else if ag.InsideZone != "" {
				a.addAgentAlert(ag, "ra-vung", "Đã rời vùng an toàn: "+ag.InsideZone, now)
			}
			ag.InsideZone = zone
		}
	}

	st := a.evaluate(kid, now)
	locked, reason := st.Locked, st.LockReason
	if ag.Locked {
		locked = true
		reason = "Bố mẹ đã khóa thiết bị này" + noteSuffix(ag.LockNote)
	}
	rules := a.appRuleViews(kid, day)
	for _, rv := range rules {
		if rv["blocked"] == true && rv["mode"] == "gioi-han" {
			a.addAgentAlert(ag, "het-gio-app", "Ứng dụng "+rv["name"].(string)+" đã hết giới hạn hôm nay", now)
		}
	}
	cmds := ag.Commands
	ag.Commands = nil
	a.saveLocked()
	writeJSON(w, map[string]any{
		"locked": locked, "lock_reason": reason,
		"remain_min": st.RemainMin, "limit_min": st.LimitMin, "used_min": st.UsedMin,
		"pin_hash": a.store.PINHash, "location_enabled": ag.LocationEnabled,
		"app_rules": rules, "commands": cmds, "server_time": now,
		"kid_name": kid.Name,
	})
}

// --- View cho giao diện bố mẹ (không lộ token) ---

func agentsView(agents []AgentDevice, now time.Time) []map[string]any {
	out := []map[string]any{}
	for _, ag := range agents {
		out = append(out, map[string]any{
			"id": ag.ID, "kid_id": ag.KidID, "name": ag.Name, "platform": ag.Platform,
			"model": ag.Model, "app_version": ag.AppVersion, "paired_at": ag.PairedAt,
			"last_seen": ag.LastSeen, "online": now.Sub(ag.LastSeen) < 3*time.Minute,
			"battery": ag.Battery, "vpn": ag.VPN, "dns": ag.DNS,
			"network_type": ag.NetworkType, "foreground_package": ag.Foreground,
			"locked": ag.Locked, "lock_note": ag.LockNote,
			"location_enabled": ag.LocationEnabled,
			"last_lat":         ag.LastLat, "last_lng": ag.LastLng, "last_acc_m": ag.LastAccM,
			"last_loc_at": ag.LastLocAt, "inside_zone": ag.InsideZone,
			"paired_mac": ag.PairedMAC,
		})
	}
	return out
}

func recentAgentAlerts(alerts []AgentAlert) []AgentAlert {
	out := append([]AgentAlert{}, alerts...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

// appUsageToday: tổng phút theo ứng dụng hôm nay của từng bé.
func (a *App) appUsageToday(now time.Time) map[string][]map[string]any {
	day := now.Format("2006-01-02")
	byKid := map[string]map[string]*map[string]any{}
	for _, u := range a.store.AppUsage {
		if u.Day != day {
			continue
		}
		if byKid[u.KidID] == nil {
			byKid[u.KidID] = map[string]*map[string]any{}
		}
		cur := byKid[u.KidID][u.Package]
		if cur == nil {
			m := map[string]any{"package": u.Package, "name": u.Name, "sec": 0}
			cur = &m
			byKid[u.KidID][u.Package] = cur
		}
		(*cur)["sec"] = (*cur)["sec"].(int) + u.Sec
		if u.Name != "" {
			(*cur)["name"] = u.Name
		}
	}
	out := map[string][]map[string]any{}
	for kidID, pkgs := range byKid {
		list := []map[string]any{}
		for _, m := range pkgs {
			(*m)["used_min"] = (*m)["sec"].(int) / 60
			list = append(list, *m)
		}
		sort.Slice(list, func(i, j int) bool { return list[i]["sec"].(int) > list[j]["sec"].(int) })
		out[kidID] = list
	}
	return out
}
