package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func testAppWithKid(t *testing.T) (*App, string) {
	t.Helper()
	a, err := loadApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	kid := Kid{ID: "kid-1", Name: "Bé An", Age: 8, Plans: defaultPlans(), BonusMin: map[string]int{}}
	// Mở khung chơi cả ngày để test khóa do agent/quy tắc, không do lịch.
	for d := 0; d < 7; d++ {
		kid.Plans[d] = DayPlan{StudyStart: "00:00", StudyEnd: "00:00", PlayStart: "00:00", PlayEnd: "23:59", LimitMin: 600, Bedtime: "23:59"}
	}
	a.store.Kids = append(a.store.Kids, kid)
	return a, kid.ID
}

func callJSON(t *testing.T, h http.Handler, path, token, agentToken string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, bytes.NewReader(raw))
	if token != "" {
		req.Header.Set("X-Token", token)
	}
	if agentToken != "" {
		req.Header.Set("X-Agent-Token", agentToken)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func parentToken(t *testing.T, h http.Handler) string {
	t.Helper()
	code, out := callJSON(t, h, "/api/login", "", "", map[string]any{"Password": defaultAdminPassword})
	if code != 200 {
		t.Fatalf("login %d %v", code, out)
	}
	return out["token"].(string)
}

func pairAgent(t *testing.T, a *App, h http.Handler, kidID string) (string, string) {
	t.Helper()
	tok := parentToken(t, h)
	code, out := callJSON(t, h, "/api/agent/pair-code", tok, "", map[string]any{"kid_id": kidID})
	if code != 200 {
		t.Fatalf("pair-code %d %v", code, out)
	}
	pairCode := out["code"].(string)
	code, out = callJSON(t, h, "/api/agent/pair", "", "", map[string]any{
		"code": pairCode, "name": "Điện thoại của An", "platform": "android",
		"model": "Pixel", "app_version": "0.5.0", "mac": "AA:BB:CC:DD:EE:FF",
	})
	if code != 200 {
		t.Fatalf("pair %d %v", code, out)
	}
	// Mã dùng một lần: ghép lại phải bị từ chối.
	if code2, _ := callJSON(t, h, "/api/agent/pair", "", "", map[string]any{"code": pairCode}); code2 != 401 {
		t.Fatalf("mã ghép nối dùng lại phải bị 401, nhận %d", code2)
	}
	return out["agent_id"].(string), out["token"].(string)
}

func TestAgentPairSyncLockAndRules(t *testing.T) {
	a, kidID := testAppWithKid(t)
	h := a.routes()
	agentID, agentTok := pairAgent(t, a, h, kidID)
	tok := parentToken(t, h)

	// Quy tắc: YouTube 30 phút, TikTok cấm, Duolingo trắng.
	for _, rule := range []AppRule{
		{Package: "com.google.android.youtube", Name: "YouTube", Mode: "gioi-han", LimitMin: 30},
		{Package: "com.zhiliaoapp.musically", Name: "TikTok", Mode: "cam"},
		{Package: "com.duolingo", Name: "Duolingo", Mode: "trang"},
	} {
		if code, out := callJSON(t, h, "/api/agent/app-rule", tok, "", map[string]any{"kid_id": kidID, "rule": rule}); code != 200 {
			t.Fatalf("app-rule %d %v", code, out)
		}
	}

	// Đồng bộ: YouTube đã dùng 31 phút -> blocked; TikTok blocked; Duolingo không.
	code, out := callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{
		"battery": 80, "network_type": "wifi", "mac": "AA:BB:CC:DD:EE:FF",
		"usage": []map[string]any{
			{"package": "com.google.android.youtube", "name": "YouTube", "sec_today": 31 * 60},
			{"package": "com.duolingo", "name": "Duolingo", "sec_today": 50 * 60},
		},
	})
	if code != 200 || out["locked"] != false {
		t.Fatalf("sync %d %v", code, out)
	}
	rules := out["app_rules"].([]any)
	blocked := map[string]bool{}
	for _, r := range rules {
		m := r.(map[string]any)
		blocked[m["package"].(string)] = m["blocked"].(bool)
	}
	if !blocked["com.google.android.youtube"] || !blocked["com.zhiliaoapp.musically"] || blocked["com.duolingo"] {
		t.Fatalf("blocked sai: %v", blocked)
	}
	if out["pin_hash"] != a.store.PINHash {
		t.Fatal("sync phải trả pin_hash cho mở khóa offline")
	}

	// Bố mẹ khóa riêng thiết bị -> sync kế tiếp locked + nhận lệnh lock.
	callJSON(t, h, "/api/agent/command", tok, "", map[string]any{"id": agentID, "action": "lock", "note": "Ăn cơm"})
	_, out = callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{"network_type": "wifi"})
	if out["locked"] != true {
		t.Fatalf("sau lệnh khóa phải locked: %v", out)
	}
	if cmds := out["commands"].([]any); len(cmds) != 1 {
		t.Fatalf("phải nhận 1 lệnh, nhận %v", cmds)
	}
	// Lệnh chỉ gửi một lần.
	_, out = callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{"network_type": "wifi"})
	if cmds, ok := out["commands"].([]any); ok && len(cmds) != 0 {
		t.Fatalf("lệnh không được gửi lặp: %v", cmds)
	}
	// Token sai bị từ chối.
	if code, _ := callJSON(t, h, "/api/agent/sync", "", "token-sai", map[string]any{}); code != 401 {
		t.Fatalf("token sai phải 401, nhận %d", code)
	}
}

func TestAgentBypassAlerts(t *testing.T) {
	a, kidID := testAppWithKid(t)
	h := a.routes()
	_, agentTok := pairAgent(t, a, h, kidID)
	callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{
		"vpn": true, "dns": "dns.google", "mac": "11:22:33:44:55:66", "network_type": "cellular",
	})
	kinds := map[string]bool{}
	for _, al := range a.store.AgentAlerts {
		kinds[al.Kind] = true
	}
	for _, want := range []string{"vpn", "doi-dns", "doi-mac", "mang-di-dong", "ghep-noi"} {
		if !kinds[want] {
			t.Errorf("thiếu cảnh báo %s (có %v)", want, kinds)
		}
	}
	// Chống lặp: đồng bộ lại ngay không nhân đôi cảnh báo vpn.
	before := len(a.store.AgentAlerts)
	callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{"vpn": true, "network_type": "wifi"})
	if len(a.store.AgentAlerts) != before {
		t.Errorf("cảnh báo lặp trong 30 phút phải bị chặn: %d -> %d", before, len(a.store.AgentAlerts))
	}
}

func TestAgentLocationZones(t *testing.T) {
	a, kidID := testAppWithKid(t)
	h := a.routes()
	agentID, agentTok := pairAgent(t, a, h, kidID)
	tok := parentToken(t, h)
	// Vùng Nhà quanh Hồ Gươm.
	callJSON(t, h, "/api/agent/zone", tok, "", map[string]any{"zone": SafeZone{
		KidID: kidID, Name: "Nhà", Lat: 21.0285, Lng: 105.8542, RadiusM: 300,
	}})
	loc := map[string]any{"lat": 21.0286, "lng": 105.8543, "acc": 10}
	// Chưa bật vị trí: máy chủ không lưu toạ độ.
	callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{"network_type": "wifi", "location": loc})
	if ag := a.agentByID(agentID); ag.LastLat != 0 {
		t.Fatal("vị trí tắt thì không được lưu toạ độ")
	}
	// Bật vị trí -> vào vùng Nhà; đi xa -> ra vùng.
	on := true
	callJSON(t, h, "/api/agent/save", tok, "", map[string]any{"id": agentID, "location_enabled": on})
	_, out := callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{"network_type": "wifi", "location": loc})
	if out["location_enabled"] != true {
		t.Fatal("sync phải báo location_enabled=true")
	}
	if ag := a.agentByID(agentID); ag.InsideZone != "Nhà" {
		t.Fatalf("phải ở trong vùng Nhà, nhận %q", ag.InsideZone)
	}
	callJSON(t, h, "/api/agent/sync", "", agentTok, map[string]any{
		"network_type": "wifi",
		"location":     map[string]any{"lat": 21.1000, "lng": 105.9000, "acc": 10},
	})
	kinds := map[string]bool{}
	for _, al := range a.store.AgentAlerts {
		kinds[al.Kind] = true
	}
	if !kinds["vao-vung"] || !kinds["ra-vung"] {
		t.Errorf("thiếu cảnh báo vào/ra vùng: %v", kinds)
	}
	// Tắt vị trí -> xoá toạ độ đã lưu.
	off := false
	callJSON(t, h, "/api/agent/save", tok, "", map[string]any{"id": agentID, "location_enabled": off})
	if ag := a.agentByID(agentID); ag.LastLat != 0 || ag.InsideZone != "" {
		t.Fatal("tắt vị trí phải xoá toạ độ đã lưu")
	}
}

func TestHaversineAndZone(t *testing.T) {
	if d := haversineM(21.0285, 105.8542, 21.0285, 105.8542); d != 0 {
		t.Fatalf("cùng điểm khoảng cách phải 0, nhận %v", d)
	}
	// ~1 km về phía bắc.
	if d := haversineM(21.0285, 105.8542, 21.0375, 105.8542); d < 900 || d > 1100 {
		t.Fatalf("khoảng cách 0.009 độ vĩ phải ~1km, nhận %v", d)
	}
	_ = time.Now
}
