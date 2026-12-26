package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"os"
	"strings"
	"testing"
	"time"
)

func testAppV04(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	a, err := loadApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func addKidV04(a *App, name string, age int) *Kid {
	k := Kid{ID: randID("kid-"), Name: name, Age: age, Color: "#1d4ed8",
		Plans: defaultPlans(), BonusMin: map[string]int{}}
	a.store.Kids = append(a.store.Kids, k)
	return &a.store.Kids[len(a.store.Kids)-1]
}

func TestNotifyTelegramMockServer(t *testing.T) {
	var gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()
	old := telegramAPIBase
	telegramAPIBase = srv.URL
	defer func() { telegramAPIBase = old }()

	a := testAppV04(t)
	enc, err := a.encryptModemPassword("123456:ABC-token-bi-mat")
	if err != nil {
		t.Fatal(err)
	}
	cfg := defaultNotifyConfig()
	cfg.TelegramEnabled = true
	cfg.TelegramTokenEnc = enc
	cfg.TelegramChatID = "999"
	if err := a.sendTelegram(cfg, "Xin chào bố mẹ"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotPath, "bot123456:ABC-token-bi-mat/sendMessage") {
		t.Errorf("đường dẫn bot sai: %s", gotPath)
	}
	if !strings.Contains(gotBody, `"chat_id":"999"`) || !strings.Contains(gotBody, "Xin chào") {
		t.Errorf("nội dung gửi sai: %s", gotBody)
	}
	// Token không xuất hiện trong file cấu hình dạng rõ.
	a.store.Notify = cfg
	a.saveLocked()
	raw, _ := os.ReadFile(a.dataDir + "/kids.json")
	if strings.Contains(string(raw), "ABC-token-bi-mat") {
		t.Error("token Telegram lộ trong file cấu hình")
	}
	// Sự kiện tắt thì không gửi.
	cfg.Events["vi-pham"] = false
	a.store.Notify = cfg
	a.notifyEvent("vi-pham", "x", "y") // không panic, không gửi
}

func TestNotifyEmailMockSMTP(t *testing.T) {
	var gotAddr, gotMsg string
	old := smtpSendFn
	smtpSendFn = func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
		gotAddr, gotMsg = addr, string(msg)
		return nil
	}
	defer func() { smtpSendFn = old }()
	a := testAppV04(t)
	enc, _ := a.encryptModemPassword("mat-khau-ung-dung")
	cfg := defaultNotifyConfig()
	cfg.EmailEnabled = true
	cfg.SMTPHost, cfg.SMTPPort = "smtp.gmail.com", 587
	cfg.SMTPUser, cfg.SMTPPassEnc = "bo@gmail.com", enc
	cfg.EmailTo = "me@gmail.com"
	if err := a.sendEmail(cfg, "Bé vi phạm", "Nội dung"); err != nil {
		t.Fatal(err)
	}
	if gotAddr != "smtp.gmail.com:587" || !strings.Contains(gotMsg, "To: me@gmail.com") {
		t.Errorf("email sai: %s %s", gotAddr, gotMsg)
	}
	if strings.Contains(gotMsg, "mat-khau-ung-dung") {
		t.Error("mật khẩu email lộ trong thư")
	}
}

func TestWeekReportAndSuggestions(t *testing.T) {
	a := testAppV04(t)
	k := addKidV04(a, "Bé An", 7)
	now := time.Date(2026, 12, 27, 20, 0, 0, 0, time.Local) // Chủ nhật
	monday := now.AddDate(0, 0, -6)
	a.store.UsageSec[k.ID] = map[string]int{
		monday.Format("2006-01-02"):                   120 * 60,
		now.Format("2006-01-02"):                      180 * 60,
		monday.AddDate(0, 0, -7).Format("2006-01-02"): 60 * 60,
	}
	a.store.Violations = append(a.store.Violations, Violation{At: now, KidID: k.ID, Kind: "qua-gio", Detail: "x"})
	a.store.BlockLog = append(a.store.BlockLog,
		BlockEntry{At: now, KidID: k.ID, Domain: "bad.example", Category: "Trang người lớn", Blocked: true},
		BlockEntry{At: now, KidID: k.ID, Domain: "youtube.com", Category: "Video/giải trí", Blocked: false})
	rep := a.weekReportFull(now)
	if len(rep.Kids) != 1 {
		t.Fatal("thiếu bé trong báo cáo")
	}
	kw := rep.Kids[0]
	if kw.TotalMin != 300 || kw.PrevTotalMin != 60 || kw.ChangePct != 400 {
		t.Errorf("tổng tuần sai: %+v", kw)
	}
	if kw.Violations != 1 || kw.Blocked != 1 || kw.Categories["Video/giải trí"] != 1 {
		t.Errorf("vi phạm/chặn/nhóm sai: %+v", kw)
	}
	if len(kw.Suggestions) == 0 {
		t.Error("thiếu gợi ý")
	}
	pdf := buildPDF(pdfLines(rep))
	if !strings.HasPrefix(string(pdf), "%PDF-1.4") || !strings.Contains(string(pdf), "Bao cao tuan") {
		t.Error("PDF báo cáo không đúng")
	}
}

func TestTaskPointsRedeemAndRepeat(t *testing.T) {
	a := testAppV04(t)
	k := addKidV04(a, "Bé Bình", 9)
	dev := Device{ID: randID("dev-"), KidID: k.ID, Name: "TV", Code: "ABC123"}
	a.store.Devices = append(a.store.Devices, dev)
	a.store.Tasks = append(a.store.Tasks, Task{ID: "task-1", KidID: k.ID, Title: "Quét nhà",
		Points: 20, Repeat: "hang-ngay", Due: "2026-12-27", Status: "giao"})
	srv := httptest.NewServer(a.routes())
	defer srv.Close()
	// Bé hoàn thành
	resp, err := http.Post(srv.URL+"/api/child/task-done", "application/json",
		strings.NewReader(`{"Code":"ABC123","TaskID":"task-1","Note":"con quét xong"}`))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("bé hoàn thành nhiệm vụ lỗi: %v %d", err, resp.StatusCode)
	}
	// Đăng nhập quản trị + duyệt
	tok := loginToken(t, srv.URL, "", defaultAdminPassword)
	postJSON(t, srv.URL+"/api/task/decide", tok, `{"ID":"task-1","Approve":true}`)
	a.mu.Lock()
	kid := a.kidByID(k.ID)
	if kid.Points != 20 || kid.PointsTotal != 20 {
		t.Errorf("điểm sau duyệt sai: %d/%d", kid.Points, kid.PointsTotal)
	}
	// Nhiệm vụ lặp hàng ngày được giao lại, hạn +1 ngày
	found := false
	for _, task := range a.store.Tasks {
		if task.Status == "giao" && task.Due == "2026-12-28" {
			found = true
		}
	}
	a.mu.Unlock()
	if !found {
		t.Error("nhiệm vụ lặp chưa giao lại kỳ sau")
	}
	// Đổi 15 phút = 10 điểm
	postJSON(t, srv.URL+"/api/task/redeem", tok, fmt.Sprintf(`{"KidID":%q,"Min":15}`, k.ID))
	a.mu.Lock()
	defer a.mu.Unlock()
	kid = a.kidByID(k.ID)
	if kid.Points != 10 || kid.BonusMin[time.Now().Format("2006-01-02")] != 15 {
		t.Errorf("đổi điểm sai: điểm %d bonus %v", kid.Points, kid.BonusMin)
	}
	if badgeFor(600) != "🥇 Vàng" {
		t.Error("huy hiệu sai")
	}
}

func TestSpecialDayOverridePriority(t *testing.T) {
	a := testAppV04(t)
	k := addKidV04(a, "Bé Chi", 10)
	limit15, limit180 := 15, 180
	a.store.SpecialDays = []SpecialDay{
		{ID: "1", Name: "Nghỉ lễ", Kind: "nghi-le", From: "2026-12-27", To: "2026-12-27", LimitMin: &limit180},
		{ID: "2", Name: "Thi học kỳ", Kind: "thi", KidID: k.ID, From: "2026-12-27", To: "2026-12-27", LimitMin: &limit15, Bedtime: "20:30"},
		{ID: "3", Name: "Giờ ăn tối", Kind: "an-com", From: "2026-12-27", To: "2026-12-27",
			NoScreenStart: "18:00", NoScreenEnd: "19:00", Priority: 5},
	}
	// 17:00 Chủ nhật: sự kiện riêng của bé thắng sự kiện chung -> giới hạn 15
	st := a.evaluate(k, time.Date(2026, 12, 27, 17, 0, 0, 0, time.Local))
	if st.LimitMin != 15 || st.SpecialDay != "Thi học kỳ" {
		t.Errorf("ưu tiên sự kiện riêng sai: %+v", st)
	}
	// 18:30: giờ ăn không màn hình (ưu tiên 5) khóa
	st = a.evaluate(k, time.Date(2026, 12, 27, 18, 30, 0, 0, time.Local))
	if !st.Locked || !strings.Contains(st.LockReason, "không màn hình") {
		t.Errorf("giờ ăn không màn hình chưa khóa: %+v", st)
	}
}

func TestParentRolesAndAudit(t *testing.T) {
	if roleAllowed("xem", "/api/lock") || !roleAllowed("xem", "/api/state") {
		t.Error("quyền xem sai")
	}
	if !roleAllowed("duyet", "/api/lock") || roleAllowed("duyet", "/api/kid") {
		t.Error("quyền duyệt sai")
	}
	if !roleAllowed("quan-tri", "/api/kid") {
		t.Error("quyền quản trị sai")
	}
	a := testAppV04(t)
	k := addKidV04(a, "Bé Dũng", 8)
	a.store.Parents = append(a.store.Parents, ParentAccount{
		ID: "par-1", Username: "ba", Name: "Bà ngoại", Role: "xem", PassHash: hashSecret("123456")})
	srv := httptest.NewServer(a.routes())
	defer srv.Close()
	tok := loginToken(t, srv.URL, "ba", "123456")
	// Chỉ xem: khóa bị từ chối 401
	resp := postJSONStatus(t, srv.URL+"/api/lock", tok, fmt.Sprintf(`{"KidID":%q,"Lock":true}`, k.ID))
	if resp != 401 {
		t.Errorf("vai trò xem vẫn khóa được, mã %d", resp)
	}
	// Quản trị gốc khóa được + ghi nhật ký
	adminTok := loginToken(t, srv.URL, "", defaultAdminPassword)
	postJSON(t, srv.URL+"/api/lock", adminTok, fmt.Sprintf(`{"KidID":%q,"Lock":true}`, k.ID))
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.kidByID(k.ID).Locked {
		t.Error("quản trị khóa không thành công")
	}
	found := false
	for _, l := range a.store.AuditLogs {
		if l.Action == "khoa" && l.Who == "Quản trị gốc" {
			found = true
		}
	}
	if !found {
		t.Error("thiếu nhật ký thao tác khóa")
	}
}

func loginToken(t *testing.T, base, username, password string) string {
	t.Helper()
	body := fmt.Sprintf(`{"Username":%q,"Password":%q}`, username, password)
	resp, err := http.Post(base+"/api/login", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&out)
	if out.Token == "" {
		t.Fatalf("đăng nhập thất bại cho %q", username)
	}
	return out.Token
}

func postJSON(t *testing.T, url, token, body string) {
	t.Helper()
	if code := postJSONStatus(t, url, token, body); code != 200 {
		t.Fatalf("POST %s mã %d", url, code)
	}
}

func postJSONStatus(t *testing.T, url, token, body string) int {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Token", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}
