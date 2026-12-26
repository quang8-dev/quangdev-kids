package main

// v0.4 giai đoạn 1: nhiều hồ sơ bố mẹ phân quyền + nhật ký thao tác,
// việc nhà/học bài đổi điểm, lịch theo sự kiện.
// (Thông báo: notify.go; báo cáo tuần: report.go.)

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ---------- Hồ sơ bố mẹ + phân quyền ----------

type ParentAccount struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"` // quan-tri | duyet | xem
	PassHash string `json:"pass_hash"`
}

type AuditLog struct {
	At     time.Time `json:"at"`
	Who    string    `json:"who"`
	Role   string    `json:"role"`
	Action string    `json:"action"`
	Detail string    `json:"detail"`
}

type session struct {
	UserID   string
	Username string
	Name     string
	Role     string
}

func roleLabel(role string) string {
	switch role {
	case "quan-tri":
		return "Quản trị"
	case "duyet":
		return "Duyệt"
	case "xem":
		return "Chỉ xem"
	}
	return role
}

// Quyền theo đường API: xem = chỉ đọc; duyet = đọc + khóa/duyệt;
// quan-tri = tất cả. Tài khoản gốc (mật khẩu quản trị) là quan-tri.
func roleAllowed(role, path string) bool {
	if role == "quan-tri" {
		return true
	}
	readOnly := map[string]bool{
		"/api/state": true, "/api/report/week": true,
		"/api/report/csv": true, "/api/report/pdf": true,
		"/api/filter/export": true, "/api/backup": true,
		"/api/task/photo": true, "/api/ai/ask": true,
		"/api/sale/receipt": true, "/api/sale/csv": true,
	}
	if readOnly[path] {
		return true
	}
	if role == "duyet" {
		switch path {
		case "/api/lock", "/api/request/decide", "/api/task/decide",
			"/api/modem/cut", "/api/netalert/ack", "/api/agent/command",
			"/api/agent/alert/ack":
			return true
		}
	}
	return false
}

func (a *App) sessionOf(r *http.Request) (session, bool) {
	tok := r.Header.Get("X-Token")
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.tokens[tok]
	return s, tok != "" && ok
}

// audit: gọi khi đang giữ a.mu.
func (a *App) audit(r *http.Request, action, detail string) {
	who, role := "Quản trị gốc", "quan-tri"
	if r != nil {
		tok := r.Header.Get("X-Token")
		if s, ok := a.tokens[tok]; ok {
			who, role = s.Name, s.Role
		}
	}
	a.store.AuditLogs = append(a.store.AuditLogs, AuditLog{
		At: time.Now(), Who: who, Role: role, Action: action, Detail: detail,
	})
	if len(a.store.AuditLogs) > 500 {
		a.store.AuditLogs = a.store.AuditLogs[len(a.store.AuditLogs)-500:]
	}
}

func (a *App) saveParent(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID, Username, Name, Role, Password string
	}
	if err := readJSON(r, &in); err != nil || strings.TrimSpace(in.Name) == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu tên người dùng"})
		return
	}
	if in.Role != "quan-tri" && in.Role != "duyet" && in.Role != "xem" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Vai trò phải là quan-tri, duyet hoặc xem"})
		return
	}
	username := strings.ToLower(strings.TrimSpace(in.Username))
	if username == "" || username == "admin" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Tên đăng nhập không được trống hoặc trùng admin gốc"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.store.Parents {
		p := &a.store.Parents[i]
		if p.Username == username && p.ID != in.ID {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": "Tên đăng nhập đã tồn tại"})
			return
		}
	}
	if in.ID == "" {
		if len(in.Password) < 6 {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": "Mật khẩu cần ít nhất 6 ký tự"})
			return
		}
		a.store.Parents = append(a.store.Parents, ParentAccount{
			ID: randID("par-"), Username: username, Name: in.Name, Role: in.Role,
			PassHash: hashSecret(in.Password),
		})
	} else {
		for i := range a.store.Parents {
			if a.store.Parents[i].ID == in.ID {
				a.store.Parents[i].Username = username
				a.store.Parents[i].Name = in.Name
				a.store.Parents[i].Role = in.Role
				if in.Password != "" {
					if len(in.Password) < 6 {
						w.WriteHeader(400)
						writeJSON(w, map[string]any{"error": "Mật khẩu cần ít nhất 6 ký tự"})
						return
					}
					a.store.Parents[i].PassHash = hashSecret(in.Password)
				}
			}
		}
	}
	a.audit(r, "ho-so-bo-me", "Lưu hồ sơ "+in.Name+" ("+roleLabel(in.Role)+")")
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) deleteParent(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.Parents[:0]
	for _, p := range a.store.Parents {
		if p.ID != in.ID {
			out = append(out, p)
		}
	}
	a.store.Parents = out
	a.audit(r, "ho-so-bo-me", "Xoá một hồ sơ bố mẹ")
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func parentsView(parents []ParentAccount) []map[string]any {
	out := []map[string]any{}
	for _, p := range parents {
		out = append(out, map[string]any{
			"id": p.ID, "username": p.Username, "name": p.Name, "role": p.Role,
		})
	}
	return out
}

// ---------- Việc nhà / học bài đổi điểm ----------

type TaskConfig struct {
	PointsPer15Min int `json:"points_per_15min"` // điểm đổi 15 phút chơi
}

func defaultTaskConfig() TaskConfig { return TaskConfig{PointsPer15Min: 10} }

type Task struct {
	ID        string    `json:"id"`
	KidID     string    `json:"kid_id"`
	Title     string    `json:"title"`
	Points    int       `json:"points"`
	Due       string    `json:"due"`    // 2006-01-02, trống = không hạn
	Repeat    string    `json:"repeat"` // khong | hang-ngay | hang-tuan
	Status    string    `json:"status"` // giao | cho-duyet | duyet | tu-choi
	Note      string    `json:"note"`   // ghi chú của bé khi hoàn thành
	Photo     string    `json:"photo,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	DoneAt    time.Time `json:"done_at,omitempty"`
	DecidedBy string    `json:"decided_by,omitempty"`
}

func badgeFor(total int) string {
	switch {
	case total >= 1000:
		return "🏆 Kim cương"
	case total >= 500:
		return "🥇 Vàng"
	case total >= 250:
		return "🥈 Bạc"
	case total >= 100:
		return "🥉 Đồng"
	case total >= 50:
		return "⭐ Ngôi sao nhỏ"
	}
	return "🌱 Mầm non"
}

func (a *App) saveTask(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID, KidID, Title, Due, Repeat string
		Points                        int
	}
	if err := readJSON(r, &in); err != nil || strings.TrimSpace(in.Title) == "" || in.KidID == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu tên nhiệm vụ hoặc bé"})
		return
	}
	if in.Points <= 0 {
		in.Points = 10
	}
	if in.Repeat != "hang-ngay" && in.Repeat != "hang-tuan" {
		in.Repeat = "khong"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.kidByID(in.KidID) == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Bé không tồn tại"})
		return
	}
	if in.ID == "" {
		a.store.Tasks = append(a.store.Tasks, Task{
			ID: randID("task-"), KidID: in.KidID, Title: in.Title, Points: in.Points,
			Due: in.Due, Repeat: in.Repeat, Status: "giao", CreatedAt: time.Now(),
		})
	} else {
		for i := range a.store.Tasks {
			if a.store.Tasks[i].ID == in.ID {
				t := &a.store.Tasks[i]
				t.KidID, t.Title, t.Points, t.Due, t.Repeat = in.KidID, in.Title, in.Points, in.Due, in.Repeat
			}
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) deleteTask(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.Tasks[:0]
	for _, t := range a.store.Tasks {
		if t.ID != in.ID {
			out = append(out, t)
		}
	}
	a.store.Tasks = out
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) decideTask(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID      string
		Approve bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.store.Tasks {
		t := &a.store.Tasks[i]
		if t.ID != in.ID || t.Status != "cho-duyet" {
			continue
		}
		who := "Quản trị gốc"
		if s, ok := a.tokens[r.Header.Get("X-Token")]; ok {
			who = s.Name
		}
		t.DecidedBy = who
		if in.Approve {
			t.Status = "duyet"
			if k := a.kidByID(t.KidID); k != nil {
				k.Points += t.Points
				k.PointsTotal += t.Points
			}
			a.audit(r, "duyet-nhiem-vu", a.kidName(t.KidID)+" +"+fmt.Sprint(t.Points)+" điểm: "+t.Title)
			// Nhiệm vụ lặp: giao lại kỳ tiếp theo.
			if t.Repeat == "hang-ngay" || t.Repeat == "hang-tuan" {
				days := 1
				if t.Repeat == "hang-tuan" {
					days = 7
				}
				due := ""
				if t.Due != "" {
					if d, err := time.Parse("2006-01-02", t.Due); err == nil {
						due = d.AddDate(0, 0, days).Format("2006-01-02")
					}
				}
				a.store.Tasks = append(a.store.Tasks, Task{
					ID: randID("task-"), KidID: t.KidID, Title: t.Title, Points: t.Points,
					Due: due, Repeat: t.Repeat, Status: "giao", CreatedAt: time.Now(),
				})
			}
		} else {
			t.Status = "giao" // trả lại để bé làm lại
			t.Note = ""
			a.audit(r, "tu-choi-nhiem-vu", a.kidName(t.KidID)+": "+t.Title)
		}
		break
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) redeemPoints(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		KidID string
		Min   int // 15/30/45/60
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	k := a.kidByID(in.KidID)
	if k == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không thấy bé"})
		return
	}
	if in.Min != 15 && in.Min != 30 && in.Min != 45 && in.Min != 60 {
		in.Min = 15
	}
	cost := a.store.TaskConfig.PointsPer15Min * in.Min / 15
	if k.Points < cost {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": fmt.Sprintf("Bé có %d điểm, cần %d điểm cho %d phút", k.Points, cost, in.Min)})
		return
	}
	k.Points -= cost
	if k.BonusMin == nil {
		k.BonusMin = map[string]int{}
	}
	k.BonusMin[time.Now().Format("2006-01-02")] += in.Min
	a.audit(r, "doi-diem", fmt.Sprintf("%s đổi %d điểm lấy %d phút chơi hôm nay", k.Name, cost, in.Min))
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "points_left": k.Points})
}

func (a *App) saveTaskConfig(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ PointsPer15Min int }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.PointsPer15Min > 0 {
		a.store.TaskConfig.PointsPer15Min = in.PointsPer15Min
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// Bé bấm hoàn thành nhiệm vụ (kèm ghi chú + ảnh xác nhận tuỳ chọn, lưu local).
func (a *App) childTaskDone(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code, TaskID, Note, Photo string // Photo: data URL base64, tối đa ~2MB
	}
	r.Body = http.MaxBytesReader(w, r.Body, 3<<20)
	if err := readJSON(r, &in); err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Dữ liệu quá lớn hoặc không đúng"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	dev := a.deviceByCode(in.Code)
	if dev == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Mã thiết bị không đúng"})
		return
	}
	for i := range a.store.Tasks {
		t := &a.store.Tasks[i]
		if t.ID == in.TaskID && t.KidID == dev.KidID && t.Status == "giao" {
			t.Status = "cho-duyet"
			t.Note = in.Note
			t.DoneAt = time.Now()
			if in.Photo != "" {
				if name, err := a.saveTaskPhoto(t.ID, in.Photo); err == nil {
					t.Photo = name
				}
			}
			a.notifyEvent("xin-gio", "✅ Bé hoàn thành nhiệm vụ",
				a.kidName(t.KidID)+": "+t.Title+" ("+fmt.Sprint(t.Points)+" điểm) — chờ bố mẹ duyệt")
			a.saveLocked()
			writeJSON(w, map[string]any{"ok": true})
			return
		}
	}
	w.WriteHeader(404)
	writeJSON(w, map[string]any{"error": "Không thấy nhiệm vụ"})
}

func (a *App) saveTaskPhoto(taskID, dataURL string) (string, error) {
	idx := strings.Index(dataURL, ",")
	if idx < 0 {
		return "", fmt.Errorf("ảnh không đúng dạng")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[idx+1:])
	if err != nil || len(raw) == 0 || len(raw) > 2<<20 {
		return "", fmt.Errorf("ảnh quá lớn")
	}
	ext := ".jpg"
	if strings.Contains(dataURL[:idx], "png") {
		ext = ".png"
	}
	dir := filepath.Join(a.dataDir, "photos")
	os.MkdirAll(dir, 0o755)
	name := taskID + ext
	return name, os.WriteFile(filepath.Join(dir, name), raw, 0o600)
}

func (a *App) taskPhoto(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	name := filepath.Base(r.URL.Query().Get("name"))
	if name == "." || name == "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(a.dataDir, "photos", name))
}

// ---------- Lịch theo sự kiện ----------

type SpecialDay struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`   // thi | nghi-le | hoc-them | an-com | tuy-chinh
	KidID         string `json:"kid_id"` // trống = mọi bé
	From          string `json:"from"`   // 2006-01-02
	To            string `json:"to"`
	Priority      int    `json:"priority"` // cao hơn thắng
	LimitMin      *int   `json:"limit_min,omitempty"`
	PlayStart     string `json:"play_start,omitempty"`
	PlayEnd       string `json:"play_end,omitempty"`
	Bedtime       string `json:"bedtime,omitempty"`
	NoScreenStart string `json:"no_screen_start,omitempty"` // giờ ăn không màn hình
	NoScreenEnd   string `json:"no_screen_end,omitempty"`
}

// specialDayFor: ưu tiên sự kiện riêng của bé hơn sự kiện chung,
// sau đó theo Priority cao hơn, rồi sự kiện tạo sau.
func (a *App) specialDayFor(kidID, day string) *SpecialDay {
	var best *SpecialDay
	bestScore := -1
	for i := range a.store.SpecialDays {
		s := &a.store.SpecialDays[i]
		if day < s.From || day > s.To {
			continue
		}
		if s.KidID != "" && s.KidID != kidID {
			continue
		}
		// Sự kiện chỉ có khung không màn hình không ghi đè kế hoạch.
		if s.LimitMin == nil && s.PlayStart == "" && s.PlayEnd == "" && s.Bedtime == "" {
			continue
		}
		score := s.Priority * 2
		if s.KidID == kidID {
			score++
		}
		if score >= bestScore {
			best, bestScore = s, score
		}
	}
	return best
}

func applySpecialDay(plan DayPlan, s *SpecialDay) DayPlan {
	if s.LimitMin != nil {
		plan.LimitMin = *s.LimitMin
	}
	if s.PlayStart != "" {
		plan.PlayStart = s.PlayStart
	}
	if s.PlayEnd != "" {
		plan.PlayEnd = s.PlayEnd
	}
	if s.Bedtime != "" {
		plan.Bedtime = s.Bedtime
	}
	return plan
}

func (a *App) saveSpecialDay(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in SpecialDay
	if err := readJSON(r, &in); err != nil || strings.TrimSpace(in.Name) == "" || in.From == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu tên sự kiện hoặc ngày bắt đầu"})
		return
	}
	if in.To == "" {
		in.To = in.From
	}
	if in.To < in.From {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Ngày kết thúc trước ngày bắt đầu"})
		return
	}
	// Gợi ý mặc định theo loại nếu bố mẹ không điền chi tiết.
	switch in.Kind {
	case "thi":
		if in.LimitMin == nil {
			v := 15
			in.LimitMin = &v
		}
		if in.Bedtime == "" {
			in.Bedtime = "20:30"
		}
	case "nghi-le":
		if in.LimitMin == nil {
			v := 180
			in.LimitMin = &v
		}
		if in.PlayEnd == "" {
			in.PlayEnd = "21:30"
		}
	case "an-com":
		if in.NoScreenStart == "" {
			in.NoScreenStart, in.NoScreenEnd = "18:00", "19:00"
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.ID == "" {
		in.ID = randID("day-")
		a.store.SpecialDays = append(a.store.SpecialDays, in)
	} else {
		for i := range a.store.SpecialDays {
			if a.store.SpecialDays[i].ID == in.ID {
				a.store.SpecialDays[i] = in
			}
		}
	}
	sort.Slice(a.store.SpecialDays, func(i, j int) bool {
		return a.store.SpecialDays[i].From < a.store.SpecialDays[j].From
	})
	a.audit(r, "lich-su-kien", "Lưu sự kiện "+in.Name+" ("+in.From+" → "+in.To+")")
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "id": in.ID})
}

func (a *App) deleteSpecialDay(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.SpecialDays[:0]
	for _, s := range a.store.SpecialDays {
		if s.ID != in.ID {
			out = append(out, s)
		}
	}
	a.store.SpecialDays = out
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// noScreenNow trả tên sự kiện không màn hình đang diễn ra (nếu có).
func (a *App) noScreenNow(kidID, day string, now time.Time) string {
	nm := now.Hour()*60 + now.Minute()
	for i := range a.store.SpecialDays {
		s := &a.store.SpecialDays[i]
		if day < s.From || day > s.To || (s.KidID != "" && s.KidID != kidID) {
			continue
		}
		ns, okA := parseHM(s.NoScreenStart)
		ne, okB := parseHM(s.NoScreenEnd)
		if okA && okB && nm >= ns && nm < ne {
			return s.Name
		}
	}
	return ""
}
