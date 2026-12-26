package main

// Báo cáo tuần: thời gian chơi theo ngày/bé, nhóm nội dung DNS,
// vi phạm + lần chặn, so sánh tuần trước, gợi ý theo tuổi.
// Xuất CSV (tiếng Việt đầy đủ) và PDF (chữ không dấu để in mọi máy).

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

type KidWeek struct {
	KidID        string         `json:"kid_id"`
	Name         string         `json:"name"`
	Age          int            `json:"age"`
	Days         []DayUsage     `json:"days"`
	TotalMin     int            `json:"total_min"`
	PrevTotalMin int            `json:"prev_total_min"`
	ChangePct    int            `json:"change_pct"` // so với tuần trước
	Violations   int            `json:"violations"`
	Blocked      int            `json:"blocked"`
	Categories   map[string]int `json:"categories"`
	Suggestions  []string       `json:"suggestions"`
	Points       int            `json:"points"`
	PointsTotal  int            `json:"points_total"`
	Badge        string         `json:"badge"`
}

type DayUsage struct {
	Day     string `json:"day"`
	Weekday string `json:"weekday"`
	UsedMin int    `json:"used_min"`
}

type WeekReport struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	Kids []KidWeek `json:"kids"`
}

var weekdayVN = []string{"Chủ nhật", "Thứ 2", "Thứ 3", "Thứ 4", "Thứ 5", "Thứ 6", "Thứ 7"}

// recommendedDailyMin: mốc tham khảo thời gian màn hình giải trí/ngày theo tuổi.
func recommendedDailyMin(age int) int {
	switch {
	case age <= 2:
		return 0
	case age <= 5:
		return 60
	case age <= 12:
		return 90
	default:
		return 120
	}
}

func (a *App) weekReportFull(now time.Time) WeekReport {
	// Tuần bắt đầu thứ 2.
	offset := (int(now.Weekday()) + 6) % 7
	monday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -offset)
	rep := WeekReport{From: monday.Format("2006-01-02"), To: monday.AddDate(0, 0, 6).Format("2006-01-02")}
	for i := range a.store.Kids {
		k := &a.store.Kids[i]
		kw := KidWeek{KidID: k.ID, Name: k.Name, Age: k.Age, Categories: map[string]int{},
			Points: k.Points, PointsTotal: k.PointsTotal, Badge: badgeFor(k.PointsTotal)}
		for d := 0; d < 7; d++ {
			day := monday.AddDate(0, 0, d)
			used := a.store.UsageSec[k.ID][day.Format("2006-01-02")] / 60
			kw.Days = append(kw.Days, DayUsage{
				Day: day.Format("2006-01-02"), Weekday: weekdayVN[int(day.Weekday())], UsedMin: used,
			})
			kw.TotalMin += used
			kw.PrevTotalMin += a.store.UsageSec[k.ID][day.AddDate(0, 0, -7).Format("2006-01-02")] / 60
		}
		if kw.PrevTotalMin > 0 {
			kw.ChangePct = (kw.TotalMin - kw.PrevTotalMin) * 100 / kw.PrevTotalMin
		}
		weekEnd := monday.AddDate(0, 0, 7)
		for _, v := range a.store.Violations {
			if v.KidID == k.ID && !v.At.Before(monday) && v.At.Before(weekEnd) {
				kw.Violations++
			}
		}
		for _, e := range a.store.BlockLog {
			if e.KidID == k.ID && !e.At.Before(monday) && e.At.Before(weekEnd) {
				if e.Blocked {
					kw.Blocked++
				}
				kw.Categories[e.Category]++
			}
		}
		kw.Suggestions = suggestForKid(k, kw)
		rep.Kids = append(rep.Kids, kw)
	}
	return rep
}

func suggestForKid(k *Kid, kw KidWeek) []string {
	var out []string
	rec := recommendedDailyMin(k.Age)
	avg := kw.TotalMin / 7
	if rec == 0 {
		out = append(out, fmt.Sprintf("Bé %d tuổi nên hạn chế tối đa màn hình giải trí; cân nhắc khóa hẳn trừ lúc bố mẹ cho xem cùng.", k.Age))
	} else if avg > rec {
		out = append(out, fmt.Sprintf("Trung bình %d phút/ngày, cao hơn mốc tham khảo %d phút cho bé %d tuổi — cân nhắc giảm giới hạn ngày thường xuống %d phút.", avg, rec, k.Age, rec))
	} else if kw.TotalMin > 0 {
		out = append(out, fmt.Sprintf("Trung bình %d phút/ngày, trong mốc tham khảo %d phút cho bé %d tuổi. Giữ nguyên lịch hiện tại.", avg, rec, k.Age))
	}
	if kw.PrevTotalMin > 0 && kw.ChangePct >= 30 {
		out = append(out, fmt.Sprintf("Thời gian chơi tăng %d%% so với tuần trước — kiểm tra khung giờ chơi và nhiệm vụ đổi điểm.", kw.ChangePct))
	}
	if kw.Violations >= 5 {
		out = append(out, fmt.Sprintf("Có %d vi phạm trong tuần — cân nhắc nhắc sớm hơn, đặt giờ ngủ sớm hơn 15 phút hoặc bật thông báo vi phạm.", kw.Violations))
	}
	if kw.Blocked >= 10 {
		out = append(out, fmt.Sprintf("Chặn %d lượt trang nhạy cảm — xem nhật ký chặn, cân nhắc bật thêm nhóm mạng xã hội/video và nói chuyện với bé.", kw.Blocked))
	}
	// Nhóm nội dung nhiều nhất.
	topCat, topN := "", 0
	for c, n := range kw.Categories {
		if n > topN {
			topCat, topN = c, n
		}
	}
	if topCat != "" && topN >= 20 {
		out = append(out, fmt.Sprintf("Nhóm nội dung dùng nhiều nhất: %s (%d lượt truy vấn DNS).", topCat, topN))
	}
	if len(out) == 0 {
		out = append(out, "Chưa đủ dữ liệu tuần này để gợi ý; để phần mềm chạy thêm vài ngày.")
	}
	return out
}

func (a *App) reportWeek(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	writeJSON(w, a.weekReportFull(time.Now()))
}

func (a *App) reportCSV(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	rep := a.weekReportFull(time.Now())
	a.mu.Unlock()
	var sb strings.Builder
	sb.WriteString("\ufeff") // BOM cho Excel đọc tiếng Việt
	sb.WriteString("Báo cáo tuần QuangDev Kids," + rep.From + " đến " + rep.To + "\n")
	sb.WriteString("Bé,Tuổi,Ngày,Thứ,Phút chơi\n")
	for _, k := range rep.Kids {
		for _, d := range k.Days {
			sb.WriteString(fmt.Sprintf("%s,%d,%s,%s,%d\n", csvCell(k.Name), k.Age, d.Day, d.Weekday, d.UsedMin))
		}
		sb.WriteString(fmt.Sprintf("%s,%d,Tổng tuần,,%d\n", csvCell(k.Name), k.Age, k.TotalMin))
		sb.WriteString(fmt.Sprintf("%s,%d,Tuần trước,,%d\n", csvCell(k.Name), k.Age, k.PrevTotalMin))
		sb.WriteString(fmt.Sprintf("%s,%d,Vi phạm,,%d\n", csvCell(k.Name), k.Age, k.Violations))
		sb.WriteString(fmt.Sprintf("%s,%d,Trang bị chặn,,%d\n", csvCell(k.Name), k.Age, k.Blocked))
		cats := sortedKeys(k.Categories)
		for _, c := range cats {
			sb.WriteString(fmt.Sprintf("%s,%d,Nhóm %s,,%d\n", csvCell(k.Name), k.Age, csvCell(c), k.Categories[c]))
		}
		for _, s := range k.Suggestions {
			sb.WriteString(fmt.Sprintf("%s,%d,Gợi ý,,%s\n", csvCell(k.Name), k.Age, csvCell(s)))
		}
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=bao-cao-tuan-quangdev-kids.csv")
	fmt.Fprint(w, sb.String())
}

func csvCell(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
	}
	return s
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// --- PDF đơn giản (font Helvetica, chữ không dấu) ---

var vnStrip = strings.NewReplacer(
	"à", "a", "á", "a", "ả", "a", "ã", "a", "ạ", "a", "ă", "a", "ằ", "a", "ắ", "a", "ẳ", "a", "ẵ", "a", "ặ", "a",
	"â", "a", "ầ", "a", "ấ", "a", "ẩ", "a", "ẫ", "a", "ậ", "a", "đ", "d",
	"è", "e", "é", "e", "ẻ", "e", "ẽ", "e", "ẹ", "e", "ê", "e", "ề", "e", "ế", "e", "ể", "e", "ễ", "e", "ệ", "e",
	"ì", "i", "í", "i", "ỉ", "i", "ĩ", "i", "ị", "i",
	"ò", "o", "ó", "o", "ỏ", "o", "õ", "o", "ọ", "o", "ô", "o", "ồ", "o", "ố", "o", "ổ", "o", "ỗ", "o", "ộ", "o",
	"ơ", "o", "ờ", "o", "ớ", "o", "ở", "o", "ỡ", "o", "ợ", "o",
	"ù", "u", "ú", "u", "ủ", "u", "ũ", "u", "ụ", "u", "ư", "u", "ừ", "u", "ứ", "u", "ử", "u", "ữ", "u", "ự", "u",
	"ỳ", "y", "ý", "y", "ỷ", "y", "ỹ", "y", "ỵ", "y",
	"À", "A", "Á", "A", "Ả", "A", "Ã", "A", "Ạ", "A", "Ă", "A", "Ằ", "A", "Ắ", "A", "Ẳ", "A", "Ẵ", "A", "Ặ", "A",
	"Â", "A", "Ầ", "A", "Ấ", "A", "Ẩ", "A", "Ẫ", "A", "Ậ", "A", "Đ", "D",
	"È", "E", "É", "E", "Ẻ", "E", "Ẽ", "E", "Ẹ", "E", "Ê", "E", "Ề", "E", "Ế", "E", "Ể", "E", "Ễ", "E", "Ệ", "E",
	"Ì", "I", "Í", "I", "Ỉ", "I", "Ĩ", "I", "Ị", "I",
	"Ò", "O", "Ó", "O", "Ỏ", "O", "Õ", "O", "Ọ", "O", "Ô", "O", "Ồ", "O", "Ố", "O", "Ổ", "O", "Ỗ", "O", "Ộ", "O",
	"Ơ", "O", "Ờ", "O", "Ớ", "O", "Ở", "O", "Ỡ", "O", "Ợ", "O",
	"Ù", "U", "Ú", "U", "Ủ", "U", "Ũ", "U", "Ụ", "U", "Ư", "U", "Ừ", "U", "Ứ", "U", "Ử", "U", "Ữ", "U", "Ự", "U",
	"Ỳ", "Y", "Ý", "Y", "Ỷ", "Y", "Ỹ", "Y", "Ỵ", "Y",
	"—", "-", "–", "-", "·", "-", "✅", "", "🚫", "", "⚠️", "", "🏆", "", "🥇", "", "🥈", "", "🥉", "", "⭐", "", "🌱", "",
)

func pdfLines(rep WeekReport) []string {
	lines := []string{
		"QuangDev Kids - Bao cao tuan " + rep.From + " den " + rep.To,
		"(Ban PDF khong dau de in moi may; ban CSV co tieng Viet day du)",
		"",
	}
	for _, k := range rep.Kids {
		lines = append(lines, fmt.Sprintf("Be %s (%d tuoi) - tong %d phut, tuan truoc %d phut (%+d%%), vi pham %d, trang bi chan %d, diem %d",
			k.Name, k.Age, k.TotalMin, k.PrevTotalMin, k.ChangePct, k.Violations, k.Blocked, k.Points))
		for _, d := range k.Days {
			bar := strings.Repeat("#", d.UsedMin/10)
			lines = append(lines, fmt.Sprintf("  %s %s: %4d phut %s", d.Weekday, d.Day, d.UsedMin, bar))
		}
		for _, c := range sortedKeys(k.Categories) {
			lines = append(lines, fmt.Sprintf("  Nhom %s: %d luot", c, k.Categories[c]))
		}
		for _, s := range k.Suggestions {
			lines = append(lines, "  Goi y: "+s)
		}
		lines = append(lines, "")
	}
	if len(rep.Kids) == 0 {
		lines = append(lines, "Chua co be nao trong phan mem.")
	}
	// Bọc dòng dài + bỏ dấu.
	var out []string
	for _, l := range lines {
		l = vnStrip.Replace(l)
		for len(l) > 95 {
			cut := strings.LastIndex(l[:95], " ")
			if cut < 40 {
				cut = 95
			}
			out = append(out, l[:cut])
			l = "    " + strings.TrimSpace(l[cut:])
		}
		out = append(out, l)
	}
	return out
}

func buildPDF(lines []string) []byte {
	const perPage = 42
	var pages [][]string
	for i := 0; i < len(lines); i += perPage {
		end := i + perPage
		if end > len(lines) {
			end = len(lines)
		}
		pages = append(pages, lines[i:end])
	}
	if len(pages) == 0 {
		pages = [][]string{{}}
	}
	// Đối tượng: 1 catalog, 2 pages, 3 font, rồi mỗi trang 2 đối tượng.
	var buf strings.Builder
	offsets := []int{}
	writeObj := func(body string) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	buf.WriteString("%PDF-1.4\n")
	kids := ""
	for i := range pages {
		kids += fmt.Sprintf("%d 0 R ", 4+i*2)
	}
	writeObj("<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(pages)))
	writeObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	for i, page := range pages {
		var content strings.Builder
		content.WriteString("BT /F1 13 Tf 50 790 Td 17 TL\n")
		for j, l := range page {
			esc := strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(l)
			if j == 0 && i == 0 {
				content.WriteString("/F1 16 Tf (" + esc + ") Tj T* /F1 13 Tf\n")
			} else {
				content.WriteString("(" + esc + ") Tj T*\n")
			}
		}
		content.WriteString("ET")
		writeObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >> >> >>", 5+i*2))
		writeObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", content.Len(), content.String()))
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return []byte(buf.String())
}

func (a *App) reportPDF(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	rep := a.weekReportFull(time.Now())
	a.mu.Unlock()
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename=bao-cao-tuan-quangdev-kids.pdf")
	w.Write(buildPDF(pdfLines(rep)))
}
