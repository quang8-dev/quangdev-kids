package main

import (
	"fmt"
	"html"
	"net/http"
	"sort"
	"strings"
)

func categoryInfos() []map[string]any {
	out := []map[string]any{}
	for _, c := range filterCategories {
		out = append(out, map[string]any{
			"id": c.ID, "label": c.Label, "desc": c.Desc, "count": len(c.Domains),
		})
	}
	return out
}

func recentBlockLog(log []BlockEntry) []BlockEntry {
	out := append([]BlockEntry{}, log...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

// Trang chặn thân thiện hiện cho bé khi vào trang bị chặn.
func (a *App) serveBlockPage(w http.ResponseWriter, r *http.Request, domain string) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	category := ""
	if domain != "" {
		a.mu.Lock()
		d := a.decideFilter(domain, nil, nil)
		a.mu.Unlock()
		if d.Blocked {
			category = d.Category
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="vi"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Trang này đã bị chặn — QuangDev Kids</title>
<style>body{margin:0;font-family:system-ui,'Segoe UI',Roboto,Arial,sans-serif;background:#0b1e3a;color:#eef4ff;
display:flex;min-height:100vh;align-items:center;justify-content:center;text-align:center;padding:24px}
.box{max-width:640px;background:#122c55;border:1px solid #27497e;border-radius:18px;padding:36px}
h1{font-size:40px;margin:12px 0}.muted{color:#bcd2f5}.domain{color:#ffd75e;font-weight:700;word-break:break-all}
.shield{font-size:72px}</style></head><body><div class="box">
<div class="shield">🛡️</div>
<h1>Trang này không phù hợp với con</h1>
<p>Trang <span class="domain">%s</span> đã được bố mẹ chặn%s để bảo vệ con.</p>
<p class="muted">Con hãy quay lại học bài hoặc chơi những trang bố mẹ cho phép nhé.
Nếu con nghĩ đây là nhầm lẫn, hãy nói với bố mẹ để bố mẹ mở trang này.</p>
</div></body></html>`,
		html.EscapeString(domain),
		map[bool]string{true: " (nhóm " + html.EscapeString(category) + ")", false: ""}[category != ""])
}

func (a *App) saveFilter(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Enabled      bool
		Port         int
		FallbackPort int
		Upstream     string // cách nhau dấu phẩy
		SafeSearch   bool
		LogAllowed   bool
	}
	readJSON(r, &in)
	a.mu.Lock()
	cfg := &a.store.Filter
	cfg.Enabled = in.Enabled
	if in.Port > 0 && in.Port < 65536 {
		cfg.Port = in.Port
	}
	if in.FallbackPort >= 0 && in.FallbackPort < 65536 {
		cfg.FallbackPort = in.FallbackPort
	}
	if strings.TrimSpace(in.Upstream) != "" {
		var ups []string
		for _, u := range strings.Split(in.Upstream, ",") {
			if u = strings.TrimSpace(u); u != "" {
				ups = append(ups, u)
			}
		}
		if len(ups) > 0 {
			cfg.Upstream = ups
		}
	}
	cfg.SafeSearch = in.SafeSearch
	cfg.LogAllowed = in.LogAllowed
	a.saveLocked()
	a.mu.Unlock()
	a.startDNS()
	writeJSON(w, map[string]any{"ok": true, "dns": a.getDNSStatus()})
}

// Bật/tắt nhóm nội dung theo bé hoặc theo thiết bị (device_id rỗng = theo bé;
// follow_kid=true xoá thiết lập riêng của thiết bị).
func (a *App) saveFilterCats(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		KidID     string
		DeviceID  string
		Cats      map[string]bool
		FollowKid bool `json:"follow_kid"`
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.DeviceID != "" {
		for i := range a.store.Devices {
			if a.store.Devices[i].ID == in.DeviceID {
				if in.FollowKid {
					a.store.Devices[i].FilterCats = nil
				} else {
					a.store.Devices[i].FilterCats = in.Cats
				}
				a.saveLocked()
				writeJSON(w, map[string]any{"ok": true})
				return
			}
		}
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không thấy thiết bị"})
		return
	}
	k := a.kidByID(in.KidID)
	if k == nil {
		w.WriteHeader(404)
		writeJSON(w, map[string]any{"error": "Không thấy bé"})
		return
	}
	k.FilterCats = in.Cats
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

// Thêm/xoá một tên miền trong danh sách cấm riêng hoặc danh sách trắng.
func (a *App) saveFilterList(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Kind   string // block | white
		Domain string
		Remove bool
	}
	readJSON(r, &in)
	domain, err := normalizeDomain(in.Domain)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	list := &a.store.Filter.CustomBlock
	if in.Kind == "white" {
		list = &a.store.Filter.Whitelist
	}
	if in.Remove {
		out := (*list)[:0]
		for _, d := range *list {
			if d != domain {
				out = append(out, d)
			}
		}
		*list = out
	} else {
		found := false
		for _, d := range *list {
			if d == domain {
				found = true
			}
		}
		if !found {
			*list = append(*list, domain)
			sort.Strings(*list)
		}
	}
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "domain": domain})
}

// Nhập danh sách tên miền (mỗi dòng một tên miền, # là chú thích).
func (a *App) importFilterList(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Kind string
		Text string
	}
	readJSON(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	list := &a.store.Filter.CustomBlock
	if in.Kind == "white" {
		list = &a.store.Filter.Whitelist
	}
	existing := map[string]bool{}
	for _, d := range *list {
		existing[d] = true
	}
	added, skipped := 0, 0
	for _, line := range strings.Split(in.Text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		d, err := normalizeDomain(line)
		if err != nil || existing[d] {
			skipped++
			continue
		}
		existing[d] = true
		*list = append(*list, d)
		added++
	}
	sort.Strings(*list)
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true, "added": added, "skipped": skipped})
}

func (a *App) exportFilterList(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	kind := r.URL.Query().Get("kind")
	a.mu.Lock()
	list := a.store.Filter.CustomBlock
	name := "quangdev-kids-danh-sach-cam.txt"
	if kind == "white" {
		list = a.store.Filter.Whitelist
		name = "quangdev-kids-danh-sach-trang.txt"
	}
	a.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+name)
	fmt.Fprintf(w, "# QuangDev Kids — %s\n%s\n", name, strings.Join(list, "\n"))
}

// Kiểm tra thử một tên miền: bị chặn bởi quy tắc nào, cho bé/thiết bị nào.
func (a *App) testFilter(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		Domain   string
		KidID    string
		DeviceID string
	}
	readJSON(r, &in)
	domain, err := normalizeDomain(in.Domain)
	if err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var kid *Kid
	var dev *Device
	if in.DeviceID != "" {
		for i := range a.store.Devices {
			if a.store.Devices[i].ID == in.DeviceID {
				dev = &a.store.Devices[i]
				kid = a.kidByID(dev.KidID)
			}
		}
	} else if in.KidID != "" {
		kid = a.kidByID(in.KidID)
	}
	writeJSON(w, a.decideFilter(domain, kid, dev))
}

func (a *App) clearBlockLog(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.store.BlockLog = nil
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}
