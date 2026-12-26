package main

// v0.7 — giai đoạn cuối "làm hết luôn": bản quyền + gói cước, cập nhật
// tự động (URL Phùng tự điền, để trống mặc định — không tự đăng ký máy
// chủ), gói quy tắc lọc/lịch gợi ý ký số qua file/USB, sao lưu cấu hình
// mã hoá bằng mật khẩu bố mẹ, quản lý khách hàng/doanh thu/phiếu thu.
//
// Hết hạn qua ân hạn: khóa tính năng quản lý (needAuth chặn API ghi),
// nhưng trang bé/agent vẫn theo lịch hiện tại, mã PIN vẫn mở khóa —
// không khóa cứng thiết bị bé đang dùng dở.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"quangdev-kids/internal/qrcode"
)

// ---- Kiểu dữ liệu v0.7 ----

type Customer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Phone   string `json:"phone,omitempty"`
	Email   string `json:"email,omitempty"`
	Note    string `json:"note,omitempty"`
	Created int64  `json:"created,omitempty"`
}

type IssuedKey struct {
	LicenseID   string `json:"license_id"`
	CustomerID  string `json:"customer_id,omitempty"`
	Customer    string `json:"customer"`
	Plan        string `json:"plan"`
	MachineID   string `json:"machine_id"`
	Key         string `json:"key"` // giữ kín như mật khẩu, chỉ lưu local
	IssuedAt    int64  `json:"issued_at"`
	ExpiresAt   int64  `json:"expires_at"` // 0 = vĩnh viễn
	Revoked     bool   `json:"revoked,omitempty"`
	Transferred bool   `json:"transferred,omitempty"` // đã chuyển máy (chỉ một lần)
	TransferOf  string `json:"transfer_of,omitempty"`
}

type Sale struct {
	ID           string `json:"id"`
	CustomerID   string `json:"customer_id,omitempty"`
	Customer     string `json:"customer"`
	Plan         string `json:"plan"`
	PurchaseDate string `json:"purchase_date"` // YYYY-MM-DD
	ExpiryDate   string `json:"expiry_date,omitempty"`
	AmountVND    int64  `json:"amount_vnd"`
	Note         string `json:"note,omitempty"`
	LicenseID    string `json:"license_id,omitempty"`
}

type UpdateConfig struct {
	URL           string `json:"url,omitempty"` // URL manifest cập nhật, để trống = không gọi mạng
	AutoCheck     bool   `json:"auto_check"`
	LastCheckAt   int64  `json:"last_check_at,omitempty"`
	LatestVersion string `json:"latest_version,omitempty"`
	DownloadURL   string `json:"download_url,omitempty"`
	Note          string `json:"note,omitempty"`
	LastError     string `json:"last_error,omitempty"`
}

type ScheduleSuggest struct {
	AgeFrom  int    `json:"age_from"`
	AgeTo    int    `json:"age_to"`
	LimitMin int    `json:"limit_min"`
	Bedtime  string `json:"bedtime"`
	Note     string `json:"note,omitempty"`
}

type BackupConfig struct {
	RemindDays   int   `json:"remind_days,omitempty"` // 0 = không nhắc
	LastBackupAt int64 `json:"last_backup_at,omitempty"`
}

// ---- Gói quy tắc lọc/lịch gợi ý ký số ----

type RulesPack struct {
	Loai        string              `json:"loai"` // "quangdev-kids-quy-tac"
	Version     string              `json:"version"`
	ReleasedAt  string              `json:"released_at"`
	Note        string              `json:"note,omitempty"`
	Categories  map[string][]string `json:"categories"` // mã nhóm -> tên miền bổ sung
	Suggestions []ScheduleSuggest   `json:"suggestions,omitempty"`
}

type SignedRulesPack struct {
	Pack      RulesPack `json:"pack"`
	Signature string    `json:"signature"`
}

func signRulesPack(priv ed25519.PrivateKey, pack RulesPack) (SignedRulesPack, error) {
	if pack.Loai == "" {
		pack.Loai = "quangdev-kids-quy-tac"
	}
	b, err := json.Marshal(pack)
	if err != nil {
		return SignedRulesPack{}, err
	}
	return SignedRulesPack{Pack: pack, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, b))}, nil
}

func verifyRulesPack(pub ed25519.PublicKey, sp SignedRulesPack) error {
	if sp.Pack.Loai != "quangdev-kids-quy-tac" {
		return errors.New("file này không phải gói quy tắc QuangDev Kids")
	}
	if strings.TrimSpace(sp.Pack.Version) == "" {
		return errors.New("gói quy tắc thiếu phiên bản")
	}
	b, err := json.Marshal(sp.Pack)
	if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(sp.Signature)
	if err != nil {
		return errors.New("gói quy tắc bị hỏng (phần chữ ký)")
	}
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, b, sig) {
		return errors.New("chữ ký gói quy tắc không hợp lệ — gói có thể đã bị sửa, phần mềm từ chối nạp")
	}
	for catID := range sp.Pack.Categories {
		if categoryByID(catID) == nil {
			return fmt.Errorf("gói quy tắc chứa nhóm không rõ %q", catID)
		}
	}
	return nil
}

// applyRulesPack gộp tên miền bổ sung theo nhóm (không xoá quy tắc bố mẹ
// tự thêm), thay lịch gợi ý, ghi phiên bản quy tắc.
func (a *App) applyRulesPack(sp SignedRulesPack) (added int, err error) {
	if err := verifyRulesPack(pinnedPublicKey(), sp); err != nil {
		return 0, err
	}
	if a.store.ExtraFilterDomains == nil {
		a.store.ExtraFilterDomains = map[string][]string{}
	}
	for catID, domains := range sp.Pack.Categories {
		seen := map[string]bool{}
		for _, d := range a.store.ExtraFilterDomains[catID] {
			seen[d] = true
		}
		for _, raw := range domains {
			d, err := normalizeDomain(raw)
			if err != nil || d == "" || seen[d] {
				continue
			}
			a.store.ExtraFilterDomains[catID] = append(a.store.ExtraFilterDomains[catID], d)
			seen[d] = true
			added++
		}
		sort.Strings(a.store.ExtraFilterDomains[catID])
	}
	if len(sp.Pack.Suggestions) > 0 {
		a.store.ScheduleSuggest = sp.Pack.Suggestions
	}
	a.store.RulesVersion = sp.Pack.Version
	return added, nil
}

// ---- Sao lưu mã hoá bằng mật khẩu bố mẹ ----

type backupEnvelope struct {
	Loai       string `json:"loai"` // "quangdev-kids-backup"
	Version    int    `json:"v"`
	CreatedAt  int64  `json:"created_at"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
	Iterations int    `json:"iterations"`
}

func encryptBackup(store *Store, password string, now time.Time) ([]byte, error) {
	if len(password) < 6 {
		return nil, errors.New("mật khẩu sao lưu cần ít nhất 6 ký tự")
	}
	plain, err := json.Marshal(store)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	env := backupEnvelope{
		Loai: "quangdev-kids-backup", Version: 1, CreatedAt: now.Unix(),
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(gcm.Seal(nil, nonce, plain, nil)),
		Iterations: pbkdf2Iterations,
	}
	return json.MarshalIndent(env, "", "  ")
}

func decryptBackup(data []byte, password string) (*Store, error) {
	var env backupEnvelope
	if err := json.Unmarshal(data, &env); err != nil || env.Loai != "quangdev-kids-backup" {
		return nil, errors.New("file sao lưu không đúng định dạng QuangDev Kids")
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil {
		return nil, errors.New("file sao lưu bị hỏng")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, errors.New("file sao lưu bị hỏng")
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, errors.New("file sao lưu bị hỏng")
	}
	iter := env.Iterations
	if iter <= 0 {
		iter = pbkdf2Iterations
	}
	key := pbkdf2SHA256([]byte(password), salt, iter, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, errors.New("mật khẩu sao lưu không đúng")
	}
	var s Store
	if err := json.Unmarshal(plain, &s); err != nil {
		return nil, errors.New("nội dung sao lưu không đọc được")
	}
	return &s, nil
}

// backupDue: đến hạn nhắc sao lưu định kỳ chưa.
func backupDue(cfg BackupConfig, now time.Time) bool {
	if cfg.RemindDays <= 0 {
		return false
	}
	if cfg.LastBackupAt == 0 {
		return true
	}
	return now.Sub(time.Unix(cfg.LastBackupAt, 0)) >= time.Duration(cfg.RemindDays)*24*time.Hour
}

// ---- So sánh phiên bản + kiểm tra cập nhật ----

func compareVersions(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

type updateManifest struct {
	Version       string `json:"version"`
	DownloadURL   string `json:"download_url,omitempty"`
	Note          string `json:"note,omitempty"`
	ReleasedAt    string `json:"released_at,omitempty"`
	RevocationURL string `json:"revocation_url,omitempty"`
	RulesURL      string `json:"rules_url,omitempty"`
}

var updateHTTPClient = &http.Client{Timeout: 15 * time.Second}

func fetchJSON(url string, v any) error {
	resp, err := updateHTTPClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("máy chủ cập nhật trả mã %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// runUpdateCheck kiểm tra bản mới qua URL bố mẹ/Phùng tự điền. URL trống
// = không gọi mạng. Danh sách thu hồi trong manifest được áp dụng luôn,
// gói quy tắc ký số được nạp sau khi xác minh chữ ký.
func (a *App) runUpdateCheck(now time.Time) (map[string]any, error) {
	url := strings.TrimSpace(a.store.Update.URL)
	if url == "" {
		return nil, errors.New("chưa điền URL cập nhật — phần mềm không tự đăng ký máy chủ; điền URL manifest của Phùng hoặc dùng file/USB")
	}
	var man updateManifest
	if err := fetchJSON(url, &man); err != nil {
		a.store.Update.LastCheckAt = now.Unix()
		a.store.Update.LastError = err.Error()
		a.saveLocked()
		return nil, fmt.Errorf("không kiểm tra được cập nhật: %w", err)
	}
	a.store.Update.LastCheckAt = now.Unix()
	a.store.Update.LastError = ""
	a.store.Update.LatestVersion = man.Version
	a.store.Update.DownloadURL = man.DownloadURL
	a.store.Update.Note = man.Note
	result := map[string]any{
		"current": version, "latest": man.Version,
		"has_update":   compareVersions(man.Version, version) > 0,
		"download_url": man.DownloadURL, "note": man.Note,
	}
	if man.RevocationURL != "" {
		var sr SignedRevocation
		if err := fetchJSON(man.RevocationURL, &sr); err == nil {
			if added, err := a.applyRevocation(sr); err == nil {
				result["revoked_added"] = added
			} else {
				result["revocation_error"] = err.Error()
			}
		}
	}
	if man.RulesURL != "" {
		var sp SignedRulesPack
		if err := fetchJSON(man.RulesURL, &sp); err == nil {
			if added, err := a.applyRulesPack(sp); err == nil {
				result["rules_version"] = sp.Pack.Version
				result["rules_added"] = added
			} else {
				result["rules_error"] = err.Error()
			}
		}
	}
	a.saveLocked()
	return result, nil
}

// ---- Doanh thu / phiếu thu ----

type salesStats struct {
	TotalVND int64                      `json:"total_vnd"`
	Count    int                        `json:"count"`
	ByPlan   map[string]salesStatBucket `json:"by_plan"`
	ByMonth  map[string]salesStatBucket `json:"by_month"`
	Months   []string                   `json:"months"`
}

type salesStatBucket struct {
	Count    int   `json:"count"`
	TotalVND int64 `json:"total_vnd"`
}

func computeSalesStats(sales []Sale) salesStats {
	st := salesStats{ByPlan: map[string]salesStatBucket{}, ByMonth: map[string]salesStatBucket{}}
	for _, s := range sales {
		st.Count++
		st.TotalVND += s.AmountVND
		b := st.ByPlan[s.Plan]
		b.Count++
		b.TotalVND += s.AmountVND
		st.ByPlan[s.Plan] = b
		month := s.PurchaseDate
		if len(month) > 7 {
			month = month[:7]
		}
		m := st.ByMonth[month]
		m.Count++
		m.TotalVND += s.AmountVND
		st.ByMonth[month] = m
	}
	for m := range st.ByMonth {
		st.Months = append(st.Months, m)
	}
	sort.Strings(st.Months)
	return st
}

func formatVND(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ".") + " ₫"
	if neg {
		out = "-" + out
	}
	return out
}

func (a *App) receiptHTML(s Sale) string {
	planName := s.Plan
	if p, ok := a.store.planByID(s.Plan); ok {
		planName = p.Name
	}
	info := a.store.purchaseInfo()
	expiry := s.ExpiryDate
	if expiry == "" {
		expiry = "Vĩnh viễn"
	}
	return fmt.Sprintf(`<!DOCTYPE html><html lang="vi"><head><meta charset="utf-8">
<title>Phiếu thu QuangDev Kids</title>
<style>body{font-family:system-ui,Arial,sans-serif;max-width:640px;margin:32px auto;color:#122c55}
h1{color:#0b1e3a}table{width:100%%;border-collapse:collapse}td{padding:8px;border-bottom:1px solid #ccc}
.total{font-size:22px;font-weight:800}@media print{button{display:none}}</style></head><body>
<h1>PHIẾU THU — QuangDev Kids</h1>
<p>Người bán: %s · Zalo %s · %s<br>Chuyển khoản: %s</p>
<table>
<tr><td>Khách hàng</td><td><b>%s</b></td></tr>
<tr><td>Gói bản quyền</td><td>%s</td></tr>
<tr><td>Ngày mua</td><td>%s</td></tr>
<tr><td>Hết hạn</td><td>%s</td></tr>
<tr><td>Mã key</td><td>%s</td></tr>
<tr><td>Ghi chú</td><td>%s</td></tr>
<tr><td class="total">Số tiền</td><td class="total">%s</td></tr>
</table>
<p>Cảm ơn quý khách đã dùng QuangDev Kids. Key gắn một máy, được chuyển máy một lần.</p>
<button onclick="window.print()">In phiếu thu</button>
</body></html>`,
		html.EscapeString(info["seller"]), html.EscapeString(info["zalo"]),
		html.EscapeString(info["email"]), html.EscapeString(info["bank"]),
		html.EscapeString(s.Customer), html.EscapeString(planName),
		html.EscapeString(s.PurchaseDate), html.EscapeString(expiry),
		html.EscapeString(s.LicenseID), html.EscapeString(s.Note),
		formatVND(s.AmountVND))
}

// renewalReminders: key/dòng bán sắp hết hạn trong 30 ngày + đã quá hạn.
func (a *App) renewalReminders(now time.Time) []map[string]any {
	out := []map[string]any{}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	linked := map[string]bool{}
	add := func(customer, plan, expiry, licenseID string) {
		exp, err := time.ParseInLocation("2006-01-02", expiry, now.Location())
		if err != nil {
			return
		}
		left := int(exp.Sub(today).Hours() / 24)
		if left > 30 {
			return
		}
		out = append(out, map[string]any{"customer": customer, "plan": plan,
			"expiry_date": expiry, "days_left": left, "license_id": licenseID})
	}
	for _, s := range a.store.Sales {
		if s.LicenseID != "" {
			linked[s.LicenseID] = true
		}
		if s.ExpiryDate != "" {
			add(s.Customer, s.Plan, s.ExpiryDate, s.LicenseID)
		}
	}
	for _, k := range a.store.IssuedKeys {
		if k.Revoked || k.ExpiresAt <= 0 || linked[k.LicenseID] {
			continue
		}
		add(k.Customer, k.Plan, time.Unix(k.ExpiresAt, 0).Format("2006-01-02"), k.LicenseID)
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["days_left"].(int) < out[j]["days_left"].(int) })
	return out
}

// autoUpdateLoop: kiểm tra cập nhật mỗi 24 giờ khi bố mẹ bật tự kiểm
// tra và đã điền URL. URL trống/tắt = không gọi mạng.
func (a *App) autoUpdateLoop() {
	for {
		a.mu.Lock()
		due := a.store.Update.AutoCheck && strings.TrimSpace(a.store.Update.URL) != "" &&
			time.Since(time.Unix(a.store.Update.LastCheckAt, 0)) >= 24*time.Hour
		if due {
			if res, err := a.runUpdateCheck(time.Now()); err == nil && res["has_update"] == true {
				a.notifyEvent("cap-nhat", "🔄 Có bản QuangDev Kids mới",
					"Bản "+fmt.Sprint(res["latest"])+" đã sẵn sàng tải. "+fmt.Sprint(res["note"]))
				a.saveLocked()
			}
		}
		a.mu.Unlock()
		time.Sleep(time.Hour)
	}
}

// ---- Endpoint bản quyền ----

func (a *App) licenseView(now time.Time) map[string]any {
	return map[string]any{
		"status":        a.licenseStatus(now),
		"plans":         a.store.licensePlans(),
		"purchase_info": a.store.purchaseInfo(),
		"customers":     a.store.Customers,
		"issued_keys":   issuedKeysView(a.store.IssuedKeys),
		"sales":         a.store.Sales,
		"sales_stats":   computeSalesStats(a.store.Sales),
		"renewals":      a.renewalReminders(now),
		"update":        a.store.Update,
		"rules_version": a.store.RulesVersion,
		"suggestions":   a.store.ScheduleSuggest,
		"backup": map[string]any{
			"remind_days":    a.store.Backup.RemindDays,
			"last_backup_at": a.store.Backup.LastBackupAt,
			"due":            backupDue(a.store.Backup, now),
		},
	}
}

// issuedKeysView không trả chuỗi key đầy đủ trong state chung; key chỉ
// hiện ngay lúc cấp/chuyển và qua nút tải/QR của quản trị.
func issuedKeysView(keys []IssuedKey) []map[string]any {
	out := []map[string]any{}
	for _, k := range keys {
		out = append(out, map[string]any{
			"license_id": k.LicenseID, "customer": k.Customer, "plan": k.Plan,
			"machine_id": k.MachineID, "issued_at": k.IssuedAt, "expires_at": k.ExpiresAt,
			"revoked": k.Revoked, "transferred": k.Transferred, "transfer_of": k.TransferOf,
		})
	}
	return out
}

func (a *App) licenseActivate(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ Key string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	lic, err := parseLicense(pinnedPublicKey(), in.Key)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	for _, id := range a.store.RevokedIDs {
		if id == lic.ID {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": "Key này đã bị thu hồi, không kích hoạt được"})
			return
		}
	}
	if lic.MachineID != machineID() {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Key gắn với máy " + lic.MachineID + ", máy này là " + machineID() + ". Key gắn một máy; liên hệ QuangDev để chuyển máy (một lần)."})
		return
	}
	a.store.LicenseKey = strings.TrimSpace(in.Key)
	if strings.HasPrefix(a.store.LicenseKey, "{") {
		var wrap struct{ Key string }
		if json.Unmarshal([]byte(a.store.LicenseKey), &wrap) == nil && wrap.Key != "" {
			a.store.LicenseKey = wrap.Key
		}
	}
	a.audit(r, "kich-hoat-ban-quyen", "Kích hoạt key "+lic.ID+" gói "+lic.Plan+" cho "+lic.Customer)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "status": a.licenseStatus(time.Now())})
}

func (a *App) findOrCreateCustomer(name, phone, email string, now time.Time) Customer {
	for _, c := range a.store.Customers {
		if strings.EqualFold(c.Name, name) && (phone == "" || c.Phone == phone) {
			return c
		}
	}
	c := Customer{ID: randID("kh-"), Name: name, Phone: phone, Email: email, Created: now.Unix()}
	a.store.Customers = append(a.store.Customers, c)
	return c
}

// licenseIssue: quản trị cấp key bằng mật khẩu quản trị (mở khóa ký DEV).
func (a *App) licenseIssue(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Password   string
		Customer   string
		Phone      string
		Email      string
		Plan       string
		MachineID  string
		AmountVND  *int64 // nil = theo bảng giá gợi ý
		RecordSale bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	priv, label, err := unlockAdminKey(in.Password)
	if err != nil {
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	plan, ok := a.store.planByID(in.Plan)
	if !ok {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Gói không hợp lệ"})
		return
	}
	customer := strings.TrimSpace(in.Customer)
	machine := strings.TrimSpace(in.MachineID)
	if customer == "" || machine == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Cần tên khách hàng và mã máy của khách"})
		return
	}
	now := time.Now()
	lic := License{
		Version: 1, Product: "quangdev-kids", ID: newLicenseID(),
		Customer: customer, Plan: plan.ID, MachineID: machine, IssuedAt: now.Unix(),
	}
	if plan.Months > 0 {
		lic.ExpiresAt = now.AddDate(0, plan.Months, 0).Unix()
	}
	key, err := signLicense(priv, lic)
	if err != nil {
		w.WriteHeader(500)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	cust := a.findOrCreateCustomer(customer, in.Phone, in.Email, now)
	a.store.IssuedKeys = append(a.store.IssuedKeys, IssuedKey{
		LicenseID: lic.ID, CustomerID: cust.ID, Customer: customer, Plan: plan.ID,
		MachineID: machine, Key: key, IssuedAt: lic.IssuedAt, ExpiresAt: lic.ExpiresAt,
	})
	amount := plan.PriceVND
	if in.AmountVND != nil {
		amount = *in.AmountVND
	}
	if in.RecordSale {
		sale := Sale{
			ID: randID("ban-"), CustomerID: cust.ID, Customer: customer, Plan: plan.ID,
			PurchaseDate: now.Format("2006-01-02"), AmountVND: amount, LicenseID: lic.ID,
		}
		if lic.ExpiresAt > 0 {
			sale.ExpiryDate = time.Unix(lic.ExpiresAt, 0).Format("2006-01-02")
		}
		a.store.Sales = append(a.store.Sales, sale)
	}
	a.audit(r, "cap-key", "Cấp key "+lic.ID+" gói "+plan.ID+" cho "+customer+" ("+label+")")
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "key": key, "license_id": lic.ID,
		"expires_at": lic.ExpiresAt, "key_label": label,
		"warning": devKeyWarning(label)})
}

func devKeyWarning(label string) string {
	if label == "PRODUCTION" {
		return ""
	}
	return "Đang dùng khóa ký DEV — bắt buộc đổi khóa chính thức (cmd/keysetup -label PRODUCTION bằng mật khẩu thật) trước khi bán; key DEV sẽ hết hiệu lực sau khi đổi khóa."
}

// licenseTransfer: chuyển key sang máy mới, chỉ một lần cho mỗi key.
func (a *App) licenseTransfer(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Password     string
		LicenseID    string
		NewMachineID string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	priv, label, err := unlockAdminKey(in.Password)
	if err != nil {
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	idx := -1
	for i, k := range a.store.IssuedKeys {
		if k.LicenseID == in.LicenseID {
			idx = i
		}
	}
	if idx < 0 {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không tìm thấy key đã cấp này"})
		return
	}
	old := a.store.IssuedKeys[idx]
	if old.Revoked {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Key đã bị thu hồi, không chuyển máy được"})
		return
	}
	if old.Transferred {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Key này đã chuyển máy một lần rồi, không chuyển thêm được"})
		return
	}
	newMachine := strings.TrimSpace(in.NewMachineID)
	if newMachine == "" || newMachine == old.MachineID {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Cần mã máy mới khác máy cũ"})
		return
	}
	now := time.Now()
	lic := License{
		Version: 1, Product: "quangdev-kids", ID: newLicenseID(),
		Customer: old.Customer, Plan: old.Plan, MachineID: newMachine,
		IssuedAt: now.Unix(), ExpiresAt: old.ExpiresAt, TransferOf: old.LicenseID,
	}
	key, err := signLicense(priv, lic)
	if err != nil {
		w.WriteHeader(500)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	a.store.IssuedKeys[idx].Transferred = true
	a.store.IssuedKeys[idx].Revoked = true
	a.store.RevokedIDs = append(a.store.RevokedIDs, old.LicenseID)
	a.store.IssuedKeys = append(a.store.IssuedKeys, IssuedKey{
		LicenseID: lic.ID, CustomerID: old.CustomerID, Customer: old.Customer,
		Plan: old.Plan, MachineID: newMachine, Key: key,
		IssuedAt: now.Unix(), ExpiresAt: old.ExpiresAt, TransferOf: old.LicenseID,
	})
	a.audit(r, "chuyen-may", "Chuyển key "+old.LicenseID+" sang máy "+newMachine+", key mới "+lic.ID)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "key": key, "license_id": lic.ID,
		"key_label": label, "warning": devKeyWarning(label),
		"note": "Xuất danh sách thu hồi ký số gửi khách/máy cũ để key cũ bị khóa hẳn."})
}

func (a *App) licenseRevoke(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ LicenseID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	found := false
	for i := range a.store.IssuedKeys {
		if a.store.IssuedKeys[i].LicenseID == in.LicenseID {
			a.store.IssuedKeys[i].Revoked = true
			found = true
		}
	}
	seen := false
	for _, id := range a.store.RevokedIDs {
		if id == in.LicenseID {
			seen = true
		}
	}
	if !seen && in.LicenseID != "" {
		a.store.RevokedIDs = append(a.store.RevokedIDs, in.LicenseID)
		found = true
	}
	if !found {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu mã key cần thu hồi"})
		return
	}
	a.audit(r, "thu-hoi-key", "Thu hồi key "+in.LicenseID)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "status": a.licenseStatus(time.Now())})
}

// licenseExportRevocation: xuất file thu hồi ký số (file/USB hoặc đặt lên
// máy chủ mẫu). Cần mật khẩu quản trị để ký.
func (a *App) licenseExportRevocation(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ Password string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	priv, _, err := unlockAdminKey(in.Password)
	if err != nil {
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	sr, err := signRevocation(priv, RevocationList{
		Version: 1, Product: "quangdev-kids",
		IssuedAt: time.Now().Unix(), RevokedIDs: append([]string{}, a.store.RevokedIDs...),
	})
	if err != nil {
		w.WriteHeader(500)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=quangdev-kids-thu-hoi.json")
	json.NewEncoder(w).Encode(sr)
}

func (a *App) licenseImportRevocation(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var sr SignedRevocation
	if err := readJSON(r, &sr); err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "File thu hồi không đúng"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	added, err := a.applyRevocation(sr)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "added": added, "status": a.licenseStatus(time.Now())})
}

func (a *App) licenseSavePlans(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Plans        []LicensePlan
		PurchaseInfo map[string]string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(in.Plans) > 0 {
		for _, p := range in.Plans {
			if p.ID == "" || p.PriceVND < 0 {
				w.WriteHeader(400)
				writeJSON(w, map[string]any{"error": "Bảng giá không hợp lệ"})
				return
			}
		}
		a.store.LicensePlans = in.Plans
	}
	if len(in.PurchaseInfo) > 0 {
		a.store.PurchaseInfo = in.PurchaseInfo
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) licenseQR(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	key := r.URL.Query().Get("key")
	if key == "" {
		// QR của key đã cấp theo mã key (chỉ quản trị xem được).
		id := r.URL.Query().Get("license_id")
		a.mu.Lock()
		for _, k := range a.store.IssuedKeys {
			if k.LicenseID == id {
				key = k.Key
			}
		}
		a.mu.Unlock()
	}
	if key == "" {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không có key để tạo QR"})
		return
	}
	png, err := qrcode.Encode(key, qrcode.Medium, 320)
	if err != nil {
		w.WriteHeader(500)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}

// ---- Endpoint khách hàng / doanh thu ----

func (a *App) saveCustomer(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in Customer
	readJSON(r, &in)
	if strings.TrimSpace(in.Name) == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu tên khách hàng"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.ID == "" {
		in.ID = randID("kh-")
		in.Created = time.Now().Unix()
		a.store.Customers = append(a.store.Customers, in)
	} else {
		for i := range a.store.Customers {
			if a.store.Customers[i].ID == in.ID {
				a.store.Customers[i] = in
			}
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "id": in.ID})
}

func (a *App) deleteCustomer(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.Customers[:0]
	for _, c := range a.store.Customers {
		if c.ID != in.ID {
			out = append(out, c)
		}
	}
	a.store.Customers = out
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) saveSale(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in Sale
	readJSON(r, &in)
	if strings.TrimSpace(in.Customer) == "" || strings.TrimSpace(in.Plan) == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Dòng bán cần khách hàng và gói"})
		return
	}
	if _, err := time.Parse("2006-01-02", in.PurchaseDate); err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Ngày mua phải dạng YYYY-MM-DD"})
		return
	}
	if in.AmountVND < 0 {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Số tiền không được âm"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.ID == "" {
		in.ID = randID("ban-")
		a.store.Sales = append(a.store.Sales, in)
	} else {
		for i := range a.store.Sales {
			if a.store.Sales[i].ID == in.ID {
				a.store.Sales[i] = in
			}
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "id": in.ID})
}

func (a *App) deleteSale(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.Sales[:0]
	for _, s := range a.store.Sales {
		if s.ID != in.ID {
			out = append(out, s)
		}
	}
	a.store.Sales = out
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) saleReceipt(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.store.Sales {
		if s.ID == id {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, a.receiptHTML(s))
			return
		}
	}
	w.WriteHeader(404)
	writeJSON(w, map[string]any{"error": "Không tìm thấy dòng bán"})
}

func (a *App) salesCSV(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=quangdev-kids-doanh-thu.csv")
	cw := csv.NewWriter(w)
	cw.Write([]string{"Ngày mua", "Khách hàng", "Gói", "Hết hạn", "Số tiền VND", "Mã key", "Ghi chú"})
	for _, s := range a.store.Sales {
		cw.Write([]string{s.PurchaseDate, s.Customer, s.Plan, s.ExpiryDate,
			strconv.FormatInt(s.AmountVND, 10), s.LicenseID, s.Note})
	}
	cw.Flush()
}

// ---- Endpoint cập nhật / gói quy tắc ----

func (a *App) updateSave(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		URL       string
		AutoCheck bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.store.Update.URL = strings.TrimSpace(in.URL)
	a.store.Update.AutoCheck = in.AutoCheck
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "update": a.store.Update})
}

func (a *App) updateCheck(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := a.runUpdateCheck(time.Now())
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, res)
}

func (a *App) rulesImport(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var sp SignedRulesPack
	if err := readJSON(r, &sp); err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "File gói quy tắc không đúng"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	added, err := a.applyRulesPack(sp)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	a.audit(r, "nap-goi-quy-tac", "Nạp gói quy tắc "+sp.Pack.Version+", thêm "+strconv.Itoa(added)+" tên miền")
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "added": added, "rules_version": a.store.RulesVersion})
}

// rulesExport: quản trị tạo gói quy tắc ký số từ tên miền bổ sung hiện
// tại + lịch gợi ý, để gửi file/USB cho khách.
func (a *App) rulesExport(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Password string
		Version  string
		Note     string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	priv, _, err := unlockAdminKey(in.Password)
	if err != nil {
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	version := strings.TrimSpace(in.Version)
	if version == "" {
		version = "1.0.0"
	}
	sp, err := signRulesPack(priv, RulesPack{
		Version: version, ReleasedAt: time.Now().Format("2006-01-02"), Note: in.Note,
		Categories: a.store.ExtraFilterDomains, Suggestions: a.store.ScheduleSuggest,
	})
	if err != nil {
		w.WriteHeader(500)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=quangdev-kids-quy-tac-"+version+".json")
	json.NewEncoder(w).Encode(sp)
}

// ---- Endpoint sao lưu mã hoá ----

func (a *App) backupEncrypted(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Password   string
		RemindDays *int
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if in.RemindDays != nil {
		a.store.Backup.RemindDays = *in.RemindDays
	}
	a.store.Backup.LastBackupAt = now.Unix()
	raw, err := encryptBackup(a.store, in.Password, now)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	a.saveLocked()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=quangdev-kids-backup-ma-hoa.json")
	w.Write(raw)
}

func (a *App) restoreEncrypted(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Password string
		Content  string // nội dung file sao lưu mã hoá
	}
	readJSON(r, &in)
	s, err := decryptBackup([]byte(in.Content), in.Password)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	normalizeRestoredStore(s)
	a.store = s
	a.saveLocked()
	a.startDNS()
	writeJSON(w, map[string]any{"ok": true, "status": a.licenseStatus(time.Now())})
}

func normalizeRestoredStore(s *Store) {
	if s.UsageSec == nil {
		s.UsageSec = map[string]map[string]int{}
	}
	if s.Filter.Port == 0 {
		s.Filter = defaultFilterConfig()
	}
	if s.Scan.IntervalMin == 0 {
		s.Scan = defaultScanConfig()
	}
	if s.Notify.Events == nil {
		s.Notify = defaultNotifyConfig()
	}
	if s.TaskConfig.PointsPer15Min == 0 {
		s.TaskConfig = defaultTaskConfig()
	}
	if s.TrialStart == 0 {
		s.TrialStart = time.Now().Unix()
	}
}
