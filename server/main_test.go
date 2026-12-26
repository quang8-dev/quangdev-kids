package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSampleServer(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "cap-nhat.json"), []byte(`{"version":"0.8.0"}`), 0o644)
	h := newHandler(dir)
	for path, want := range map[string]int{
		"/healthz":                     http.StatusOK,
		"/quangdev-kids/cap-nhat.json": http.StatusOK,
		"/quangdev-kids/thu-hoi.json":  http.StatusNotFound,
		"/quangdev-kids/../kids.json":  http.StatusMovedPermanently, // ServeMux lam sach duong dan
		"/khong-co":                    http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Fatalf("%s: nhận %d, muốn %d", path, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/quangdev-kids/cap-nhat.json", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST phải bị chặn: %d", rec.Code)
	}
}
