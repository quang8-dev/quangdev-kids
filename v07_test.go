package main

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testAppV07(t *testing.T) *App {
	t.Helper()
	a, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestTrialGraceLocked(t *testing.T) {
	start := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	plans := defaultLicensePlans
	st := evaluateLicense(start.AddDate(0, 0, 10), start, nil, "QDK-A", nil, plans)
	if st.State != stateTrial || !st.CanManage || st.DaysLeft != 20 {
		t.Fatalf("trial: %+v", st)
	}
	st = evaluateLicense(start.AddDate(0, 0, 32), start, nil, "QDK-A", nil, plans)
	if st.State != stateGrace || !st.CanManage {
		t.Fatalf("grace: %+v", st)
	}
	st = evaluateLicense(start.AddDate(0, 0, 40), start, nil, "QDK-A", nil, plans)
	if st.State != stateLocked || st.CanManage {
		t.Fatalf("locked: %+v", st)
	}
	if !strings.Contains(st.Message, "mã PIN") {
		t.Fatalf("thông báo khóa phải nói PIN vẫn mở được: %s", st.Message)
	}
}

func TestLicenseKeyMachineAndExpiry(t *testing.T) {
	priv, _, err := unlockAdminKey(defaultAdminPassword)
	if err != nil {
		t.Fatalf("mở khóa DEV bằng mật khẩu quy ước: %v", err)
	}
	if _, _, err := unlockAdminKey("sai-mat-khau"); err == nil {
		t.Fatal("mật khẩu sai phải bị từ chối")
	}
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	lic := License{Version: 1, Product: "quangdev-kids", ID: newLicenseID(),
		Customer: "Khách A", Plan: "1y", MachineID: "QDK-AAAA",
		IssuedAt: now.Unix(), ExpiresAt: now.AddDate(1, 0, 0).Unix()}
	key, err := signLicense(priv, lic)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseLicense(pinnedPublicKey(), key)
	if err != nil || parsed.ID != lic.ID {
		t.Fatalf("parse key: %v %+v", err, parsed)
	}
	// File bản quyền JSON cũng đọc được.
	wrap, _ := json.Marshal(map[string]string{"key": key})
	if _, err := parseLicense(pinnedPublicKey(), string(wrap)); err != nil {
		t.Fatalf("parse file key: %v", err)
	}
	// Key bị sửa chữ ký bị từ chối.
	if _, err := parseLicense(pinnedPublicKey(), key+"x"); err == nil {
		t.Fatal("key sửa phải bị từ chối")
	}
	st := evaluateLicense(now, now, &lic, "QDK-AAAA", nil, defaultLicensePlans)
	if st.State != stateActive || !st.CanManage {
		t.Fatalf("active: %+v", st)
	}
	st = evaluateLicense(now, now, &lic, "QDK-BBBB", nil, defaultLicensePlans)
	if st.State != stateWrongMachine || st.CanManage {
		t.Fatalf("wrong machine: %+v", st)
	}
	st = evaluateLicense(now, now, &lic, "QDK-AAAA", map[string]bool{lic.ID: true}, defaultLicensePlans)
	if st.State != stateRevoked || st.CanManage {
		t.Fatalf("revoked: %+v", st)
	}
	life := lic
	life.Plan, life.ExpiresAt = "lifetime", 0
	st = evaluateLicense(now.AddDate(10, 0, 0), now, &life, "QDK-AAAA", nil, defaultLicensePlans)
	if st.State != stateActive || st.DaysLeft != -1 {
		t.Fatalf("lifetime: %+v", st)
	}
}

func adminTokenV07(t *testing.T, a *App) string {
	t.Helper()
	tok := randID("tok-")
	a.tokens[tok] = session{Username: "admin", Name: "Quản trị gốc", Role: "quan-tri"}
	return tok
}

func postJSONV07(t *testing.T, a *App, path, tok string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	req.Header.Set("X-Token", tok)
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestIssueActivateTransferOnceRevoke(t *testing.T) {
	a := testAppV07(t)
	tok := adminTokenV07(t, a)
	code, out := postJSONV07(t, a, "/api/license/issue", tok, map[string]any{
		"Password": defaultAdminPassword, "Customer": "Khách B",
		"Plan": "6m", "MachineID": machineID(), "RecordSale": true,
	})
	if code != 200 || out["key"] == "" {
		t.Fatalf("issue: %d %+v", code, out)
	}
	if !strings.Contains(out["warning"].(string), "DEV") {
		t.Fatalf("cấp key DEV phải cảnh báo đổi khóa: %+v", out)
	}
	key := out["key"].(string)
	licID := out["license_id"].(string)
	if len(a.store.Sales) != 1 || a.store.Sales[0].AmountVND != 150000 {
		t.Fatalf("doanh thu ghi kèm cấp key: %+v", a.store.Sales)
	}
	code, out = postJSONV07(t, a, "/api/license/activate", tok, map[string]any{"Key": key})
	if code != 200 {
		t.Fatalf("activate: %d %+v", code, out)
	}
	if st := a.licenseStatus(time.Now()); st.State != stateActive || st.Plan != "6m" {
		t.Fatalf("sau kích hoạt: %+v", st)
	}
	// Chuyển máy một lần.
	code, out = postJSONV07(t, a, "/api/license/transfer", tok, map[string]any{
		"Password": defaultAdminPassword, "LicenseID": licID, "NewMachineID": "QDK-NEW1",
	})
	if code != 200 || out["key"] == "" {
		t.Fatalf("transfer: %d %+v", code, out)
	}
	newID := out["license_id"].(string)
	// Key cũ bị thu hồi trong danh sách.
	found := false
	for _, id := range a.store.RevokedIDs {
		if id == licID {
			found = true
		}
	}
	if !found {
		t.Fatal("key cũ phải vào danh sách thu hồi sau chuyển máy")
	}
	// Chuyển lần hai từ key cũ bị chặn.
	code, _ = postJSONV07(t, a, "/api/license/transfer", tok, map[string]any{
		"Password": defaultAdminPassword, "LicenseID": licID, "NewMachineID": "QDK-NEW2",
	})
	if code != 400 {
		t.Fatalf("chuyển máy lần hai phải bị chặn, nhận %d", code)
	}
	// Thu hồi key mới + xuất/nạp danh sách thu hồi ký số.
	code, _ = postJSONV07(t, a, "/api/license/revoke", tok, map[string]any{"LicenseID": newID})
	if code != 200 {
		t.Fatalf("revoke: %d", code)
	}
	priv, _, _ := unlockAdminKey(defaultAdminPassword)
	sr, err := signRevocation(priv, RevocationList{Version: 1, Product: "quangdev-kids",
		IssuedAt: time.Now().Unix(), RevokedIDs: []string{"QDK-XXX"}})
	if err != nil {
		t.Fatal(err)
	}
	b := testAppV07(t)
	if added, err := b.applyRevocation(sr); err != nil || added != 1 {
		t.Fatalf("apply revocation: %d %v", added, err)
	}
	sr.Signature = sr.Signature[:len(sr.Signature)-2] + "xx"
	if _, err := b.applyRevocation(sr); err == nil {
		t.Fatal("danh sách thu hồi sai chữ ký phải bị từ chối")
	}
}

func TestExpiredLocksManagementNotChildPIN(t *testing.T) {
	a := testAppV07(t)
	tok := adminTokenV07(t, a)
	a.store.TrialStart = time.Now().AddDate(0, 0, -60).Unix() // hết thử + ân hạn
	a.store.Kids = append(a.store.Kids, Kid{ID: "kid-1", Name: "Bé", Plans: defaultPlans(),
		BonusMin: map[string]int{}, Locked: true})
	a.store.Devices = append(a.store.Devices, Device{ID: "dev-1", KidID: "kid-1", Name: "TV", Code: "ABC123"})
	// API quản lý ghi bị khóa 402.
	code, out := postJSONV07(t, a, "/api/kid", tok, map[string]any{"Name": "Bé 2"})
	if code != 402 {
		t.Fatalf("hết hạn phải khóa quản lý, nhận %d %+v", code, out)
	}
	// Kích hoạt/sao lưu vẫn được phép (không 402).
	code, _ = postJSONV07(t, a, "/api/license/activate", tok, map[string]any{"Key": "sai"})
	if code == 402 {
		t.Fatal("kích hoạt key phải được phép khi hết hạn")
	}
	// Trang bé hiện thông báo hết hạn; PIN đúng vẫn mở khóa.
	req := httptest.NewRequest(http.MethodGet, "/api/child?code=ABC123", nil)
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	var child map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &child)
	if child["license_notice"] == "" || child["license_notice"] == nil {
		t.Fatalf("trang bé phải hiện thông báo hết hạn: %+v", child)
	}
	code, out = postJSONV07(t, a, "/api/child/unlock", "", map[string]any{"Code": "ABC123", "PIN": defaultParentPIN})
	if code != 200 {
		t.Fatalf("PIN bố mẹ vẫn mở khóa khi hết hạn: %d %+v", code, out)
	}
	if a.store.Kids[0].Locked {
		t.Fatal("PIN đúng phải mở khóa tay của bé")
	}
}

func TestRulesPackSigned(t *testing.T) {
	a := testAppV07(t)
	priv, _, _ := unlockAdminKey(defaultAdminPassword)
	sp, err := signRulesPack(priv, RulesPack{
		Version: "1.1.0", ReleasedAt: "2026-12-27",
		Categories:  map[string][]string{"game": {"trang-game-moi.example.com"}},
		Suggestions: []ScheduleSuggest{{AgeFrom: 6, AgeTo: 9, LimitMin: 45, Bedtime: "21:00"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	added, err := a.applyRulesPack(sp)
	if err != nil || added != 1 || a.store.RulesVersion != "1.1.0" {
		t.Fatalf("apply rules: %d %v", added, err)
	}
	kid := &Kid{FilterCats: map[string]bool{"game": true}}
	d := a.decideFilter("choi.trang-game-moi.example.com", kid, nil)
	if !d.Blocked {
		t.Fatalf("tên miền gói quy tắc phải bị chặn: %+v", d)
	}
	sp.Pack.Categories["game"] = append(sp.Pack.Categories["game"], "gia-mao.example.com")
	if _, err := a.applyRulesPack(sp); err == nil {
		t.Fatal("gói quy tắc bị sửa phải bị từ chối")
	}
	// Khóa khác ký cũng bị từ chối.
	_, otherPriv, _ := ed25519.GenerateKey(strings.NewReader(strings.Repeat("x", 64)))
	sp2, _ := signRulesPack(otherPriv, RulesPack{Version: "9.9.9",
		Categories: map[string][]string{"game": {"x.example.com"}}})
	if _, err := a.applyRulesPack(sp2); err == nil {
		t.Fatal("gói ký bằng khóa lạ phải bị từ chối")
	}
}

func TestEncryptedBackupRoundTrip(t *testing.T) {
	a := testAppV07(t)
	a.store.Kids = append(a.store.Kids, Kid{ID: "kid-1", Name: "Bé An", Plans: defaultPlans()})
	raw, err := encryptBackup(a.store, "mat-khau-bo-me", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "Bé An") {
		t.Fatal("file sao lưu mã hoá không được lộ nội dung rõ")
	}
	if _, err := decryptBackup(raw, "sai-mat-khau"); err == nil {
		t.Fatal("sai mật khẩu sao lưu phải bị từ chối")
	}
	s, err := decryptBackup(raw, "mat-khau-bo-me")
	if err != nil || len(s.Kids) != 1 || s.Kids[0].Name != "Bé An" {
		t.Fatalf("khôi phục: %v %+v", err, s)
	}
	if _, err := encryptBackup(a.store, "ngan", time.Now()); err == nil {
		t.Fatal("mật khẩu sao lưu quá ngắn phải bị từ chối")
	}
	now := time.Now()
	if !backupDue(BackupConfig{RemindDays: 7}, now) {
		t.Fatal("chưa sao lưu + có nhắc = đến hạn")
	}
	if backupDue(BackupConfig{RemindDays: 7, LastBackupAt: now.AddDate(0, 0, -3).Unix()}, now) {
		t.Fatal("sao lưu 3 ngày trước, nhắc 7 ngày = chưa đến hạn")
	}
	if backupDue(BackupConfig{RemindDays: 0}, now) {
		t.Fatal("tắt nhắc thì không đến hạn")
	}
}

func TestUpdateCheckWithSampleServer(t *testing.T) {
	a := testAppV07(t)
	if _, err := a.runUpdateCheck(time.Now()); err == nil {
		t.Fatal("URL trống phải báo chưa điền, không gọi mạng")
	}
	priv, _, _ := unlockAdminKey(defaultAdminPassword)
	sr, _ := signRevocation(priv, RevocationList{Version: 1, Product: "quangdev-kids",
		IssuedAt: time.Now().Unix(), RevokedIDs: []string{"QDK-REV1"}})
	sp, _ := signRulesPack(priv, RulesPack{Version: "2.0.0",
		Categories: map[string][]string{"mang-xa-hoi": {"mxh-moi.example.com"}}})
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/cap-nhat.json", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(updateManifest{
			Version: "0.9.0", DownloadURL: srv.URL + "/QuangDevKids-Setup-v0.9.exe",
			Note: "Bản mới", RevocationURL: srv.URL + "/thu-hoi.json",
			RulesURL: srv.URL + "/quy-tac.json",
		})
	})
	mux.HandleFunc("/thu-hoi.json", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(sr) })
	mux.HandleFunc("/quy-tac.json", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(sp) })
	srv = httptest.NewServer(mux)
	defer srv.Close()
	a.store.Update.URL = srv.URL + "/cap-nhat.json"
	res, err := a.runUpdateCheck(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res["has_update"] != true || res["latest"] != "0.9.0" {
		t.Fatalf("update check: %+v", res)
	}
	if res["revoked_added"] != 1 || res["rules_added"] != 1 || a.store.RulesVersion != "2.0.0" {
		t.Fatalf("thu hồi + quy tắc qua URL: %+v", res)
	}
	if compareVersions("0.7.0", "0.7.0") != 0 || compareVersions("0.10.0", "0.9.9") <= 0 {
		t.Fatal("so sánh phiên bản sai")
	}
}

func TestSalesStatsAndReceipt(t *testing.T) {
	a := testAppV07(t)
	a.store.Sales = []Sale{
		{ID: "1", Customer: "A", Plan: "1y", PurchaseDate: "2026-12-01", AmountVND: 200000},
		{ID: "2", Customer: "B", Plan: "3m", PurchaseDate: "2026-12-20", AmountVND: 100000},
		{ID: "3", Customer: "C", Plan: "1y", PurchaseDate: "2027-01-05", AmountVND: 200000},
	}
	st := computeSalesStats(a.store.Sales)
	if st.TotalVND != 500000 || st.Count != 3 || st.ByPlan["1y"].Count != 2 || len(st.Months) != 2 {
		t.Fatalf("stats: %+v", st)
	}
	if formatVND(1000000) != "1.000.000 ₫" {
		t.Fatalf("formatVND: %s", formatVND(1000000))
	}
	html := a.receiptHTML(a.store.Sales[0])
	if !strings.Contains(html, "PHIẾU THU") || !strings.Contains(html, "200.000 ₫") {
		t.Fatal("phiếu thu thiếu nội dung")
	}
}
