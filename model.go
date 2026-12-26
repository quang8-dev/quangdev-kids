package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const version = "0.8.0"

// Mật khẩu quản trị mặc định theo quy ước của Phùng: QuangDev-Dev-<năm viết phần mềm>.
// Chỉ lưu bản băm; hướng dẫn hiển thị dạng ***-*-20**.
const defaultAdminPassword = "QuangDev-Dev-2026"
const defaultParentPIN = "1234"

type DayPlan struct {
	StudyStart string `json:"study_start"` // "17:00"
	StudyEnd   string `json:"study_end"`
	PlayStart  string `json:"play_start"` // khung giờ được chơi
	PlayEnd    string `json:"play_end"`
	LimitMin   int    `json:"limit_min"` // giới hạn phút chơi/ngày
	Bedtime    string `json:"bedtime"`   // giờ đi ngủ, sau giờ này khóa
}

type Kid struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Age         int             `json:"age"`
	Color       string          `json:"color"`
	Plans       map[int]DayPlan `json:"plans"`     // 0=Chủ nhật .. 6=Thứ bảy
	BonusMin    map[string]int  `json:"bonus_min"` // ngày -> phút cộng thêm (duyệt xin giờ)
	Locked      bool            `json:"locked"`    // bố mẹ khóa tay
	LockNote    string          `json:"lock_note"`
	FilterCats  map[string]bool `json:"filter_cats,omitempty"` // nhóm trang bị chặn cho bé
	AppRules    []AppRule       `json:"app_rules,omitempty"`   // quy tắc từng ứng dụng (agent Android)
	Points      int             `json:"points"`                // điểm hiện có (đổi phút chơi)
	PointsTotal int             `json:"points_total"`          // tổng điểm đã kiếm (huy hiệu)
}

type Device struct {
	ID         string          `json:"id"`
	KidID      string          `json:"kid_id"`
	Name       string          `json:"name"`
	Kind       string          `json:"kind"` // dien-thoai | tv | may-tinh-bang | may-tinh
	MAC        string          `json:"mac"`
	IP         string          `json:"ip"`
	Code       string          `json:"code"`                  // mã mở trang bé
	NetCut     bool            `json:"net_cut"`               // đang bị cắt mạng qua modem
	FilterCats map[string]bool `json:"filter_cats,omitempty"` // nil = theo bé
}

type Violation struct {
	At     time.Time `json:"at"`
	KidID  string    `json:"kid_id"`
	Kind   string    `json:"kind"` // qua-gio | ngoai-khung | sau-gio-ngu | co-mo-khoa
	Detail string    `json:"detail"`
}

type TimeRequest struct {
	ID     string    `json:"id"`
	KidID  string    `json:"kid_id"`
	Min    int       `json:"min"`
	Reason string    `json:"reason"`
	Status string    `json:"status"` // cho | duyet | tu-choi
	At     time.Time `json:"at"`
}

type ModemLog struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"` // cat | mo | kiem-tra | loi
	Target string    `json:"target"`
	Result string    `json:"result"`
}

type ModemConfig struct {
	IP          string `json:"ip"`
	Username    string `json:"username"`
	PasswordEnc string `json:"password_enc"`      // AES-GCM, không bao giờ trả về giao diện
	Brand       string `json:"brand"`             // cũ: viettel-zte | viettel-huawei | khac
	Profile     string `json:"profile,omitempty"` // v0.8: id hồ sơ modem trong thư viện
	AutoCut     bool   `json:"auto_cut"`          // tự cắt mạng khi hết giờ ngủ/vi phạm
}

type Store struct {
	AdminHash    string                    `json:"admin_hash"`
	PINHash      string                    `json:"pin_hash"`
	Kids         []Kid                     `json:"kids"`
	Devices      []Device                  `json:"devices"`
	UsageSec     map[string]map[string]int `json:"usage_sec"` // kidID -> ngày -> giây đã chơi
	Violations   []Violation               `json:"violations"`
	Requests     []TimeRequest             `json:"requests"`
	Modem        ModemConfig               `json:"modem"`
	WifiHistory  []WifiHistoryEntry        `json:"wifi_history,omitempty"` // v0.8 trung tâm Wi-Fi
	WifiSchedule WifiSchedule              `json:"wifi_schedule,omitempty"`
	ModemLogs    []ModemLog                `json:"modem_logs"`
	Filter       FilterConfig              `json:"filter"`
	BlockLog     []BlockEntry              `json:"block_log"`
	Scan         ScanConfig                `json:"scan"`
	NetDevices   []NetDevice               `json:"net_devices"`
	NetAlerts    []NetAlert                `json:"net_alerts"`
	Notify       NotifyConfig              `json:"notify"`
	NotifyLogs   []NotifyLog               `json:"notify_logs"`
	Tasks        []Task                    `json:"tasks"`
	TaskConfig   TaskConfig                `json:"task_config"`
	SpecialDays  []SpecialDay              `json:"special_days"`
	Parents      []ParentAccount           `json:"parents"`
	AuditLogs    []AuditLog                `json:"audit_logs"`
	Agents       []AgentDevice             `json:"agents"`
	PairCodes    []PairCode                `json:"pair_codes"`
	AgentAlerts  []AgentAlert              `json:"agent_alerts"`
	AppUsage     []AppUsageEntry           `json:"app_usage"`
	SafeZones    []SafeZone                `json:"safe_zones"`
	Guests       []GuestProfile            `json:"guests"`
	GuestLogs    []GuestLog                `json:"guest_logs"`
	GuestWifi    GuestWifi                 `json:"guest_wifi"`
	VideoRules   []VideoRule               `json:"video_rules"`
	Remote       RemoteConfig              `json:"remote"`
	LoginLogs    []LoginLog                `json:"login_logs"`
	AI           AIConfig                  `json:"ai"`
	// v0.7: bản quyền, bán hàng, cập nhật, sao lưu mã hoá.
	LicenseKey         string              `json:"license_key,omitempty"`
	TrialStart         int64               `json:"trial_start,omitempty"`
	RevokedIDs         []string            `json:"revoked_ids,omitempty"`
	RevocationIssuedAt int64               `json:"revocation_issued_at,omitempty"`
	LicensePlans       []LicensePlan       `json:"license_plans,omitempty"` // rỗng = giá gợi ý mặc định
	PurchaseInfo       map[string]string   `json:"purchase_info,omitempty"`
	Customers          []Customer          `json:"customers,omitempty"`
	IssuedKeys         []IssuedKey         `json:"issued_keys,omitempty"`
	Sales              []Sale              `json:"sales,omitempty"`
	Update             UpdateConfig        `json:"update"`
	RulesVersion       string              `json:"rules_version,omitempty"`
	ExtraFilterDomains map[string][]string `json:"extra_filter_domains,omitempty"` // từ gói quy tắc ký số
	ScheduleSuggest    []ScheduleSuggest   `json:"schedule_suggest,omitempty"`
	Backup             BackupConfig        `json:"backup"`
}

func hashSecret(s string) string {
	h := sha256.Sum256([]byte("quangdev-kids:" + s))
	return hex.EncodeToString(h[:])
}

func defaultPlan(weekend bool) DayPlan {
	if weekend {
		return DayPlan{StudyStart: "09:00", StudyEnd: "10:00", PlayStart: "08:00", PlayEnd: "21:00", LimitMin: 120, Bedtime: "21:30"}
	}
	return DayPlan{StudyStart: "17:00", StudyEnd: "19:00", PlayStart: "16:00", PlayEnd: "20:30", LimitMin: 60, Bedtime: "21:00"}
}

func defaultPlans() map[int]DayPlan {
	m := map[int]DayPlan{}
	for d := 0; d < 7; d++ {
		m[d] = defaultPlan(d == 0 || d == 6)
	}
	return m
}

func newStore() *Store {
	return &Store{
		AdminHash:  hashSecret(defaultAdminPassword),
		PINHash:    hashSecret(defaultParentPIN),
		UsageSec:   map[string]map[string]int{},
		Modem:      ModemConfig{IP: "192.168.1.1", Username: "admin", Brand: "viettel-zte"},
		Filter:     defaultFilterConfig(),
		Scan:       defaultScanConfig(),
		Notify:     defaultNotifyConfig(),
		TaskConfig: defaultTaskConfig(),
		TrialStart: time.Now().Unix(),
	}
}

type App struct {
	mu      sync.Mutex
	store   *Store
	dataDir string
	tokens  map[string]session
	// nhịp tim cuối của trang bé để cộng thời gian chơi
	lastBeat map[string]time.Time
	// tránh ghi vi phạm lặp mỗi nhịp
	lastViolation map[string]time.Time
	dns           dnsServer
	forwardFn     func(query []byte) ([]byte, error) // chỉ dùng khi kiểm thử
	scan          scanRuntime
	scanProbeFn   func(ip string) probeResult // chỉ dùng khi kiểm thử
	loginFails    map[string][]time.Time      // khoá đăng nhập sai nhiều lần (v0.6)
	loginLocked   map[string]time.Time
	geminiFn      func(key, model, prompt string) (string, error) // chỉ dùng khi kiểm thử
}

func dataDir() string {
	if d := os.Getenv("QUANGDEV_KIDS_DATA"); d != "" {
		return d
	}
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Join(filepath.Dir(exe), "data")
		if os.MkdirAll(dir, 0o755) == nil {
			probe := filepath.Join(dir, ".probe")
			if os.WriteFile(probe, []byte("1"), 0o644) == nil {
				os.Remove(probe)
				return dir
			}
		}
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".quangdev-kids")
	os.MkdirAll(dir, 0o755)
	return dir
}

func loadApp(dir string) (*App, error) {
	os.MkdirAll(dir, 0o755)
	a := &App{dataDir: dir, tokens: map[string]session{}, lastBeat: map[string]time.Time{}, lastViolation: map[string]time.Time{}, loginFails: map[string][]time.Time{}, loginLocked: map[string]time.Time{}}
	raw, err := os.ReadFile(filepath.Join(dir, "kids.json"))
	if err != nil {
		a.store = newStore()
		return a, a.saveLocked()
	}
	var s Store
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s.UsageSec == nil {
		s.UsageSec = map[string]map[string]int{}
	}
	if s.Filter.Port == 0 { // dữ liệu v0.1 chưa có cấu hình lọc
		s.Filter = defaultFilterConfig()
	}
	if s.Scan.IntervalMin == 0 { // dữ liệu trước v0.3 chưa có cấu hình quét
		s.Scan = defaultScanConfig()
	}
	if s.Notify.Events == nil { // dữ liệu trước v0.4
		s.Notify = defaultNotifyConfig()
	}
	if s.TaskConfig.PointsPer15Min == 0 {
		s.TaskConfig = defaultTaskConfig()
	}
	a.store = &s
	if a.store.TrialStart == 0 { // v0.7: bắt đầu dùng thử 30 ngày từ lần chạy đầu bản này
		a.store.TrialStart = time.Now().Unix()
		a.saveLocked()
	}
	return a, nil
}

func (a *App) saveLocked() error {
	raw, err := json.MarshalIndent(a.store, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(a.dataDir, "kids.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(a.dataDir, "kids.json"))
}

func randID(prefix string) string {
	b := make([]byte, 6)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func randCode() string {
	const letters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	rand.Read(b)
	var sb strings.Builder
	for _, c := range b {
		sb.WriteByte(letters[int(c)%len(letters)])
	}
	return sb.String()
}

var macRe = regexp.MustCompile(`^([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}$`)

func normalizeMAC(mac string) (string, error) {
	mac = strings.TrimSpace(mac)
	if mac == "" {
		return "", nil
	}
	if !macRe.MatchString(mac) {
		return "", fmt.Errorf("địa chỉ MAC không đúng dạng, ví dụ AA:BB:CC:DD:EE:FF")
	}
	return strings.ToUpper(strings.ReplaceAll(mac, "-", ":")), nil
}

func (a *App) kidByID(id string) *Kid {
	for i := range a.store.Kids {
		if a.store.Kids[i].ID == id {
			return &a.store.Kids[i]
		}
	}
	return nil
}

func (a *App) deviceByCode(code string) *Device {
	for i := range a.store.Devices {
		if strings.EqualFold(a.store.Devices[i].Code, code) {
			return &a.store.Devices[i]
		}
	}
	return nil
}

func parseHM(s string) (int, bool) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

type KidState struct {
	KidID        string  `json:"kid_id"`
	Locked       bool    `json:"locked"`
	LockReason   string  `json:"lock_reason"`
	Plan         DayPlan `json:"plan"`
	UsedMin      int     `json:"used_min"`
	LimitMin     int     `json:"limit_min"`
	RemainMin    int     `json:"remain_min"`
	RemainSec    int     `json:"remain_sec"`
	InPlayWindow bool    `json:"in_play_window"`
	Reminders    []int   `json:"reminders"` // mốc nhắc phút: 15/5/1
	SpecialDay   string  `json:"special_day,omitempty"`
}

// evaluate tính trạng thái của bé tại thời điểm now. Hàm thuần để test.
func (a *App) evaluate(kid *Kid, now time.Time) KidState {
	plan := kid.Plans[int(now.Weekday())]
	day := now.Format("2006-01-02")
	special := a.specialDayFor(kid.ID, day)
	if special != nil {
		plan = applySpecialDay(plan, special)
	}
	// Giờ không màn hình xét riêng mọi sự kiện trong ngày, không ghi đè kế hoạch.
	noScreen := a.noScreenNow(kid.ID, day, now)
	usedSec := a.store.UsageSec[kid.ID][day]
	limitMin := plan.LimitMin + kid.BonusMin[day]
	remainSec := limitMin*60 - usedSec
	if remainSec < 0 {
		remainSec = 0
	}
	nowMin := now.Hour()*60 + now.Minute()
	playStart, ok1 := parseHM(plan.PlayStart)
	playEnd, ok2 := parseHM(plan.PlayEnd)
	bed, ok3 := parseHM(plan.Bedtime)
	inWindow := ok1 && ok2 && nowMin >= playStart && nowMin < playEnd
	st := KidState{
		KidID: kid.ID, Plan: plan, UsedMin: usedSec / 60, LimitMin: limitMin,
		RemainSec: remainSec, RemainMin: remainSec / 60, InPlayWindow: inWindow,
		Reminders: []int{15, 5, 1},
	}
	if special != nil {
		st.SpecialDay = special.Name
	}
	switch {
	case noScreen != "":
		st.Locked = true
		st.LockReason = "Giờ không màn hình: " + noScreen
	case kid.Locked:
		st.Locked = true
		st.LockReason = "Bố mẹ đã khóa thiết bị" + noteSuffix(kid.LockNote)
	case ok3 && nowMin >= bed:
		st.Locked = true
		st.LockReason = "Đã đến giờ đi ngủ (" + plan.Bedtime + ")"
	case !inWindow:
		st.Locked = true
		st.LockReason = "Ngoài khung giờ được chơi (" + plan.PlayStart + "–" + plan.PlayEnd + ")"
	case remainSec <= 0:
		st.Locked = true
		st.LockReason = "Đã hết thời gian chơi hôm nay"
	}
	return st
}

func noteSuffix(note string) string {
	if strings.TrimSpace(note) == "" {
		return ""
	}
	return ": " + note
}

// recordViolation ghi vi phạm, chống lặp trong 10 phút cho cùng bé + loại.
func (a *App) recordViolation(kidID, kind, detail string, now time.Time) {
	key := kidID + "|" + kind
	if last, ok := a.lastViolation[key]; ok && now.Sub(last) < 10*time.Minute {
		return
	}
	a.lastViolation[key] = now
	a.store.Violations = append(a.store.Violations, Violation{At: now, KidID: kidID, Kind: kind, Detail: detail})
	a.notifyEvent("vi-pham", "⚠️ Bé vi phạm", a.kidName(kidID)+": "+detail)
	if len(a.store.Violations) > 1000 {
		a.store.Violations = a.store.Violations[len(a.store.Violations)-1000:]
	}
}

// heartbeat: trang bé báo còn đang mở; cộng thời gian nếu đang được chơi.
func (a *App) heartbeat(dev *Device, now time.Time) KidState {
	kid := a.kidByID(dev.KidID)
	if kid == nil {
		return KidState{Locked: true, LockReason: "Thiết bị chưa gắn với bé nào"}
	}
	st := a.evaluate(kid, now)
	if last, ok := a.lastBeat[dev.ID]; ok {
		delta := int(now.Sub(last).Seconds())
		if delta > 0 && delta <= 120 && !st.Locked {
			day := now.Format("2006-01-02")
			if a.store.UsageSec[kid.ID] == nil {
				a.store.UsageSec[kid.ID] = map[string]int{}
			}
			a.store.UsageSec[kid.ID][day] += delta
			st = a.evaluate(kid, now)
		}
	}
	a.lastBeat[dev.ID] = now
	if st.Locked {
		kind := "ngoai-khung"
		switch {
		case strings.Contains(st.LockReason, "hết thời gian"):
			kind = "qua-gio"
		case strings.Contains(st.LockReason, "đi ngủ"):
			kind = "sau-gio-ngu"
		}
		if !kid.Locked {
			a.recordViolation(kid.ID, kind, st.LockReason, now)
		}
	}
	return st
}

func (a *App) weekReport(kidID string, now time.Time) []map[string]any {
	out := []map[string]any{}
	for i := 6; i >= 0; i-- {
		d := now.AddDate(0, 0, -i)
		day := d.Format("2006-01-02")
		out = append(out, map[string]any{
			"day": day, "used_min": a.store.UsageSec[kidID][day] / 60,
		})
	}
	return out
}

func sortViolations(v []Violation) {
	sort.Slice(v, func(i, j int) bool { return v[i].At.After(v[j].At) })
}

// --- Mã hoá mật khẩu modem khi lưu (AES-GCM, khoá riêng trong thư mục dữ liệu) ---

func (a *App) modemKey() ([]byte, error) {
	path := filepath.Join(a.dataDir, "modem.key")
	if raw, err := os.ReadFile(path); err == nil && len(raw) == 32 {
		return raw, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func (a *App) encryptModemPassword(pw string) (string, error) {
	key, err := a.modemKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	ct := gcm.Seal(nonce, nonce, []byte(pw), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func (a *App) decryptModemPassword(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	key, err := a.modemKey()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("dữ liệu mã hoá hỏng")
	}
	pt, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	return string(pt), err
}
