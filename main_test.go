package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	a, err := loadApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func addKid(a *App) *Kid {
	k := Kid{ID: "kid-1", Name: "Bé Na", Age: 7, Color: "#1d4ed8", Plans: defaultPlans(), BonusMin: map[string]int{}}
	a.store.Kids = append(a.store.Kids, k)
	return &a.store.Kids[0]
}

// Thứ 2 2026-12-28 17:30: trong khung chơi ngày thường.
func monday(h, m int) time.Time { return time.Date(2026, 12, 28, h, m, 0, 0, time.Local) }

func TestEvaluateWindowAndLimit(t *testing.T) {
	a := testApp(t)
	k := addKid(a)
	st := a.evaluate(k, monday(17, 30))
	if st.Locked || st.LimitMin != 60 || st.RemainMin != 60 {
		t.Fatalf("trong khung giờ phải được chơi 60 phút: %+v", st)
	}
	if st := a.evaluate(k, monday(15, 0)); !st.Locked {
		t.Fatal("15:00 ngoài khung chơi phải khóa")
	}
	if st := a.evaluate(k, monday(21, 30)); !st.Locked || !strings.Contains(st.LockReason, "đi ngủ") {
		t.Fatalf("sau giờ ngủ phải khóa: %+v", st)
	}
	a.store.UsageSec[k.ID] = map[string]int{monday(17, 30).Format("2006-01-02"): 3600}
	if st := a.evaluate(k, monday(17, 30)); !st.Locked || st.RemainSec != 0 {
		t.Fatalf("hết giới hạn phải khóa: %+v", st)
	}
	k.BonusMin[monday(17, 30).Format("2006-01-02")] = 15
	if st := a.evaluate(k, monday(17, 30)); st.Locked || st.RemainMin != 15 {
		t.Fatalf("cộng giờ duyệt phải mở lại 15 phút: %+v", st)
	}
	// Cuối tuần giới hạn 120.
	sat := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	if st := a.evaluate(k, sat); st.LimitMin != 120 {
		t.Fatalf("cuối tuần giới hạn 120, được %d", st.LimitMin)
	}
}

func TestManualLockAndPIN(t *testing.T) {
	a := testApp(t)
	k := addKid(a)
	k.Locked = true
	k.LockNote = "chưa làm bài tập"
	st := a.evaluate(k, monday(17, 30))
	if !st.Locked || !strings.Contains(st.LockReason, "chưa làm bài tập") {
		t.Fatalf("khóa tay phải hiện lý do: %+v", st)
	}
	if hashSecret(defaultParentPIN) != a.store.PINHash {
		t.Fatal("PIN mặc định phải khớp")
	}
	if hashSecret(defaultAdminPassword) != a.store.AdminHash {
		t.Fatal("mật khẩu quản trị mặc định theo quy ước phải khớp")
	}
}

func TestHeartbeatCountsUsageAndViolation(t *testing.T) {
	a := testApp(t)
	k := addKid(a)
	dev := Device{ID: "dev-1", KidID: k.ID, Name: "TV", Code: "ABC123"}
	a.store.Devices = append(a.store.Devices, dev)
	d := &a.store.Devices[0]
	a.heartbeat(d, monday(17, 30))
	a.heartbeat(d, monday(17, 31))
	if got := a.store.UsageSec[k.ID][monday(17, 30).Format("2006-01-02")]; got != 60 {
		t.Fatalf("nhịp tim 60 giây phải cộng 60, được %d", got)
	}
	// Ngoài khung giờ: ghi vi phạm, không cộng thời gian.
	a.heartbeat(d, monday(15, 0))
	a.heartbeat(d, monday(15, 1))
	found := false
	for _, v := range a.store.Violations {
		if v.Kind == "ngoai-khung" {
			found = true
		}
	}
	if !found {
		t.Fatal("dùng ngoài khung giờ phải ghi vi phạm")
	}
}

func TestModemPasswordEncrypted(t *testing.T) {
	a := testApp(t)
	enc, err := a.encryptModemPassword("mat-khau-modem-bi-mat")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(enc, "mat-khau") {
		t.Fatal("bản mã hoá không được chứa mật khẩu gốc")
	}
	dec, err := a.decryptModemPassword(enc)
	if err != nil || dec != "mat-khau-modem-bi-mat" {
		t.Fatalf("giải mã phải khớp: %q %v", dec, err)
	}
	a.store.Modem.PasswordEnc = enc
	if err := a.saveLocked(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(a.dataDir + "/kids.json")
	if strings.Contains(string(raw), "mat-khau-modem-bi-mat") {
		t.Fatal("file cấu hình không được chứa mật khẩu modem gốc")
	}
}

func TestMACNormalize(t *testing.T) {
	mac, err := normalizeMAC("aa-bb-cc-dd-ee-ff")
	if err != nil || mac != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("chuẩn hoá MAC sai: %q %v", mac, err)
	}
	if _, err := normalizeMAC("khong-phai-mac"); err == nil {
		t.Fatal("MAC sai dạng phải báo lỗi")
	}
	if mac, _ := normalizeMAC(""); mac != "" {
		t.Fatal("MAC trống giữ trống")
	}
}

func TestCutWithoutMAC(t *testing.T) {
	a := testApp(t)
	dev := &Device{Name: "TV"}
	res := a.cutDeviceNet(dev, true)
	if res.OK || !strings.Contains(res.Message, "MAC") {
		t.Fatalf("chưa có MAC phải báo rõ: %+v", res)
	}
}

func TestManualStepsOnlyKidDevice(t *testing.T) {
	steps := manualSteps("192.168.1.1", "AA:BB:CC:DD:EE:FF", true)
	joined := strings.Join(steps, " ")
	if !strings.Contains(joined, "AA:BB:CC:DD:EE:FF") || !strings.Contains(joined, "không ảnh hưởng") {
		t.Fatal("hướng dẫn thủ công phải nêu MAC của bé và không ảnh hưởng thiết bị khác")
	}
}
