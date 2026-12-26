package main

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

// API quét mạng gia đình (v0.3).

func (a *App) scanStart(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ Range string }
	readJSON(r, &in)
	st, err := a.startScan(in.Range)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "scan": st})
}

func (a *App) scanConfig(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Range       string
		IntervalMin int
		Auto        bool
	}
	readJSON(r, &in)
	if strings.TrimSpace(in.Range) != "" {
		if _, _, err := parseScanRange(in.Range); err != nil {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
	}
	if in.IntervalMin < 1 {
		in.IntervalMin = 1
	}
	if in.IntervalMin > 1440 {
		in.IntervalMin = 1440
	}
	a.mu.Lock()
	a.store.Scan = ScanConfig{Range: strings.TrimSpace(in.Range), IntervalMin: in.IntervalMin, Auto: in.Auto}
	a.saveLocked()
	a.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true})
}

// Lưu thiết bị: đặt tên, ghi chú, gán chủ (bé/người nhà/khách), tin cậy.
func (a *App) saveNetDevice(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID        string
		Name      string
		Note      string
		OwnerType string
		KidID     string
		Trusted   bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	dev := a.netDeviceByID(in.ID)
	if dev == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không thấy thiết bị trong danh sách quét"})
		return
	}
	switch in.OwnerType {
	case "be", "nguoi-nha", "khach", "chua-ro":
	default:
		in.OwnerType = "chua-ro"
	}
	if in.OwnerType == "be" && in.KidID != "" && a.kidByID(in.KidID) == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Bé không tồn tại"})
		return
	}
	dev.Name = strings.TrimSpace(in.Name)
	dev.Note = strings.TrimSpace(in.Note)
	dev.OwnerType = in.OwnerType
	dev.KidID = in.KidID
	dev.Trusted = in.Trusted
	dev.Saved = true // đã lưu/đã biết
	// Lưu xong thì cảnh báo lạ của thiết bị này coi như đã xử lý.
	for i := range a.store.NetAlerts {
		if a.store.NetAlerts[i].MAC == dev.MAC && dev.MAC != "" ||
			a.store.NetAlerts[i].IP == dev.IP {
			a.store.NetAlerts[i].Acked = true
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// Quên thiết bị: xoá khỏi danh sách đã lưu; nếu còn online, lượt quét
// sau sẽ thấy lại và cảnh báo như thiết bị lạ.
func (a *App) deleteNetDevice(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.NetDevices[:0]
	for _, d := range a.store.NetDevices {
		if d.ID != in.ID {
			out = append(out, d)
		}
	}
	a.store.NetDevices = out
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// Gán nhanh thiết bị quét được thành thiết bị của bé: tạo thiết bị bé
// (lịch/khóa/cắt MAC/lọc DNS dùng ngay) từ MAC/IP đã quét.
func (a *App) assignNetDeviceToKid(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID    string // id thiết bị quét được
		KidID string
		Kind  string
		Name  string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	nd := a.netDeviceByID(in.ID)
	if nd == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không thấy thiết bị trong danh sách quét"})
		return
	}
	kid := a.kidByID(in.KidID)
	if kid == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Chưa chọn bé hoặc bé không tồn tại"})
		return
	}
	// Đã gán trước đó (cùng MAC) thì không tạo trùng.
	for _, d := range a.store.Devices {
		if nd.MAC != "" && d.MAC == nd.MAC {
			nd.OwnerType, nd.KidID, nd.Trusted, nd.Saved = "be", kid.ID, true, true
			a.saveLocked()
			writeJSON(w, map[string]any{"ok": true, "id": d.ID, "code": d.Code, "existed": true})
			return
		}
	}
	kind := in.Kind
	if kind == "" {
		kind = nd.KindGuess
	}
	switch kind {
	case "tv", "dien-thoai", "may-tinh-bang", "may-tinh":
	default:
		kind = "dien-thoai"
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = nd.Name
	}
	if name == "" {
		name = kindLabel(nd.KindGuess) + " của " + kid.Name
	}
	dev := Device{
		ID: randID("dev-"), KidID: kid.ID, Name: name, Kind: kind,
		MAC: nd.MAC, IP: nd.IP, Code: randCode(),
	}
	a.store.Devices = append(a.store.Devices, dev)
	nd.OwnerType, nd.KidID, nd.Trusted, nd.Saved = "be", kid.ID, true, true
	if nd.Name == "" {
		nd.Name = name
	}
	for i := range a.store.NetAlerts {
		if nd.MAC != "" && a.store.NetAlerts[i].MAC == nd.MAC || a.store.NetAlerts[i].IP == nd.IP {
			a.store.NetAlerts[i].Acked = true
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "id": dev.ID, "code": dev.Code})
}

func (a *App) ackNetAlert(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		ID  string
		All bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.store.NetAlerts {
		if in.All || a.store.NetAlerts[i].ID == in.ID {
			a.store.NetAlerts[i].Acked = true
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// netDevicesView: danh sách thiết bị quét được, online trước, mới thấy trước.
func netDevicesView(devs []NetDevice) []NetDevice {
	out := append([]NetDevice{}, devs...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return out[i].LastSeen.After(out[j].LastSeen)
	})
	return out
}

func recentNetAlerts(alerts []NetAlert) []NetAlert {
	out := append([]NetAlert{}, alerts...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

var _ = time.Now
