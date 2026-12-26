// Agent giả lập để kiểm chứng giao thức QuangDev Kids v0.5 khi chưa có APK thật.
// Cách dùng:
//
//	go run ./cmd/agent-sim -server http://127.0.0.1:8795 -code <mã ghép nối>
//
// Chương trình ghép nối, đồng bộ vài lần (kèm báo cáo ứng dụng, VPN, vị trí)
// và in trạng thái khóa/quy tắc nhận từ máy chủ.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"
)

func post(server, path, agentToken string, body any) map[string]any {
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", server+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if agentToken != "" {
		req.Header.Set("X-Agent-Token", agentToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	fmt.Printf("%s -> %d %s\n", path, resp.StatusCode, string(data))
	var out map[string]any
	json.Unmarshal(data, &out)
	return out
}

func main() {
	server := flag.String("server", "http://127.0.0.1:8795", "địa chỉ máy chủ QuangDev Kids")
	code := flag.String("code", "", "mã ghép nối bố mẹ tạo trong phần mềm")
	name := flag.String("name", "Điện thoại giả lập", "tên thiết bị")
	flag.Parse()
	if *code == "" {
		panic("thiếu -code")
	}
	pair := post(*server, "/api/agent/pair", "", map[string]any{
		"code": *code, "name": *name, "platform": "android",
		"model": "Agent giả lập", "app_version": "0.5.0-sim", "mac": "AA:BB:CC:DD:EE:FF",
	})
	token, _ := pair["token"].(string)
	if token == "" {
		panic("ghép nối thất bại")
	}
	for i := 0; i < 3; i++ {
		post(*server, "/api/agent/sync", token, map[string]any{
			"battery": 85 - i, "vpn": i == 2, "network_type": "wifi",
			"mac": "AA:BB:CC:DD:EE:FF", "foreground_package": "com.google.android.youtube",
			"usage": []map[string]any{
				{"package": "com.google.android.youtube", "name": "YouTube", "sec_today": (20 + i*10) * 60},
			},
			"location": map[string]any{"lat": 21.0286, "lng": 105.8543, "acc": 12},
		})
		time.Sleep(time.Second)
	}
	fmt.Println("Agent giả lập xong: kiểm tra trang bố mẹ mục Agent Android.")
}
