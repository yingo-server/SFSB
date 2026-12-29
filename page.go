package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// displayWidth 估算显示宽度：CJK 全角算 2，其它算 1
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		switch {
		case r == '\t':
			w += 2
		case unicode.Is(unicode.Han, r) || (r >= 0x3000 && r <= 0x9FFF) || (r >= 0xFF00 && r <= 0xFFEF) || (r >= 0x1100 && r <= 0x115F) || (r >= 0x2E80 && r <= 0xA4CF):
			w += 2
		default:
			w++
		}
	}
	return w
}

func truncateWidth(s string, max int) string {
	if displayWidth(s) <= max {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := 1
		if unicode.Is(unicode.Han, r) || (r >= 0x3000 && r <= 0x9FFF) || (r >= 0xFF00 && r <= 0xFFEF) || (r >= 0x2E80 && r <= 0xA4CF) {
			rw = 2
		}
		if w+rw > max-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteString("~")
	return b.String()
}

func padRight(s string, w int) string {
	s = truncateWidth(s, w)
	gap := w - displayWidth(s)
	if gap < 0 {
		gap = 0
	}
	return s + strings.Repeat(" ", gap)
}

// wrapWidth 按显示宽度折行
func wrapWidth(s string, w int) []string {
	if w < 10 {
		w = 10
	}
	var lines []string
	var cur strings.Builder
	cw := 0
	for _, r := range s {
		rw := 1
		if unicode.Is(unicode.Han, r) || (r >= 0x3000 && r <= 0x9FFF) || (r >= 0xFF00 && r <= 0xFFEF) || (r >= 0x2E80 && r <= 0xA4CF) {
			rw = 2
		}
		if cw+rw > w {
			lines = append(lines, cur.String())
			cur.Reset()
			cw = 0
		}
		cur.WriteRune(r)
		cw += rw
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

// handleHTML 纯文本布局：定宽列对齐、长内容折行、最新在前；无 CSS、无筛选、无验证码提取
func handleHTML(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	total := len(messages)
	limit := 100
	n := total
	if n > limit {
		n = limit
	}
	list := make([]Message, 0, n)
	for i := total - 1; i >= 0 && len(list) < n; i-- {
		list = append(list, messages[i])
	}
	mu.Unlock()

	var b strings.Builder
	rule := strings.Repeat("-", 78)
	b.WriteString("SMS WEBHOOK INBOX\n")
	b.WriteString(rule + "\n")
	b.WriteString(fmt.Sprintf("updated %s   total %d   showing %d   order: newest first\n", time.Now().Format("2006-01-02 15:04:05"), total, len(list)))
	b.WriteString(rule + "\n")

	if len(list) == 0 {
		b.WriteString("(no messages)\n")
	} else {
		b.WriteString(fmt.Sprintf("%-4s %-19s %-14s %-16s %-10s %s\n", "#", "RECEIVED", "FROM", "DEVICE", "SIM", "CONTENT"))
		b.WriteString(rule + "\n")
	}
	for i, m := range list {
		content := strings.ReplaceAll(strings.ReplaceAll(m.Content, "\r", ""), "\n", " / ")
		lines := wrapWidth(content, 46)
		b.WriteString(fmt.Sprintf("%-4s %-19s %-14s %-16s %-10s %s\n",
			fmt.Sprintf("%d", i+1),
			m.ReceivedAt.Format("2006-01-02 15:04:05"),
			padRight(dash(m.From), 14),
			padRight(dash(m.Device), 16),
			padRight(dash(m.SIM), 10),
			lines[0]))
		for _, ln := range lines[1:] {
			b.WriteString(fmt.Sprintf("%-4s %-19s %-14s %-16s %-10s %s\n", "", "", "", "", "", ln))
		}
		meta := fmt.Sprintf("TIME: %s   TYPE: %s", dash(m.Time), dash(m.Type))
		b.WriteString("     " + meta + "\n")
	}
	b.WriteString(rule + "\n")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return strings.TrimSpace(s)
}
