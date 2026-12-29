# SFSB — SMS Forwarder Webhook Inbox

Lightweight SMS webhook inbox for [SmsForwarder](https://github.com/pppscn/SmsForwarder) and any SMS push source.
Single static Go binary, minimal `scratch` container image, plain-text ANSI terminal style web UI, manual filtering.

## Authentication

View pages and read/manage APIs (`/`, `/raw`, `/api/*`) are protected by HTTP Basic auth (`-password` flag or `SFSB_PASSWORD` env, 16-char password). Username is ignored. Webhook ingest endpoints (`/webhook`, `/sms`, `/api/sms`, `/push`) stay open for SmsForwarder.

## Features

- Multi-format ingest: `POST /webhook` accepts JSON object/array, form data, or plain text
- Field mapping with case-insensitive aliases: `from`, `content`, `timestamp`, `device_mark`/`device`, `card_slot`/`sim`, `sms_type`/`type`; unknown fields preserved in `fields`
- Verification code extraction (CJK keywords + `code`/`otp`, fallback 4-8 digit standalone numbers), nothing auto-filtered
- Plain-text web UI with ANSI-style colors and box layout, manual filters: `q`, `from`, `hours`, `limit`
- `GET /raw` / `GET /ansi`: raw ANSI-colored plain text (for curl/terminal)
- JSON endpoints: `GET /api/latest`, `GET /api/list`, `GET /api/delete?id=`
- JSONL persistence (`messages.jsonl`), keeps last 5000 messages in memory and on append
- No external dependencies, no emoji, monospace professional layout

## Endpoints

| Method | Path | Description |
|---|---|---|
| POST | `/webhook`, `/sms`, `/api/sms`, `/push` | Ingest SMS |
| GET | `/` | ANSI-style plain-text HTML inbox with manual filters |
| GET | `/raw`, `/ansi` | Raw ANSI text output |
| GET | `/api/latest` | Latest messages (same filters as page) |
| GET | `/api/list` | Message list JSON |
| GET | `/api/delete?id=<id>` | Delete one message |

Query filters: `q` (keyword), `from` (sender substring), `hours` (last N hours), `limit` (default 50, max 1000).

## SmsForwarder channel configuration

- Type: Webhook
- Method: POST
- URL: `http://<host>:3008/webhook`
- Headers: `Content-Type: application/json`
- Message template (verified against SmsForwarder `WebhookUtils.kt`):

```
{"from":"[from]","content":"[content]","device_mark":"[device_mark]","card_slot":"[card_slot]","timestamp":"[timestamp]","receive_time":"[receive_time:yyyy-MM-dd HH:mm:ss]","app_version":"[app_version]"}
```

Supported placeholders in source: `[from]`, `[content]`, `[msg]`, `[org_content]`, `[device_mark]`, `[app_version]`, `[title]`/`[card_slot]` (SIM info), `[receive_time]` (with format `[receive_time:yyyy-MM-dd HH:mm:ss]`), `[timestamp]`, `[sign]`, `md5(...)`.
Unsupported: `[device_name]`, `[sim_info]`, `[sms_type]` are not replaced by SmsForwarder and remain literal.

## Run

```bash
docker run -d --name sms-webhook --restart unless-stopped \
  -p 3008:3008 -v /opt/sms-webhook:/opt/sms-webhook \
  ghcr.io/yingo-server/sfsb:latest
```

Or build locally:

```bash
CGO_ENABLED=0 go build -o sfsb .
./sfsb -listen :3008 -data /opt/sms-webhook/messages.jsonl
```
