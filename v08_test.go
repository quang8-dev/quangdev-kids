package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestModemProfilesLibrary(t *testing.T) {
	want := []string{"viettel-zte", "viettel-huawei", "vnpt-igate", "fpt", "mobifone", "cmc", "sctv",
		"tplink-archer", "asus", "xiaomi", "tenda", "mercusys", "dlink", "linksys", "netgear",
		"mikrotik", "unifi", "aruba", "khac"}
	for _, id := range want {
		p := modemProfileByID(id)
		if p == nil {
			t.Fatalf("thiếu hồ sơ %s", id)
		}
		if p.DefaultIP == "" || p.Models == "" || p.Menus.MACFilter == "" || p.Menus.DNS == "" ||
			p.Menus.Devices == "" || p.Menus.WifiSchedule == "" || p.Menus.Reboot == "" {
			t.Fatalf("hồ sơ %s thiếu thông tin: %+v", id, p)
		}
		if p.Support != SupportFramework && p.Support != SupportManual {
			t.Fatalf("hồ sơ %s mức hỗ trợ lạ: %s", id, p.Support)
		}
		if p.Support == SupportFramework {
			if _, ok := familySpecs[p.Family]; !ok {
				t.Fatalf("hồ sơ %s họ %s chưa có adapter", id, p.Family)
			}
		}
	}
	if modemProfileByID("xiaomi").DefaultIP != "192.168.31.1" {
		t.Fatal("Xiaomi mặc định 192.168.31.1")
	}
	if modemProfileByID("mikrotik").DefaultIP != "192.168.88.1" {
		t.Fatal("MikroTik mặc định 192.168.88.1")
	}
}

func TestMatchProfilesDetect(t *testing.T) {
	cases := map[string]string{
		"<title>ZTE F670Y</title>":       "viettel-zte",
		"Huawei EchoLife HG8145V5 login": "viettel-huawei",
		"iGate GW040 VNPT":               "vnpt-igate",
		"TP-Link Archer AX55":            "tplink-archer",
		"ASUS RT-AX58U ASUSWRT":          "asus",
		"Xiaomi MiWiFi Redmi":            "xiaomi",
		"MikroTik RouterOS WebFig":       "mikrotik",
		"UniFi Network Ubiquiti":         "unifi",
		"Trang đăng nhập không rõ hãng":  "",
	}
	for text, want := range cases {
		ids := matchProfiles(text)
		if want == "" {
			if len(ids) != 0 {
				t.Fatalf("%q không được đoán hãng, được %v", text, ids)
			}
			continue
		}
		if len(ids) == 0 || ids[0] != want {
			t.Fatalf("%q đoán %v, muốn %s đứng đầu", text, ids, want)
		}
	}
}

func TestModemBaseURLSafety(t *testing.T) {
	if _, err := modemBaseURL("8.8.8.8"); err == nil {
		t.Fatal("không được trỏ modem ra internet")
	}
	if _, err := modemBaseURL("example.com"); err == nil {
		t.Fatal("không được trỏ tên miền internet")
	}
	if u, err := modemBaseURL("192.168.1.1"); err != nil || u != "http://192.168.1.1" {
		t.Fatalf("IP nhà hợp lệ: %s %v", u, err)
	}
}

// modem giả lập theo họ: ghi lại lệnh nhận được.
type fakeModem struct {
	logins   int
	macCmds  []string
	dnsCmds  []string
	controls []string
}

func fakeModemServer(t *testing.T, family string) (*httptest.Server, *fakeModem) {
	t.Helper()
	f := &fakeModem{}
	spec := familySpecs[family]
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		// Họ ASUS dùng chung /apply.cgi cho nhiều lệnh: phân biệt theo form.
		if r.Form.Get("dns1") != "" {
			f.dnsCmds = append(f.dnsCmds, r.Form.Get("dns1")+"/"+r.Form.Get("dns2"))
			fmt.Fprint(w, "success")
			return
		}
		if r.Form.Get("mac") != "" && r.Form.Get("action") != "" {
			f.macCmds = append(f.macCmds, r.Form.Get("action")+":"+r.Form.Get("mac"))
			fmt.Fprint(w, "success saved")
			return
		}
		switch r.URL.Path {
		case spec.loginPath:
			f.logins++
			if spec.basicAuth {
				u, p, ok := r.BasicAuth()
				if !ok || u != "admin" || p != "matkhau-modem" {
					w.WriteHeader(401)
					return
				}
			} else if r.Form.Get(spec.passField) != "matkhau-modem" {
				fmt.Fprint(w, "login failed")
				return
			}
			fmt.Fprint(w, "success logout")
		case spec.macPath:
			f.macCmds = append(f.macCmds, r.Form.Get("action")+":"+r.Form.Get("mac"))
			fmt.Fprint(w, "success saved")
		case spec.dnsPath:
			f.dnsCmds = append(f.dnsCmds, r.Form.Get("dns1")+"/"+r.Form.Get("dns2"))
			fmt.Fprint(w, "success")
		case spec.devicesPath:
			fmt.Fprintln(w, "AA:BB:CC:DD:EE:01 192.168.1.50 5GHz channel 36 rssi -55")
			fmt.Fprintln(w, "AA:BB:CC:DD:EE:02 192.168.1.51 2.4GHz channel 6 signal -82")
		case spec.wifiPath, spec.rebootPath:
			f.controls = append(f.controls, r.Form.Get("action"))
			fmt.Fprint(w, "success")
		default:
			fmt.Fprint(w, "success")
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, f
}

func appWithFakeModem(t *testing.T, profileID, srvURL string) *App {
	t.Helper()
	a := testApp(t)
	enc, err := a.encryptModemPassword("matkhau-modem")
	if err != nil {
		t.Fatal(err)
	}
	a.store.Modem = ModemConfig{IP: srvURL, Username: "admin", PasswordEnc: enc, Profile: profileID, Brand: profileID}
	return a
}

func TestAdapterFamiliesMock(t *testing.T) {
	for _, tc := range []struct{ profile, family string }{
		{"viettel-zte", "zte"}, {"tplink-archer", "tplink"}, {"asus", "asus"},
		{"xiaomi", "xiaomi"}, {"mikrotik", "mikrotik"}, {"netgear", "netgear"},
	} {
		srv, fake := fakeModemServer(t, tc.family)
		a := appWithFakeModem(t, tc.profile, srv.URL)
		ad, err := a.newModemAdapter()
		if err != nil {
			t.Fatalf("%s adapter: %v", tc.profile, err)
		}
		if err := ad.setMACBlock("AA:BB:CC:DD:EE:01", true); err != nil {
			t.Fatalf("%s cắt MAC: %v", tc.profile, err)
		}
		if err := ad.setMACBlock("AA:BB:CC:DD:EE:01", false); err != nil {
			t.Fatalf("%s mở MAC: %v", tc.profile, err)
		}
		if len(fake.macCmds) != 2 || !strings.Contains(fake.macCmds[0], "add-blacklist") ||
			!strings.Contains(fake.macCmds[1], "remove-blacklist") {
			t.Fatalf("%s lệnh MAC sai: %v", tc.profile, fake.macCmds)
		}
		if err := ad.setDNS("1.1.1.3", "1.0.0.3"); err != nil {
			t.Fatalf("%s đổi DNS: %v", tc.profile, err)
		}
		if len(fake.dnsCmds) != 1 || fake.dnsCmds[0] != "1.1.1.3/1.0.0.3" {
			t.Fatalf("%s DNS sai: %v", tc.profile, fake.dnsCmds)
		}
		clients, err := ad.listClients()
		if err != nil || len(clients) != 2 {
			t.Fatalf("%s client: %v %+v", tc.profile, err, clients)
		}
		if clients[0].Band != "5GHz" || clients[0].RSSI != -55 || clients[0].Channel != 36 {
			t.Fatalf("%s client 1 sai: %+v", tc.profile, clients[0])
		}
		if err := ad.control("reboot", nil); err != nil {
			t.Fatalf("%s reboot: %v", tc.profile, err)
		}
	}
}

func TestCutDeviceNetViaProfileAndManualFallback(t *testing.T) {
	srv, _ := fakeModemServer(t, "zte")
	a := appWithFakeModem(t, "viettel-zte", srv.URL)
	dev := &Device{Name: "TV bé", MAC: "AA:BB:CC:DD:EE:09"}
	res := a.cutDeviceNet(dev, true)
	if !res.OK || res.Manual || !dev.NetCut {
		t.Fatalf("cắt tự động qua hồ sơ Viettel ZTE phải OK: %+v", res)
	}
	// Hồ sơ thủ công (UniFi) -> hướng dẫn từng bước theo menu Controller.
	a.store.Modem.Profile = "unifi"
	res = a.cutDeviceNet(dev, false)
	if !res.Manual || len(res.Steps) == 0 || !strings.Contains(strings.Join(res.Steps, " "), "UniFi") {
		t.Fatalf("UniFi phải hướng dẫn thủ công: %+v", res)
	}
}

func TestParseNetshAndChannelRecommend(t *testing.T) {
	cur := parseNetshInterfaces("State : connected\nSSID : NhaPhung-5G\nBSSID : aa:bb:cc:dd:ee:ff\nBand : 5 GHz\nChannel : 36\nSignal : 82%\nReceive rate (Mbps) : 866.7\nAuthentication : WPA2-Personal\n")
	if !cur.Connected || cur.SSID != "NhaPhung-5G" || cur.Channel != 36 || cur.SignalPct != 82 || cur.LinkMbps != 866 {
		t.Fatalf("netsh interfaces sai: %+v", cur)
	}
	nets := parseNetshNetworks("SSID 1 : NhaPhung\nAuthentication : WPA2-Personal\nBSSID 1 : aa:bb:cc:dd:ee:01\nSignal : 90%\nBand : 2.4 GHz\nChannel : 1\nBSSID 2 : aa:bb:cc:dd:ee:02\nSignal : 85%\nBand : 5 GHz\nChannel : 36\nSSID 2 : HangXom\nAuthentication : WPA2-Personal\nBSSID 1 : aa:bb:cc:dd:ee:03\nSignal : 70%\nChannel : 6\n")
	if len(nets) != 3 {
		t.Fatalf("netsh networks phải 3 mạng: %+v", nets)
	}
	// Kênh 1 và 6 đông, kênh 11 trống -> gợi ý 11.
	ch, why := recommendChannel(nets, "2.4GHz")
	if ch != 11 || why == "" {
		t.Fatalf("gợi ý kênh 2.4GHz phải 11, được %d %s", ch, why)
	}
	ch5, _ := recommendChannel(nets, "5GHz")
	if ch5 == 36 {
		t.Fatalf("kênh 5GHz gợi ý không nên trùng kênh đông 36, được %d", ch5)
	}
	cur2, nets2 := parseNmcliWifi("yes:NhaPhung:6:75:WPA2\nno:HangXom:36:60:WPA2\n")
	if !cur2.Connected || cur2.SSID != "NhaPhung" || len(nets2) != 2 {
		t.Fatalf("nmcli sai: %+v %+v", cur2, nets2)
	}
}

func TestWifiAlertsAndSchedule(t *testing.T) {
	now := time.Date(2026, 12, 27, 22, 0, 0, 0, time.Local)
	var hist []NetEvent
	for i := 0; i < 7; i++ {
		hist = append(hist, NetEvent{At: now.Add(-time.Duration(i) * time.Hour), Online: i%2 == 0})
	}
	alerts := wifiDeviceAlerts(-82, hist, now)
	if len(alerts) != 2 {
		t.Fatalf("phải cảnh báo tín hiệu yếu + rớt mạng: %v", alerts)
	}
	if a := wifiDeviceAlerts(-50, nil, now); len(a) != 0 {
		t.Fatalf("tín hiệu tốt không cảnh báo: %v", a)
	}
	s := WifiSchedule{Enabled: true, OffTime: "22:00", OnTime: "06:00", Band: "all"}
	if action, due := wifiScheduleDue(s, now); !due || action != "off" {
		t.Fatalf("22:00 phải tới giờ tắt: %s %v", action, due)
	}
	s.LastDone = "2026-12-27 off"
	if _, due := wifiScheduleDue(s, now); due {
		t.Fatal("đã tắt hôm nay thì không lặp")
	}
	morning := time.Date(2026, 12, 28, 6, 0, 0, 0, time.Local)
	if action, due := wifiScheduleDue(s, morning); !due || action != "on" {
		t.Fatalf("06:00 phải mở lại: %s %v", action, due)
	}
}
