// sms-webhook：接收 SmsForwarder 及任意 SMS 推送的 Webhook 收件箱（端口 3008）
package main

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Message struct {
	ID         string         `json:"id"`
	ReceivedAt time.Time      `json:"received_at"`
	Time       string         `json:"time,omitempty"`
	From       string         `json:"from,omitempty"`
	Content    string         `json:"content,omitempty"`
	Device     string         `json:"device,omitempty"`
	SIM        string         `json:"sim,omitempty"`
	Type       string         `json:"type,omitempty"`
	Codes      []string       `json:"codes,omitempty"`
	Fields     map[string]any `json:"fields,omitempty"`
	Raw        string         `json:"raw,omitempty"`
	SourceIP   string         `json:"source_ip,omitempty"`
	UserAgent  string         `json:"user_agent,omitempty"`
}

var viewPassword string

var (
	mu       sync.Mutex
	messages []Message
	dataFile string
	seq      int
)

var codeRe = regexp.MustCompile(`(?i)(?:验证码|校验码|动态码|确认码|安全码|code|otp)[^0-9A-Za-z]{0,6}([0-9]{4,8})`)
var codeRe2 = regexp.MustCompile(`\b([0-9]{4,8})\b`)

func extractCodes(content string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range codeRe.FindAllStringSubmatch(content, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	for _, m := range codeRe2.FindAllStringSubmatch(content, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

func load() {
	f, err := os.Open(dataFile)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var m Message
		if json.Unmarshal([]byte(line), &m) == nil {
			messages = append(messages, m)
		}
	}
}

func appendMessage(m Message) string {
	mu.Lock()
	defer mu.Unlock()
	if m.ID == "" {
		seq++
		m.ID = fmt.Sprintf("%s-%d", time.Now().Format("20060102-150405"), seq)
	}
	messages = append(messages, m)
	if len(messages) > 5000 {
		messages = messages[len(messages)-5000:]
	}
	if f, err := os.OpenFile(dataFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
		b, _ := json.Marshal(m)
		_, _ = f.Write(append(b, '\n'))
		_ = f.Close()
	}
	return m.ID
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch t := v.(type) {
			case string:
				if strings.TrimSpace(t) != "" {
					return t
				}
			case float64:
				if t == float64(int64(t)) {
					return fmt.Sprintf("%d", int64(t))
				}
				return fmt.Sprintf("%v", t)
			default:
				b, _ := json.Marshal(t)
				return string(b)
			}
		}
	}
	for _, k := range keys {
		for mk, v := range m {
			if strings.EqualFold(mk, k) && v != nil {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					return s
				}
			}
		}
	}
	return ""
}

func buildMessage(fields map[string]any, raw string, r *http.Request) Message {
	m := Message{ReceivedAt: time.Now(), Fields: fields, Raw: raw, SourceIP: clientIP(r), UserAgent: r.UserAgent()}
	m.Content = firstStr(fields, "content", "msg", "message", "text", "sms", "body", "短信内容", "内容")
	m.From = firstStr(fields, "from", "sender", "phone", "number", "address", "originatingAddress", "发件人", "号码")
	m.Time = firstStr(fields, "timestamp", "time", "date", "received_at", "sent_time", "receive_time", "时间")
	m.Device = firstStr(fields, "device_name", "deviceName", "device", "devicename", "device_mark", "deviceMark", "设备")
	m.SIM = firstStr(fields, "sim_info", "simInfo", "sim", "sim_slot", "simSlot", "sub_id", "card_slot", "cardSlot", "卡槽")
	m.Type = firstStr(fields, "sms_type", "type", "msg_type", "类型")
	if m.Content == "" && raw != "" {
		m.Content = raw
	}
	return m
}

func clientIP(r *http.Request) string {
	host := strings.TrimSpace(r.RemoteAddr)
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return strings.Trim(host, "[]")
}

func handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeJSON(w, 200, map[string]any{"ok": true, "hint": "POST SMS JSON/form/text here", "messages": len(messages)})
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	ct := r.Header.Get("Content-Type")
	raw := strings.TrimSpace(string(body))
	var added []Message
	if strings.Contains(ct, "application/json") || strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[") {
		var v any
		if err := json.Unmarshal(body, &v); err == nil {
			switch t := v.(type) {
			case map[string]any:
				added = append(added, buildMessage(t, raw, r))
			case []any:
				for _, it := range t {
					if mp, ok := it.(map[string]any); ok {
						added = append(added, buildMessage(mp, raw, r))
					}
				}
			}
		}
	}
	if len(added) == 0 {
		_ = r.ParseForm()
		if len(r.PostForm) > 0 || len(r.Form) > 0 {
			fields := map[string]any{}
			for k, vals := range r.Form {
				if len(vals) > 0 {
					fields[k] = vals[0]
				}
			}
			added = append(added, buildMessage(fields, raw, r))
		} else if raw != "" {
			added = append(added, buildMessage(map[string]any{"content": raw}, raw, r))
		}
	}
	if len(added) == 0 {
		writeJSON(w, 400, map[string]any{"ok": false, "error": "empty or unrecognized payload"})
		return
	}
	lastID := ""
	for _, m := range added {
		lastID = appendMessage(m)
		log.Printf("sms received: from=%q codes=%v len=%d device=%q", m.From, m.Codes, len(m.Content), m.Device)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "received": len(added), "id": lastID})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func filterMessages(r *http.Request) []Message {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	from := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("from")))
	hours := 0
	fmt.Sscanf(r.URL.Query().Get("hours"), "%d", &hours)
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		fmt.Sscanf(v, "%d", &limit)
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	mu.Lock()
	out := make([]Message, 0, len(messages))
	cutoff := time.Time{}
	if hours > 0 {
		cutoff = time.Now().Add(-time.Duration(hours) * time.Hour)
	}
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if !cutoff.IsZero() && m.ReceivedAt.Before(cutoff) {
			continue
		}
		if from != "" && !strings.Contains(strings.ToLower(m.From), from) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(m.Content + " " + m.From + " " + m.Device + " " + m.SIM + " " + m.Raw + " " + strings.Join(m.Codes, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, m)
		if len(out) >= limit {
			break
		}
	}
	mu.Unlock()
	return out
}

func handleAPIList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "total": len(messages), "items": filterMessages(r)})
}

func handleAPIDelete(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, 400, map[string]any{"ok": false, "error": "missing id"})
		return
	}
	mu.Lock()
	var kept []Message
	for _, m := range messages {
		if m.ID != id {
			kept = append(kept, m)
		}
	}
	removed := len(messages) - len(kept)
	messages = kept
	if f, err := os.OpenFile(dataFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644); err == nil {
		for _, m := range messages {
			b, _ := json.Marshal(m)
			_, _ = f.Write(append(b, '\n'))
		}
		_ = f.Close()
	}
	mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "removed": removed})
}

func main() {
	var listen, data, password string
	flag.StringVar(&listen, "listen", ":3008", "listen address")
	flag.StringVar(&data, "data", "/opt/sms-webhook/messages.jsonl", "jsonl data file")
	flag.StringVar(&password, "password", os.Getenv("SFSB_PASSWORD"), "view/API access password (Basic auth, username ignored); empty disables auth")
	flag.Parse()
	viewPassword = password
	dataFile = data
	_ = os.MkdirAll(strings.TrimSuffix(dataFile, "/messages.jsonl"), 0755)
	load()

	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", handleWebhook)
	mux.HandleFunc("/sms", handleWebhook)
	mux.HandleFunc("/api/sms", handleWebhook)
	mux.HandleFunc("/push", handleWebhook)
	mux.HandleFunc("/api/list", handleAPIList)
	mux.HandleFunc("/api/latest", func(w http.ResponseWriter, r *http.Request) {
		list := filterMessages(r)
		if len(list) == 0 {
			writeJSON(w, 200, map[string]any{"ok": true, "latest": nil})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "latest": list[0], "items": list})
	})
	mux.HandleFunc("/api/delete", handleAPIDelete)
	mux.HandleFunc("/raw", handleHTML)
	mux.HandleFunc("/ansi", handleHTML)
	mux.HandleFunc("/", handleHTML)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		// webhook 接收端点保持开放（供 SmsForwarder 推送）；其余页面/API 需要密码
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		first := ""
		if len(parts) > 0 {
			first = parts[0]
		}
		open := first == "webhook" || first == "sms" || first == "push" || strings.HasPrefix(first, "webhook")
		if !open && viewPassword != "" {
			_, pass, ok := r.BasicAuth()
			if !ok || subtle.ConstantTimeCompare([]byte(pass), []byte(viewPassword)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="SFSB", charset="UTF-8"`)
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("401 unauthorized - password required\n"))
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	log.Printf("sms-webhook listening on %s, data=%s, loaded=%d", listen, dataFile, len(messages))
	log.Fatal(http.ListenAndServe(listen, nil))
}

func esc(s string) string { return html.EscapeString(s) }

const (
	cReset = "\x1b[0m"
	cB     = "\x1b[1m"
	cDim   = "\x1b[2m"
	cRed   = "\x1b[31m"
	cYel   = "\x1b[33m"
	cCyn   = "\x1b[36m"
)

func handleRaw(w http.ResponseWriter, r *http.Request) {
	list := filterMessages(r)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s=== SMS WEBHOOK INBOX === total=%d showing=%d %s%s\n", cCyn, len(messages), len(list), time.Now().Format("2006-01-02 15:04:05"), cReset))
	for _, m := range list {
		sb.WriteString(cB + "-- #" + m.ID + " --" + cReset + "\n")
		sb.WriteString(fmt.Sprintf("  %stime    %s %s   %sreceived %s%s\n", cYel, cReset, m.Time, cDim, m.ReceivedAt.Format("01-02 15:04:05"), cReset))
		sb.WriteString(fmt.Sprintf("  %sfrom    %s %s\n", cYel, cReset, m.From))
		if len(m.Codes) > 0 {
			sb.WriteString(fmt.Sprintf("  %scodes   %s %s%s%s\n", cYel, cReset, cB+cRed, strings.Join(m.Codes, " "), cReset))
		}
		sb.WriteString(fmt.Sprintf("  %sdevice  %s %s   sim=%s   type=%s\n", cYel, cReset, m.Device, m.SIM, m.Type))
		sb.WriteString(fmt.Sprintf("  %scontent%s\n", cYel, cReset))
		for _, line := range strings.Split(m.Content, "\n") {
			sb.WriteString("    " + line + "\n")
		}
		sb.WriteString(fmt.Sprintf("%s  id=%s ip=%s ua=%s%s\n\n", cDim, m.ID, m.SourceIP, m.UserAgent, cReset))
	}
	if len(list) == 0 {
		sb.WriteString(cDim + "  (no messages matched)\n" + cReset)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(sb.String()))
}
