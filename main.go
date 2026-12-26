package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (a *App) auth(r *http.Request) bool {
	tok := r.Header.Get("X-Token")
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	sess, ok := a.tokens[tok]
	return tok != "" && ok && roleAllowed(sess.Role, r.URL.Path)
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		// Truy cập bằng tên miền bị chặn (DNS trỏ về laptop) -> trang chặn.
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if net.ParseIP(host) == nil && host != "localhost" {
			a.serveBlockPage(w, r, host)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, parentHTML)
	})
	mux.HandleFunc("/chan", func(w http.ResponseWriter, r *http.Request) {
		a.serveBlockPage(w, r, r.URL.Query().Get("domain"))
	})
	mux.HandleFunc("/be/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, childHTML)
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		fmt.Fprint(w, manifestJSON)
	})
	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(iconPNG)
	})
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"app": "QuangDev Kids", "version": version})
	})
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Username, Password string }
		readJSON(r, &in)
		a.mu.Lock()
		defer a.mu.Unlock()
		username := strings.ToLower(strings.TrimSpace(in.Username))
		ip := clientIP(r)
		remote := isRemoteRequest(r)
		now := time.Now()
		key := ip + "|" + username
		if remain := a.loginLockRemaining(key, now); remain > 0 {
			a.logLogin(username, ip, false, remote, "Đang bị khoá do sai nhiều lần")
			a.saveLocked()
			w.WriteHeader(429)
			writeJSON(w, map[string]any{"error": fmt.Sprintf("Sai mật khẩu nhiều lần, tạm khoá đăng nhập %d phút. Thử lại sau.", int(remain.Minutes())+1)})
			return
		}
		// Từ xa ngoài nhà: không cho dùng mật khẩu quản trị mặc định.
		if remote && (username == "" || username == "admin") && a.store.AdminHash == hashSecret(defaultAdminPassword) {
			a.logLogin(username, ip, false, remote, "Từ chối từ xa vì còn mật khẩu mặc định")
			a.saveLocked()
			w.WriteHeader(403)
			writeJSON(w, map[string]any{"error": "Đang dùng mật khẩu quản trị mặc định nên không đăng nhập từ xa được. Về nhà đổi mật khẩu mạnh (ít nhất 10 ký tự, có chữ và số) trong mục Cài đặt rồi thử lại."})
			return
		}
		var sess session
		ok := false
		if username == "" || username == "admin" {
			if hashSecret(in.Password) == a.store.AdminHash {
				sess = session{Username: "admin", Name: "Quản trị gốc", Role: "quan-tri"}
				ok = true
			}
		} else {
			for _, p := range a.store.Parents {
				if p.Username == username && hashSecret(in.Password) == p.PassHash {
					sess = session{UserID: p.ID, Username: p.Username, Name: p.Name, Role: p.Role}
					ok = true
				}
			}
		}
		if !ok {
			a.recordLoginFail(key, now)
			a.logLogin(username, ip, false, remote, "Sai mật khẩu")
			a.saveLocked()
			w.WriteHeader(401)
			writeJSON(w, map[string]any{"error": "Sai tên đăng nhập hoặc mật khẩu"})
			return
		}
		delete(a.loginFails, key)
		a.logLogin(sess.Username, ip, true, remote, map[bool]string{true: "Đăng nhập từ xa thành công", false: "Đăng nhập trong nhà thành công"}[remote])
		if remote {
			a.notifyEvent("dang-nhap-tu-xa", "🔐 Đăng nhập từ xa", sess.Name+" vừa đăng nhập QuangDev Kids từ ngoài nhà ("+ip+")")
		}
		a.saveLocked()
		tok := randID("tok-")
		a.tokens[tok] = sess
		writeJSON(w, map[string]any{"token": tok, "name": sess.Name, "role": sess.Role})
	})
	// API bố mẹ
	mux.HandleFunc("/api/state", a.parentState)
	mux.HandleFunc("/api/kid", a.saveKid)
	mux.HandleFunc("/api/kid/delete", a.deleteKid)
	mux.HandleFunc("/api/device", a.saveDevice)
	mux.HandleFunc("/api/device/delete", a.deleteDevice)
	mux.HandleFunc("/api/lock", a.lockKid)
	mux.HandleFunc("/api/request/decide", a.decideRequest)
	mux.HandleFunc("/api/modem", a.saveModem)
	mux.HandleFunc("/api/modem/test", a.modemTest)
	mux.HandleFunc("/api/modem/cut", a.modemCut)
	mux.HandleFunc("/api/modem/profiles", a.modemProfilesAPI)
	mux.HandleFunc("/api/modem/detect", a.modemDetectAPI)
	mux.HandleFunc("/api/modem/dns", a.modemDNSAPI)
	mux.HandleFunc("/api/modem/devices", a.modemDevicesAPI)
	mux.HandleFunc("/api/modem/control", a.modemControlAPI)
	mux.HandleFunc("/api/wifi/center", a.wifiCenterAPI)
	mux.HandleFunc("/api/wifi/speed", a.wifiSpeedAPI)
	mux.HandleFunc("/api/wifi/schedule", a.wifiScheduleAPI)
	mux.HandleFunc("/api/settings", a.saveSettings)
	mux.HandleFunc("/api/filter/save", a.saveFilter)
	mux.HandleFunc("/api/filter/cats", a.saveFilterCats)
	mux.HandleFunc("/api/filter/list", a.saveFilterList)
	mux.HandleFunc("/api/filter/import", a.importFilterList)
	mux.HandleFunc("/api/filter/export", a.exportFilterList)
	mux.HandleFunc("/api/filter/test", a.testFilter)
	mux.HandleFunc("/api/filter/log/clear", a.clearBlockLog)
	mux.HandleFunc("/api/scan/start", a.scanStart)
	mux.HandleFunc("/api/scan/config", a.scanConfig)
	mux.HandleFunc("/api/netdevice/save", a.saveNetDevice)
	mux.HandleFunc("/api/netdevice/delete", a.deleteNetDevice)
	mux.HandleFunc("/api/netdevice/assign-kid", a.assignNetDeviceToKid)
	mux.HandleFunc("/api/netalert/ack", a.ackNetAlert)
	mux.HandleFunc("/api/notify/save", a.saveNotify)
	mux.HandleFunc("/api/notify/test", a.testNotify)
	mux.HandleFunc("/api/report/week", a.reportWeek)
	mux.HandleFunc("/api/report/csv", a.reportCSV)
	mux.HandleFunc("/api/report/pdf", a.reportPDF)
	mux.HandleFunc("/api/task", a.saveTask)
	mux.HandleFunc("/api/task/delete", a.deleteTask)
	mux.HandleFunc("/api/task/decide", a.decideTask)
	mux.HandleFunc("/api/task/redeem", a.redeemPoints)
	mux.HandleFunc("/api/task/config", a.saveTaskConfig)
	mux.HandleFunc("/api/task/photo", a.taskPhoto)
	mux.HandleFunc("/api/specialday", a.saveSpecialDay)
	mux.HandleFunc("/api/specialday/delete", a.deleteSpecialDay)
	mux.HandleFunc("/api/parent", a.saveParent)
	mux.HandleFunc("/api/parent/delete", a.deleteParent)
	mux.HandleFunc("/api/agent/pair-code", a.agentPairCode)
	mux.HandleFunc("/api/agent/save", a.agentSave)
	mux.HandleFunc("/api/agent/delete", a.agentDelete)
	mux.HandleFunc("/api/agent/command", a.agentCommand)
	mux.HandleFunc("/api/agent/app-rule", a.agentAppRule)
	mux.HandleFunc("/api/agent/zone", a.agentZoneSave)
	mux.HandleFunc("/api/agent/alert/ack", a.agentAlertAck)
	mux.HandleFunc("/api/guest/save", a.saveGuest)
	mux.HandleFunc("/api/guest/delete", a.deleteGuest)
	mux.HandleFunc("/api/guest/wifi", a.saveGuestWifi)
	mux.HandleFunc("/api/guest/wifi-qr", a.guestWifiQR)
	mux.HandleFunc("/api/video/save", a.saveVideoRule)
	mux.HandleFunc("/api/remote/save", a.saveRemote)
	mux.HandleFunc("/api/remote/check", a.checkRemote)
	mux.HandleFunc("/api/ai/save", a.saveAI)
	mux.HandleFunc("/api/ai/ask", a.askAI)
	mux.HandleFunc("/api/backup", a.backup)
	mux.HandleFunc("/api/restore", a.restore)
	mux.HandleFunc("/api/backup/encrypted", a.backupEncrypted)
	mux.HandleFunc("/api/restore/encrypted", a.restoreEncrypted)
	mux.HandleFunc("/api/license/activate", a.licenseActivate)
	mux.HandleFunc("/api/license/issue", a.licenseIssue)
	mux.HandleFunc("/api/license/transfer", a.licenseTransfer)
	mux.HandleFunc("/api/license/revoke", a.licenseRevoke)
	mux.HandleFunc("/api/license/export-revocation", a.licenseExportRevocation)
	mux.HandleFunc("/api/license/import-revocation", a.licenseImportRevocation)
	mux.HandleFunc("/api/license/plans", a.licenseSavePlans)
	mux.HandleFunc("/api/license/qr", a.licenseQR)
	mux.HandleFunc("/api/customer/save", a.saveCustomer)
	mux.HandleFunc("/api/customer/delete", a.deleteCustomer)
	mux.HandleFunc("/api/sale/save", a.saveSale)
	mux.HandleFunc("/api/sale/delete", a.deleteSale)
	mux.HandleFunc("/api/sale/receipt", a.saleReceipt)
	mux.HandleFunc("/api/sale/csv", a.salesCSV)
	mux.HandleFunc("/api/update/save", a.updateSave)
	mux.HandleFunc("/api/update/check", a.updateCheck)
	mux.HandleFunc("/api/rules/import", a.rulesImport)
	mux.HandleFunc("/api/rules/export", a.rulesExport)
	mux.HandleFunc("/api/shutdown", a.shutdown)
	// API bé (theo mã thiết bị)
	mux.HandleFunc("/api/child", a.childState)
	mux.HandleFunc("/api/child/request", a.childRequest)
	mux.HandleFunc("/api/child/unlock", a.childUnlock)
	mux.HandleFunc("/api/child/task-done", a.childTaskDone)
	// API agent Android/Android TV của bé (ghép nối bằng mã, đồng bộ bằng token)
	mux.HandleFunc("/api/agent/pair", a.agentPair)
	mux.HandleFunc("/api/agent/sync", a.agentSync)
	mux.HandleFunc("/api/agent/report", a.agentSync)
	return mux
}

func (a *App) needAuth(w http.ResponseWriter, r *http.Request) bool {
	if !a.auth(r) {
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": "Cần đăng nhập bố mẹ"})
		return false
	}
	// v0.7: hết hạn qua ân hạn/thu hồi/sai máy -> khóa tính năng quản lý,
	// nhưng vẫn cho xem trạng thái, kích hoạt key, sao lưu/khôi phục,
	// đổi PIN/mật khẩu, cập nhật và thoát. Thiết bị bé không bị khóa
	// cứng thêm; mã PIN bố mẹ vẫn mở khóa như thường.
	a.mu.Lock()
	st := a.licenseStatus(time.Now())
	a.mu.Unlock()
	if !st.CanManage && !licenseExemptPath(r.URL.Path) {
		w.WriteHeader(402)
		writeJSON(w, map[string]any{"error": st.Message, "license": st})
		return false
	}
	return true
}

func licenseExemptPath(path string) bool {
	switch path {
	case "/api/state", "/api/settings", "/api/shutdown",
		"/api/backup", "/api/restore",
		"/api/backup/encrypted", "/api/restore/encrypted",
		"/api/report/week", "/api/report/csv", "/api/report/pdf":
		return true
	}
	return strings.HasPrefix(path, "/api/license/") ||
		strings.HasPrefix(path, "/api/update/") ||
		strings.HasPrefix(path, "/api/rules/") ||
		strings.HasPrefix(path, "/api/sale/") ||
		strings.HasPrefix(path, "/api/customer/")
}

func (a *App) parentState(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	states := map[string]KidState{}
	reports := map[string][]map[string]any{}
	for i := range a.store.Kids {
		k := &a.store.Kids[i]
		states[k.ID] = a.evaluate(k, now)
		reports[k.ID] = a.weekReport(k.ID, now)
	}
	viol := append([]Violation{}, a.store.Violations...)
	sortViolations(viol)
	if len(viol) > 50 {
		viol = viol[:50]
	}
	modem := a.store.Modem
	modem.PasswordEnc = "" // không bao giờ trả mật khẩu ra giao diện
	writeJSON(w, map[string]any{
		"version": version, "kids": a.store.Kids, "devices": a.store.Devices,
		"states": states, "reports": reports, "violations": viol,
		"requests": a.store.Requests, "modem": modem, "modem_logs": a.store.ModemLogs,
		"has_modem_password": a.store.Modem.PasswordEnc != "",
		"filter":             a.store.Filter, "dns": a.getDNSStatus(),
		"categories": categoryInfos(), "block_log": recentBlockLog(a.store.BlockLog),
		"default_cats": defaultFilterCats(),
		"scan_config":  a.store.Scan, "scan": a.getScanStatus(),
		"net_devices": netDevicesView(a.store.NetDevices),
		"net_alerts":  recentNetAlerts(a.store.NetAlerts),
		"usage":       usageByDevice(a.store.BlockLog),
		"notify":      notifyView(a.store.Notify),
		"notify_logs": recentNotifyLogs(a.store.NotifyLogs),
		"tasks":       a.store.Tasks, "task_config": a.store.TaskConfig,
		"special_days": a.store.SpecialDays,
		"parents":      parentsView(a.store.Parents),
		"audit_logs":   recentAuditLogs(a.store.AuditLogs),
		"week_report":  a.weekReportFull(now),
		"me":           a.meView(r),
		"agents":       agentsView(a.store.Agents, now),
		"agent_alerts": recentAgentAlerts(a.store.AgentAlerts),
		"safe_zones":   a.store.SafeZones,
		"app_usage":    a.appUsageToday(now),
		"guests":       guestsView(a.store.Guests, now),
		"guest_logs":   recentGuestLogs(a.store.GuestLogs),
		"guest_wifi":   map[string]any{"ssid": a.store.GuestWifi.SSID, "security": a.store.GuestWifi.Security, "has_password": a.store.GuestWifi.PassEnc != ""},
		"video_rules":  a.store.VideoRules,
		"remote":       a.remoteStatus(),
		"ai":           map[string]any{"enabled": a.store.AI.Enabled, "model": a.store.AI.Model, "has_key": a.store.AI.GeminiKeyEnc != ""},
		"license":      a.licenseView(now),
	})
}

func (a *App) saveKid(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in Kid
	if err := readJSON(r, &in); err != nil || strings.TrimSpace(in.Name) == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu tên bé"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.Plans == nil {
		in.Plans = defaultPlans()
	}
	if in.BonusMin == nil {
		in.BonusMin = map[string]int{}
	}
	if in.Color == "" {
		in.Color = "#1d4ed8"
	}
	if in.ID == "" {
		in.ID = randID("kid-")
		a.store.Kids = append(a.store.Kids, in)
	} else if k := a.kidByID(in.ID); k != nil {
		locked, note := k.Locked, k.LockNote
		points, pointsTotal := k.Points, k.PointsTotal
		if in.FilterCats == nil {
			in.FilterCats = k.FilterCats
		}
		if in.AppRules == nil {
			in.AppRules = k.AppRules
		}
		if in.BonusMin == nil || len(in.BonusMin) == 0 {
			in.BonusMin = k.BonusMin
		}
		*k = in
		k.Locked, k.LockNote = locked, note
		k.Points, k.PointsTotal = points, pointsTotal
		a.audit(r, "doi-lich", "Cập nhật kế hoạch của "+in.Name)
	} else {
		a.store.Kids = append(a.store.Kids, in)
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "id": in.ID})
}

func (a *App) deleteKid(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	kids := a.store.Kids[:0]
	for _, k := range a.store.Kids {
		if k.ID != in.ID {
			kids = append(kids, k)
		}
	}
	a.store.Kids = kids
	devs := a.store.Devices[:0]
	for _, d := range a.store.Devices {
		if d.KidID != in.ID {
			devs = append(devs, d)
		}
	}
	a.store.Devices = devs
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) saveDevice(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in Device
	if err := readJSON(r, &in); err != nil || strings.TrimSpace(in.Name) == "" || in.KidID == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Thiếu tên thiết bị hoặc chưa chọn bé"})
		return
	}
	mac, err := normalizeMAC(in.MAC)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	in.MAC = mac
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.kidByID(in.KidID) == nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Bé không tồn tại"})
		return
	}
	if in.ID == "" {
		in.ID = randID("dev-")
		in.Code = randCode()
		a.store.Devices = append(a.store.Devices, in)
	} else {
		for i := range a.store.Devices {
			if a.store.Devices[i].ID == in.ID {
				in.Code = a.store.Devices[i].Code
				in.NetCut = a.store.Devices[i].NetCut
				if in.FilterCats == nil {
					in.FilterCats = a.store.Devices[i].FilterCats
				}
				a.store.Devices[i] = in
			}
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "id": in.ID, "code": in.Code})
}

func (a *App) deleteDevice(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ ID string }
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	devs := a.store.Devices[:0]
	for _, d := range a.store.Devices {
		if d.ID != in.ID {
			devs = append(devs, d)
		}
	}
	a.store.Devices = devs
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) lockKid(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		KidID string
		Lock  bool
		Note  string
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
	k.Locked = in.Lock
	k.LockNote = in.Note
	if in.Lock {
		a.audit(r, "khoa", "Khóa thiết bị của "+k.Name)
		a.notifyEvent("khoa", "🔒 Đã khóa thiết bị", k.Name+" đã bị bố mẹ khóa"+noteSuffix(in.Note))
	} else {
		a.audit(r, "mo-khoa", "Mở khóa thiết bị của "+k.Name)
	}
	var modemResults []ModemResult
	if a.store.Modem.AutoCut {
		for i := range a.store.Devices {
			if a.store.Devices[i].KidID == k.ID {
				modemResults = append(modemResults, a.cutDeviceNet(&a.store.Devices[i], in.Lock))
			}
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "modem": modemResults})
}

func (a *App) decideRequest(w http.ResponseWriter, r *http.Request) {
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
	for i := range a.store.Requests {
		req := &a.store.Requests[i]
		if req.ID == in.ID && req.Status == "cho" {
			if in.Approve {
				req.Status = "duyet"
				if k := a.kidByID(req.KidID); k != nil {
					if k.BonusMin == nil {
						k.BonusMin = map[string]int{}
					}
					k.BonusMin[time.Now().Format("2006-01-02")] += req.Min
				}
			} else {
				req.Status = "tu-choi"
			}
			a.audit(r, "duyet-xin-gio", a.kidName(req.KidID)+" xin "+fmt.Sprint(req.Min)+" phút: "+req.Status)
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) saveModem(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		IP       string
		Username string
		Password string
		Brand    string
		Profile  string
		AutoCut  bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.store.Modem.IP = strings.TrimSpace(in.IP)
	a.store.Modem.Username = strings.TrimSpace(in.Username)
	a.store.Modem.Brand = in.Brand
	if in.Profile != "" {
		a.store.Modem.Profile = in.Profile
		a.store.Modem.Brand = in.Profile
	}
	a.store.Modem.AutoCut = in.AutoCut
	if in.Password != "" {
		enc, err := a.encryptModemPassword(in.Password)
		if err != nil {
			w.WriteHeader(500)
			writeJSON(w, map[string]any{"error": "Không mã hoá được mật khẩu modem"})
			return
		}
		a.store.Modem.PasswordEnc = enc
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) modemTest(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	res := a.testModem()
	a.saveLocked()
	writeJSON(w, res)
}

func (a *App) modemCut(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		DeviceID string
		Cut      bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.store.Devices {
		if a.store.Devices[i].ID == in.DeviceID {
			res := a.cutDeviceNet(&a.store.Devices[i], in.Cut)
			a.saveLocked()
			writeJSON(w, res)
			return
		}
	}
	w.WriteHeader(404)
	writeJSON(w, map[string]any{"error": "Không thấy thiết bị"})
}

func (a *App) saveSettings(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		PIN           string
		AdminPassword string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.PIN != "" {
		if len(in.PIN) < 4 || len(in.PIN) > 8 {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": "Mã PIN bố mẹ cần 4–8 ký tự"})
			return
		}
		a.store.PINHash = hashSecret(in.PIN)
	}
	if in.AdminPassword != "" {
		if !strongPassword(in.AdminPassword) {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"error": "Mật khẩu quản trị cần mạnh: ít nhất 10 ký tự, có cả chữ và số (bắt buộc khi điều khiển từ xa)"})
			return
		}
		a.store.AdminHash = hashSecret(in.AdminPassword)
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) backup(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	raw, _ := json.MarshalIndent(a.store, "", "  ")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=quangdev-kids-backup.json")
	w.Write(raw)
}

func (a *App) restore(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var s Store
	if err := readJSON(r, &s); err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "File sao lưu không đúng"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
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
	a.store = &s
	a.saveLocked()
	a.startDNS()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) shutdown(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	writeJSON(w, map[string]any{"ok": true})
	go func() {
		time.Sleep(300 * time.Millisecond)
		os.Exit(0)
	}()
}

// --- Phía bé ---

func (a *App) childDevice(r *http.Request) *Device {
	code := r.URL.Query().Get("code")
	if code == "" {
		var in struct{ Code string }
		readJSON(r, &in)
		code = in.Code
	}
	return a.deviceByCode(code)
}

func (a *App) childState(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	dev := a.childDevice(r)
	if dev == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Mã thiết bị không đúng"})
		return
	}
	kid := a.kidByID(dev.KidID)
	st := a.heartbeat(dev, time.Now())
	a.saveLocked()
	name, color := "", "#1d4ed8"
	if kid != nil {
		name, color = kid.Name, kid.Color
	}
	var tasks []Task
	points, badge := 0, ""
	if kid != nil {
		points, badge = kid.Points, badgeFor(kid.PointsTotal)
		for _, t := range a.store.Tasks {
			if t.KidID == kid.ID && t.Status != "duyet" {
				tasks = append(tasks, t)
			}
		}
	}
	lic := a.licenseStatus(time.Now())
	licenseNotice := ""
	if !lic.CanManage || lic.State == stateGrace {
		// Hết hạn: chỉ thông báo, không khóa cứng thêm thiết bị bé;
		// lịch hiện tại giữ nguyên, PIN bố mẹ vẫn mở khóa được.
		licenseNotice = "Phần mềm quản lý đã hết hạn bản quyền. Con vẫn theo lịch hiện tại; bố mẹ nhập mã PIN để mở khóa và gia hạn bản quyền nhé."
	}
	writeJSON(w, map[string]any{"kid_name": name, "color": color, "device": dev.Name, "state": st,
		"tasks": tasks, "points": points, "badge": badge, "license_notice": licenseNotice})
}

func (a *App) childRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code   string
		Min    int
		Reason string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	dev := a.deviceByCode(in.Code)
	if dev == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Mã thiết bị không đúng"})
		return
	}
	if in.Min <= 0 || in.Min > 120 {
		in.Min = 15
	}
	a.store.Requests = append(a.store.Requests, TimeRequest{
		ID: randID("req-"), KidID: dev.KidID, Min: in.Min, Reason: in.Reason,
		Status: "cho", At: time.Now(),
	})
	a.notifyEvent("xin-gio", "🙏 Bé xin thêm giờ",
		a.kidName(dev.KidID)+" xin thêm "+fmt.Sprint(in.Min)+" phút. Lý do: "+in.Reason)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) childUnlock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string
		PIN  string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	dev := a.deviceByCode(in.Code)
	if dev == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Mã thiết bị không đúng"})
		return
	}
	if hashSecret(in.PIN) != a.store.PINHash {
		a.recordViolation(dev.KidID, "co-mo-khoa", "Nhập sai mã PIN bố mẹ trên "+dev.Name, time.Now())
		a.saveLocked()
		w.WriteHeader(401)
		writeJSON(w, map[string]any{"error": "Sai mã PIN bố mẹ"})
		return
	}
	if k := a.kidByID(dev.KidID); k != nil {
		k.Locked = false
		k.LockNote = ""
		// PIN đúng: cộng 15 phút để bé chơi tiếp nếu đã hết giờ.
		st := a.evaluate(k, time.Now())
		if st.RemainSec <= 0 && st.InPlayWindow {
			if k.BonusMin == nil {
				k.BonusMin = map[string]int{}
			}
			k.BonusMin[time.Now().Format("2006-01-02")] += 15
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}

func main() {
	port := 8795
	if p := os.Getenv("QUANGDEV_KIDS_PORT"); p != "" {
		if v, err := strconv.Atoi(p); err == nil {
			port = v
		}
	}
	app, err := loadApp(dataDir())
	if err != nil {
		fmt.Println("Lỗi dữ liệu:", err)
		os.Exit(1)
	}
	var ln net.Listener
	for p := port; p < port+10; p++ {
		ln, err = net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p))
		if err == nil {
			port = p
			break
		}
	}
	if err != nil {
		fmt.Println("Không mở được cổng:", err)
		os.Exit(1)
	}
	if p := os.Getenv("QUANGDEV_KIDS_DNS_PORT"); p != "" {
		if v, err := strconv.Atoi(p); err == nil {
			app.store.Filter.Port = v
		}
	}
	app.startDNS()
	go app.autoUpdateLoop()
	go app.autoScanLoop()
	go app.guestLoop()
	go app.wifiScheduleLoop()
	app.enforceGuests(time.Now())
	if st := app.getDNSStatus(); st.Running {
		fmt.Printf("Bộ lọc chặn trang nhạy cảm: DNS cổng %d, thiết bị bé đặt DNS về IP laptop %v\n", st.Port, st.LANIPs)
	} else if st.Error != "" {
		fmt.Println("Bộ lọc DNS:", st.Error)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	fmt.Printf("QuangDev Kids v%s đang chạy tại %s\nTrang bé: http://<IP-máy-tính>:%d/be/<mã-thiết-bị>\n", version, url, port)
	if os.Getenv("QUANGDEV_KIDS_NO_BROWSER") == "" {
		openBrowser(url)
	}
	http.Serve(ln, app.routes())
}
