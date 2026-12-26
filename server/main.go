// Máy chủ cập nhật mẫu cho QuangDev Kids (v0.7) — thành phần triển khai
// sau, khi Phùng có máy chủ/tên miền. Hiện chưa có máy chủ: cập nhật,
// gói quy tắc và thu hồi key dùng file/USB là chính (xem README.md).
//
// Máy chủ chỉ phát ba file JSON do phần mềm QuangDev Kids xuất ra ở máy
// quản trị (gói quy tắc + danh sách thu hồi đã ký số Ed25519):
//
//	GET /quangdev-kids/cap-nhat.json  manifest bản mới (version, link tải)
//	GET /quangdev-kids/thu-hoi.json   danh sách thu hồi key ký số
//	GET /quangdev-kids/quy-tac.json   gói quy tắc lọc/lịch gợi ý ký số
//	GET /healthz                      kiểm tra máy chủ sống
//
// Không chứa khóa riêng, không nhận dữ liệu từ máy khách. Phần mềm
// khách tự xác minh chữ ký bằng khóa công khai ghim trong exe nên máy
// chủ bị sửa file cũng không nạp được gói giả. Chạy thật bắt buộc HTTPS
// (TLS_CERT/TLS_KEY từ certbot, hoặc đặt sau Caddy/nginx).
//
// Biến môi trường: ADDR (mặc định :8443 có TLS, :8080 không TLS),
// DATA_DIR (mặc định ./public), TLS_CERT, TLS_KEY (chứng chỉ HTTPS,
// không phải khóa ký QuangDev Kids — khóa ký không bao giờ lên máy chủ).
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var servedFiles = map[string]string{
	"/quangdev-kids/cap-nhat.json": "cap-nhat.json",
	"/quangdev-kids/thu-hoi.json":  "thu-hoi.json",
	"/quangdev-kids/quy-tac.json":  "quy-tac.json",
}

func newHandler(dataDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	for route, name := range servedFiles {
		route, name := route, name
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "chỉ GET/HEAD", http.StatusMethodNotAllowed)
				return
			}
			f, err := os.Open(filepath.Join(dataDir, name))
			if err != nil {
				http.Error(w, "chưa có file này trên máy chủ", http.StatusNotFound)
				return
			}
			defer f.Close()
			st, err := f.Stat()
			if err != nil || st.IsDir() {
				http.Error(w, "file không đọc được", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeContent(w, r, name, st.ModTime(), f)
		})
	}
	return mux
}

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "./public"
	}
	cert, key := os.Getenv("TLS_CERT"), os.Getenv("TLS_KEY")
	addr := os.Getenv("ADDR")
	if addr == "" {
		if cert != "" && key != "" {
			addr = ":8443"
		} else {
			addr = ":8080"
		}
	}
	srv := &http.Server{
		Addr: addr, Handler: newHandler(dataDir),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if cert != "" && key != "" {
		log.Printf("QuangDev Kids update server HTTPS %s, dữ liệu %s", addr, dataDir)
		log.Fatal(srv.ListenAndServeTLS(cert, key))
	}
	log.Printf("QuangDev Kids update server HTTP %s (chỉ thử nội bộ; chạy thật dùng HTTPS), dữ liệu %s", addr, dataDir)
	log.Fatal(srv.ListenAndServe())
}
