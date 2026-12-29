package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// handleHTML 纯文本页面：无 CSS、无筛选、无验证码提取；最新在前，字段用连字符分隔
func handleHTML(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	n := len(messages)
	limit := 200
	if n > limit {
		n = limit
	}
	list := make([]Message, 0, n)
	for i := len(messages) - 1; i >= 0 && len(list) < n; i-- {
		list = append(list, messages[i])
	}
	mu.Unlock()

	var b strings.Builder
	b.WriteString(fmt.Sprintf("SMS WEBHOOK INBOX - total %d - showing %d - %s\n", totalCount(), len(list), time.Now().Format("2006-01-02 15:04:05")))
	b.WriteString("RECEIVED - FROM - TIME - DEVICE - SIM - TYPE - CONTENT\n")
	for _, m := range list {
		content := strings.ReplaceAll(m.Content, "\n", " ")
		b.WriteString(fmt.Sprintf("%s - %s - %s - %s - %s - %s - %s\n",
			m.ReceivedAt.Format("2006-01-02 15:04:05"),
			dash(m.From), dash(m.Time), dash(m.Device), dash(m.SIM), dash(m.Type), content))
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func totalCount() int {
	mu.Lock()
	defer mu.Unlock()
	return len(messages)
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
