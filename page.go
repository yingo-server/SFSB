package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

func handleHTML(w http.ResponseWriter, r *http.Request) {
	list := filterMessages(r)
	q := r.URL.Query().Get("q")
	from := r.URL.Query().Get("from")
	hours := r.URL.Query().Get("hours")
	limit := r.URL.Query().Get("limit")
	if limit == "" {
		limit = "50"
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="zh"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>SMS WEBHOOK // INBOX</title>
<style>body{margin:0;background:#05090c;color:#c8d6df;font:13px/1.5 "JetBrains Mono",Menlo,Consolas,monospace}.wrap{max-width:1100px;margin:0 auto;padding:16px}
pre{margin:0;white-space:pre-wrap;word-break:break-word}.hdr{color:#3ad6ff;border:1px solid #143244;background:#07121a;padding:10px;border-radius:6px;margin-bottom:10px}
.dim{color:#5c6f7c}.cy{color:#3ad6ff}.yl{color:#ffd23e}.rd{color:#ff5c69}.gr{color:#3ee08f}
form{display:flex;flex-wrap:wrap;gap:8px;margin:10px 0}input,button{background:#07121a;color:#c8d6df;border:1px solid #1b3a4e;border-radius:4px;padding:6px 8px;font:12px/1.4 inherit}
button{color:#3ad6ff;cursor:pointer}.msg{border:1px solid #142c3c;border-left:3px solid #3ad6ff;background:#07101a;padding:10px;margin-bottom:10px;border-radius:4px}
.msg.rc{border-left-color:#ff5c69}.line{display:flex;gap:10px}.k{color:#ffd23e;min-width:76px}.v{flex:1;min-width:0}
.code{color:#fff;background:#3a0d12;border:1px solid #ff5c69;padding:1px 7px;border-radius:3px;font-weight:700;margin-right:6px}
.raw{margin-top:6px;padding-top:6px;border-top:1px dashed #173244;font-size:11.5px;color:#9bb3c4}.small{font-size:11px;color:#5c6f7c}a{color:#3ad6ff}</style></head><body><div class="wrap"><pre class="hdr">`)
	title := fmt.Sprintf("╔══════════════════════════════════════╗\n║  SMS WEBHOOK INBOX   total: %-6d       ║\n║  %-36s║\n╚══════════════════════════════════════╝\n", len(messages), time.Now().Format("2006-01-02 15:04:05"))
	b.WriteString(esc(title))
	b.WriteString(fmt.Sprintf("showing <span class=\"cy\">%d</span> messages · filter: q=<span class=\"yl\">%s</span> from=<span class=\"yl\">%s</span> hours=<span class=\"yl\">%s</span> limit=<span class=\"yl\">%s</span>\n", len(list), esc(q), esc(from), esc(hours), esc(limit)))
	b.WriteString(`</pre><form method="get"><input name="q" placeholder="关键词 / 验证码 / 内容" value="` + esc(q) + `"><input name="from" placeholder="发件人" value="` + esc(from) + `"><input name="hours" placeholder="最近N小时" value="` + esc(hours) + `" style="width:90px"><input name="limit" placeholder="条数" value="` + esc(limit) + `" style="width:70px"><button type="submit">FILTER</button> <a href="/">RESET</a> <a href="/raw">RAW ANSI</a> <a href="/api/list">JSON</a></form>`)

	for _, m := range list {
		cls := "msg"
		if len(m.Codes) > 0 {
			cls += " rc"
		}
		b.WriteString(`<div class="` + cls + `">`)
		b.WriteString(`<div class="line"><span class="k">#ID</span><span class="v dim">` + esc(m.ID) + ` · received ` + m.ReceivedAt.Format("2006-01-02 15:04:05") + ` · ip ` + esc(m.SourceIP) + `</span></div>`)
		b.WriteString(`<div class="line"><span class="k">CONTENT</span><span class="v">` + esc(m.Content) + `</span></div>`)
		if len(m.Codes) > 0 {
			htmlCodes := ""
			for _, c := range m.Codes {
				htmlCodes += `<span class="code">` + esc(c) + `</span>`
			}
			b.WriteString(`<div class="line"><span class="k">CODES</span><span class="v">` + htmlCodes + `</span></div>`)
		}
		b.WriteString(`<div class="line"><span class="k">FROM</span><span class="v">` + esc(m.From) + `</span></div>`)
		b.WriteString(`<div class="line"><span class="k">TIME</span><span class="v">` + esc(m.Time) + ` <span class="dim">/ device:</span> ` + esc(m.Device) + ` <span class="dim">sim:</span> ` + esc(m.SIM) + ` <span class="dim">type:</span> ` + esc(m.Type) + `</span></div>`)
		b.WriteString(`<div class="raw"><details><summary>raw json / all fields</summary><pre>` + esc(m.Raw) + `</pre></details><span class="small">UA: ` + esc(m.UserAgent) + `</span></div></div>`)
	}
	if len(list) == 0 {
		b.WriteString(`<pre class="dim">(no messages matched your filter)</pre>`)
	}
	b.WriteString(`</div></body></html>`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}
