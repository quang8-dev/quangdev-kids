package main

// Thông báo cho bố mẹ qua Telegram bot / email SMTP do bố mẹ tự cấu hình.
// Token bot và mật khẩu email lưu mã hoá AES-GCM local như mật khẩu modem,
// không bao giờ trả về giao diện, không ghi log. Chỉ gửi tới kênh bố mẹ
// tự nhập; không gửi dữ liệu đi đâu khác.

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"strings"
	"time"
)

type NotifyConfig struct {
	TelegramEnabled  bool            `json:"telegram_enabled"`
	TelegramTokenEnc string          `json:"telegram_token_enc"`
	TelegramChatID   string          `json:"telegram_chat_id"`
	EmailEnabled     bool            `json:"email_enabled"`
	SMTPHost         string          `json:"smtp_host"`
	SMTPPort         int             `json:"smtp_port"`
	SMTPUser         string          `json:"smtp_user"`
	SMTPPassEnc      string          `json:"smtp_pass_enc"`
	EmailFrom        string          `json:"email_from"`
	EmailTo          string          `json:"email_to"`
	Events           map[string]bool `json:"events"` // vi-pham|xin-gio|thiet-bi-la|trang-chan|khoa
}

func defaultNotifyConfig() NotifyConfig {
	return NotifyConfig{
		SMTPPort: 587,
		Events: map[string]bool{
			"vi-pham": true, "xin-gio": true, "thiet-bi-la": true,
			"trang-chan": false, "khoa": true, "lach": true,
		},
	}
}

type NotifyLog struct {
	At      time.Time `json:"at"`
	Channel string    `json:"channel"` // telegram | email
	Event   string    `json:"event"`
	Title   string    `json:"title"`
	OK      bool      `json:"ok"`
	Result  string    `json:"result"`
}

func (a *App) kidName(id string) string {
	if k := a.kidByID(id); k != nil {
		return k.Name
	}
	return id
}

// notifyEvent: gọi khi đang giữ a.mu. Gửi bất đồng bộ để không chặn xử lý;
// nhật ký gửi được ghi lại sau khi gửi xong.
func (a *App) notifyEvent(event, title, body string) {
	cfg := a.store.Notify
	if !cfg.Events[event] {
		return
	}
	if !cfg.TelegramEnabled && !cfg.EmailEnabled {
		return
	}
	go a.dispatchNotify(cfg, event, title, body)
}

func (a *App) dispatchNotify(cfg NotifyConfig, event, title, body string) {
	text := title + "\n" + body + "\n— QuangDev Kids " + time.Now().Format("15:04 02/01/2006")
	if cfg.TelegramEnabled {
		err := a.sendTelegram(cfg, text)
		a.logNotify("telegram", event, title, err)
	}
	if cfg.EmailEnabled {
		err := a.sendEmail(cfg, title, text)
		a.logNotify("email", event, title, err)
	}
}

func (a *App) logNotify(channel, event, title string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := NotifyLog{At: time.Now(), Channel: channel, Event: event, Title: title, OK: err == nil, Result: "Đã gửi"}
	if err != nil {
		l.Result = err.Error()
	}
	a.store.NotifyLogs = append(a.store.NotifyLogs, l)
	if len(a.store.NotifyLogs) > 200 {
		a.store.NotifyLogs = a.store.NotifyLogs[len(a.store.NotifyLogs)-200:]
	}
	a.saveLocked()
}

// telegramAPIBase đổi được khi kiểm thử bằng máy chủ giả lập.
var telegramAPIBase = "https://api.telegram.org"

func (a *App) sendTelegram(cfg NotifyConfig, text string) error {
	token, err := a.decryptModemPassword(cfg.TelegramTokenEnc)
	if err != nil || token == "" {
		return fmt.Errorf("chưa nhập token bot Telegram")
	}
	if strings.TrimSpace(cfg.TelegramChatID) == "" {
		return fmt.Errorf("chưa nhập chat id Telegram")
	}
	payload, _ := json.Marshal(map[string]any{"chat_id": cfg.TelegramChatID, "text": text})
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Post(telegramAPIBase+"/bot"+token+"/sendMessage", "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("không gửi được Telegram: %v", err)
	}
	defer resp.Body.Close()
	var out struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if !out.OK {
		return fmt.Errorf("Telegram từ chối: %s", out.Description)
	}
	return nil
}

// smtpSendFn đổi được khi kiểm thử.
var smtpSendFn = func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	host, _, _ := net.SplitHostPort(addr)
	if strings.HasSuffix(addr, ":465") { // SSL trực tiếp
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host})
		if err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer c.Close()
		if auth != nil {
			if err := c.Auth(auth); err != nil {
				return err
			}
		}
		if err := c.Mail(from); err != nil {
			return err
		}
		for _, t := range to {
			if err := c.Rcpt(t); err != nil {
				return err
			}
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(msg); err != nil {
			return err
		}
		return w.Close()
	}
	return smtp.SendMail(addr, auth, from, to, msg) // STARTTLS khi máy chủ hỗ trợ
}

func (a *App) sendEmail(cfg NotifyConfig, subject, body string) error {
	if cfg.SMTPHost == "" || cfg.EmailTo == "" {
		return fmt.Errorf("chưa cấu hình máy chủ email / địa chỉ nhận")
	}
	pass, err := a.decryptModemPassword(cfg.SMTPPassEnc)
	if err != nil {
		return fmt.Errorf("không giải mã được mật khẩu email")
	}
	from := cfg.EmailFrom
	if from == "" {
		from = cfg.SMTPUser
	}
	port := cfg.SMTPPort
	if port == 0 {
		port = 587
	}
	var auth smtp.Auth
	if cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", cfg.SMTPUser, pass, cfg.SMTPHost)
	}
	msg := []byte("From: " + from + "\r\nTo: " + cfg.EmailTo + "\r\nSubject: " +
		encodeSubject(subject) + "\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + body + "\r\n")
	addr := fmt.Sprintf("%s:%d", cfg.SMTPHost, port)
	if err := smtpSendFn(addr, auth, from, []string{cfg.EmailTo}, msg); err != nil {
		return fmt.Errorf("không gửi được email: %v", err)
	}
	return nil
}

func encodeSubject(s string) string {
	// RFC 2047 base64 cho tiêu đề tiếng Việt.
	const b64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	raw := []byte(s)
	var sb strings.Builder
	sb.WriteString("=?UTF-8?B?")
	for i := 0; i < len(raw); i += 3 {
		var v uint32
		n := 0
		for j := 0; j < 3 && i+j < len(raw); j++ {
			v = v<<8 | uint32(raw[i+j])
			n++
		}
		v <<= uint(8 * (3 - n))
		for j := 0; j < 4; j++ {
			if j <= n {
				sb.WriteByte(b64[(v>>uint(18-6*j))&63])
			} else {
				sb.WriteByte('=')
			}
		}
	}
	sb.WriteString("?=")
	return sb.String()
}

// --- API ---

func (a *App) saveNotify(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct {
		TelegramEnabled bool
		TelegramToken   string
		TelegramChatID  string
		EmailEnabled    bool
		SMTPHost        string
		SMTPPort        int
		SMTPUser        string
		SMTPPass        string
		EmailFrom       string
		EmailTo         string
		Events          map[string]bool
	}
	if err := readJSON(r, &in); err != nil {
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Dữ liệu không đúng"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg := &a.store.Notify
	cfg.TelegramEnabled = in.TelegramEnabled
	cfg.TelegramChatID = strings.TrimSpace(in.TelegramChatID)
	cfg.EmailEnabled = in.EmailEnabled
	cfg.SMTPHost = strings.TrimSpace(in.SMTPHost)
	cfg.SMTPPort = in.SMTPPort
	cfg.SMTPUser = strings.TrimSpace(in.SMTPUser)
	cfg.EmailFrom = strings.TrimSpace(in.EmailFrom)
	cfg.EmailTo = strings.TrimSpace(in.EmailTo)
	if in.Events != nil {
		cfg.Events = in.Events
	}
	if in.TelegramToken != "" {
		enc, err := a.encryptModemPassword(strings.TrimSpace(in.TelegramToken))
		if err != nil {
			w.WriteHeader(500)
			writeJSON(w, map[string]any{"error": "Không mã hoá được token"})
			return
		}
		cfg.TelegramTokenEnc = enc
	}
	if in.SMTPPass != "" {
		enc, err := a.encryptModemPassword(in.SMTPPass)
		if err != nil {
			w.WriteHeader(500)
			writeJSON(w, map[string]any{"error": "Không mã hoá được mật khẩu email"})
			return
		}
		cfg.SMTPPassEnc = enc
	}
	a.audit(r, "cau-hinh-thong-bao", "Cập nhật kênh thông báo bố mẹ")
	a.saveLocked()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) testNotify(w http.ResponseWriter, r *http.Request) {
	if !a.needAuth(w, r) {
		return
	}
	var in struct{ Channel string }
	readJSON(r, &in)
	a.mu.Lock()
	cfg := a.store.Notify
	a.mu.Unlock()
	text := "🔔 QuangDev Kids: gửi thử thông báo thành công. Từ nay bố mẹ sẽ nhận tin tại đây."
	var err error
	switch in.Channel {
	case "telegram":
		err = a.sendTelegram(cfg, text)
	case "email":
		err = a.sendEmail(cfg, "QuangDev Kids — gửi thử", text)
	default:
		w.WriteHeader(400)
		writeJSON(w, map[string]any{"error": "Kênh không đúng"})
		return
	}
	a.logNotify(in.Channel, "gui-thu", "Gửi thử thông báo", err)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "message": "Đã gửi thử, kiểm tra Telegram/email của bố mẹ"})
}

func notifyView(cfg NotifyConfig) map[string]any {
	return map[string]any{
		"telegram_enabled": cfg.TelegramEnabled, "telegram_chat_id": cfg.TelegramChatID,
		"has_telegram_token": cfg.TelegramTokenEnc != "",
		"email_enabled":      cfg.EmailEnabled, "smtp_host": cfg.SMTPHost, "smtp_port": cfg.SMTPPort,
		"smtp_user": cfg.SMTPUser, "email_from": cfg.EmailFrom, "email_to": cfg.EmailTo,
		"has_smtp_pass": cfg.SMTPPassEnc != "", "events": cfg.Events,
	}
}

func recentNotifyLogs(logs []NotifyLog) []NotifyLog {
	if len(logs) > 30 {
		logs = logs[len(logs)-30:]
	}
	out := append([]NotifyLog{}, logs...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func recentAuditLogs(logs []AuditLog) []AuditLog {
	if len(logs) > 50 {
		logs = logs[len(logs)-50:]
	}
	out := append([]AuditLog{}, logs...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (a *App) meView(r *http.Request) map[string]any {
	tok := r.Header.Get("X-Token")
	if s, ok := a.tokens[tok]; ok {
		return map[string]any{"name": s.Name, "role": s.Role, "username": s.Username}
	}
	return map[string]any{"name": "Quản trị gốc", "role": "quan-tri", "username": "admin"}
}
