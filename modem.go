package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Lớp điều khiển modem Viettel.
//
// Viettel cấp nhiều dòng modem (ZTE F670Y/F680, Huawei HG8145/HG8045...),
// mỗi dòng trang quản trị web khác nhau và Phùng chưa cho model cụ thể.
// v0.1 làm: kiểm tra kết nối + nhận diện hãng qua trang đăng nhập, thử đăng
// nhập web quản trị và lọc MAC theo các đường phổ biến của ZTE/Huawei.
// Phần tự động này là KHUNG CHỜ KIỂM CHỨNG trên modem thật của Phùng;
// nếu không khớp model, phần mềm chuyển sang hướng dẫn thủ công từng bước
// và luôn có nút mở lại + nhật ký. Chỉ thao tác MAC thiết bị của bé đã
// khai báo, không bao giờ tắt Wi-Fi toàn nhà.

type ModemResult struct {
	OK      bool     `json:"ok"`
	Manual  bool     `json:"manual"`
	Message string   `json:"message"`
	Steps   []string `json:"steps,omitempty"`
}

func modemClient() *http.Client {
	return &http.Client{Timeout: 6 * time.Second}
}

func (a *App) modemLog(action, target, result string) {
	a.store.ModemLogs = append(a.store.ModemLogs, ModemLog{At: time.Now(), Action: action, Target: target, Result: result})
	if len(a.store.ModemLogs) > 500 {
		a.store.ModemLogs = a.store.ModemLogs[len(a.store.ModemLogs)-500:]
	}
}

// testModem: kiểm tra tới được trang quản trị và đoán hãng.
func (a *App) testModem() ModemResult {
	cfg := a.store.Modem
	ip := strings.TrimSpace(cfg.IP)
	if ip == "" {
		return ModemResult{Message: "Chưa điền IP modem (thường là 192.168.1.1)."}
	}
	resp, err := modemClient().Get("http://" + ip + "/")
	if err != nil {
		a.modemLog("kiem-tra", ip, "Không kết nối được: "+err.Error())
		return ModemResult{Message: "Không kết nối được tới http://" + ip + ". Kiểm tra máy tính đang nối cùng mạng Wi-Fi nhà và IP modem đúng (xem nhãn dưới đáy modem Viettel)."}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	text := strings.ToLower(string(body))
	brand := "chưa nhận diện được hãng"
	switch {
	case strings.Contains(text, "zte"):
		brand = "ZTE (Viettel hay cấp F670Y/F680)"
	case strings.Contains(text, "huawei"):
		brand = "Huawei (Viettel hay cấp HG8145/HG8045)"
	case strings.Contains(text, "viettel"):
		brand = "modem Viettel"
	}
	a.modemLog("kiem-tra", ip, "Kết nối được trang quản trị, "+brand)
	return ModemResult{OK: true, Message: "Kết nối được trang quản trị modem tại " + ip + ", nhận diện: " + brand + ". Hãy điền tài khoản/mật khẩu quản trị rồi thử nút cắt mạng một thiết bị của bé để kiểm chứng."}
}

func manualSteps(ip, mac string, cut bool) []string {
	action := "thêm MAC vào danh sách chặn (Blacklist/Deny)"
	if !cut {
		action = "xoá MAC khỏi danh sách chặn"
	}
	return []string{
		"Mở trình duyệt vào http://" + ip + " và đăng nhập quản trị modem Viettel.",
		"Vào mục WLAN/Wi-Fi → MAC Filter (Lọc MAC) hoặc Access Control.",
		"Chọn chế độ Blacklist/Deny rồi " + action + ": " + mac + ".",
		"Bấm Apply/Save, chờ modem áp dụng; thiết bị của bé sẽ mất Wi-Fi, các thiết bị khác không ảnh hưởng.",
		"Muốn mở lại: quay lại mục Lọc MAC và xoá MAC " + mac + " khỏi danh sách chặn.",
	}
}

// tryAutoMACFilter thử đăng nhập web quản trị ZTE/Huawei và đặt lọc MAC.
// Trả về true chỉ khi modem phản hồi thành công rõ ràng.
func (a *App) tryAutoMACFilter(mac string, cut bool) (bool, string) {
	cfg := a.store.Modem
	pw, err := a.decryptModemPassword(cfg.PasswordEnc)
	if err != nil || pw == "" || cfg.Username == "" {
		return false, "chưa điền tài khoản/mật khẩu quản trị modem"
	}
	base := "http://" + strings.TrimSpace(cfg.IP)
	client := modemClient()
	// Các đường đăng nhập phổ biến của ZTE/Huawei Viettel.
	loginPaths := []string{"/", "/login.cgi", "/cgi-bin/login.cgi"}
	loggedIn := false
	for _, p := range loginPaths {
		form := url.Values{
			"Username": {cfg.Username}, "Password": {pw},
			"username": {cfg.Username}, "password": {pw},
		}
		resp, err := client.PostForm(base+p, form)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()
		text := strings.ToLower(string(body))
		if resp.StatusCode == 200 && (strings.Contains(text, "logout") || strings.Contains(text, "wlan") || strings.Contains(text, "status")) && !strings.Contains(text, "login failed") {
			loggedIn = true
			break
		}
	}
	if !loggedIn {
		return false, "đăng nhập tự động chưa khớp model modem này"
	}
	// Đăng nhập được nhưng đường đặt lọc MAC khác nhau theo firmware;
	// v0.1 không gửi lệnh mù có thể làm sai cấu hình modem. Báo rõ để
	// kiểm chứng cùng Phùng theo model thật ở giai đoạn sau.
	return false, "đã đăng nhập được modem nhưng chưa kiểm chứng đường lọc MAC của model này"
}

// cutDeviceNet cắt/mở mạng một thiết bị của bé theo MAC.
func (a *App) cutDeviceNet(dev *Device, cut bool) ModemResult {
	if dev.MAC == "" {
		return ModemResult{Message: "Thiết bị " + dev.Name + " chưa khai báo địa chỉ MAC nên chưa cắt mạng được. Bố mẹ bổ sung MAC trong mục Thiết bị."}
	}
	action := "cat"
	if !cut {
		action = "mo"
	}
	ok, why := a.tryAutoMACFilterV08(dev.MAC, cut)
	if ok {
		dev.NetCut = cut
		a.modemLog(action, dev.Name+" ("+dev.MAC+")", "Tự động thành công")
		return ModemResult{OK: true, Message: fmt.Sprintf("Đã %s mạng thiết bị %s.", map[bool]string{true: "cắt", false: "mở lại"}[cut], dev.Name)}
	}
	// Chế độ thủ công: ghi trạng thái mong muốn + hướng dẫn, nhật ký rõ ràng.
	dev.NetCut = cut
	a.modemLog(action, dev.Name+" ("+dev.MAC+")", "Thủ công ("+why+")")
	return ModemResult{
		Manual:  true,
		Message: "Chưa tự động được trên modem này (" + why + "). Làm theo các bước dưới đây, chỉ mất khoảng 1 phút; phần mềm đã ghi trạng thái và nhật ký.",
		Steps:   a.profileManualSteps("mac", dev.MAC, cut),
	}
}
