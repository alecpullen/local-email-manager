# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Run

```bash
# Build binary
go build -o ./build/manager ./cmd/manager

# Run directly (must run from project root so config/.env resolves)
go run ./cmd/manager

# Run tests
go test ./...
go test ./internal/heuristics/...   # single package
```

The binary must be invoked from the project root — `config.Load("config/.env")` uses a relative path.

## Architecture

A self-hosted Go daemon that polls Gmail accounts, classifies emails using a local LLM (Ollama), and sends alerts via Signal. Email bodies are never persisted — only metadata is stored.

### Pipeline

```
Gmail API → heuristics pre-filter → Ollama LLM (if needed) → Signal alert → SQLite log
```

1. **Gmail** (`internal/gmail/`) — OAuth2 client with `history.list` incremental sync. First run does an `initialSync` (last 50 messages + captures `historyId`). Subsequent runs call `incrementalSync`. OAuth tokens stored in SQLite `oauth_tokens` table.

2. **Heuristics** (`internal/heuristics/`) — Pre-filters ~70% of emails without LLM:
   - `filter.go` — skips bulk mail (header markers, social domains, auto-ignore subjects)
   - `codes.go` — regex extraction for 2FA/verification codes (fast-path `CODE` action)
   - `security.go` — keyword detection for security events
   - `subscription.go` — payment/trial/renewal pattern matching

3. **Classifier** (`internal/classifier/`) — Stub. Will wire heuristic results + Ollama JSON output into a `Classification` struct and format Signal messages.

4. **Ollama** (`internal/ollama/`) — Stub. HTTP client to local Ollama (`http://localhost:11434`). Posts email content with the triage system prompt (defined in `AI_Email_Manager_Implementation_Plan.md` §3), parses JSON `Classification` response.

5. **Signal** (`internal/signal/`) — Stub. UNIX socket JSON-RPC to signal-cli daemon at `SIGNAL_SOCKET`.

6. **State** (`internal/state/`) — SQLite via `modernc.org/sqlite` (pure Go, no CGO). Driver name is `"sqlite"`, DSN uses `file:` prefix with WAL mode. Schema created inline in `db.go:migrate()`. 30-day data retention enforced on startup.

7. **Config** (`internal/config/`) — `.env` loaded via `godotenv`. Accounts are numbered: `ACCOUNT_1_EMAIL`, `ACCOUNT_2_EMAIL`, etc.

### Classification Actions

`SUMMARY | CODE | SECURITY_EVENT | BREACH_ALERT | SUBSCRIPTION | IGNORE`

Heuristics return `BREACH_ALERT` immediately for blacklisted domains (`config/blacklist_domains.json`) without hitting the LLM.

### Key Data Types

`models.Email` — fetched email (body in memory only, never stored)  
`models.Classification` — LLM/heuristic output (stored as metadata in `emails` table)  
`heuristics.PreFilterResult` — heuristic decision before LLM routing

## Configuration

### `config/.env`

```bash
ACCOUNT_1_EMAIL=you@gmail.com
ACCOUNT_2_EMAIL=other@gmail.com   # add more as ACCOUNT_N_EMAIL

OLLAMA_URL=http://localhost:11434
OLLAMA_MODEL=llama3.1:8b
SIGNAL_SOCKET=/run/signal-cli/socket
DB_PATH=data/email_manager.db
POLL_INTERVAL=120                  # seconds between polls
```

### `config/credentials.json`

Google Cloud OAuth2 app credentials (gitignored). Required for Gmail API access. Download from Google Cloud Console → APIs & Services → Credentials.

On first run for each account, the program prints an OAuth URL to visit in a browser, prompts for the resulting code, then stores the token in SQLite. Subsequent runs auto-refresh tokens.

### `config/known_services.json` / `config/blacklist_domains.json`

Used by heuristics. `blacklist_domains.json` maps spoof domains to descriptions — hits trigger immediate `BREACH_ALERT`. `known_services.json` maps ~100 legitimate domains to service names for accurate SUBSCRIPTION/SECURITY_EVENT classification.

## Current Implementation Status

| Module | Status |
|--------|--------|
| Config, State (SQLite), Gmail OAuth2, Gmail Client | Complete |
| Heuristics (`filter.go`, `codes.go`, `security.go`, `subscription.go`) | Partial — started |
| Ollama client | Stub (empty) |
| Classifier engine + formatter | Stub (empty) |
| Signal client | Stub (empty) |
| Main orchestrator loop | Temp test code — needs full wiring |

Known gaps: `stripHTML` in `gmail/client.go` returns a placeholder (needs proper HTML→text conversion). Email body has no size limit before passing to LLM (4000-char truncation needed).

## External Dependencies

- **Ollama** — local LLM server, must be running: `ollama serve` + `ollama pull llama3.1:8b`
- **signal-cli** — daemon mode on UNIX socket, linked to existing Signal account as secondary device
- **Google Cloud project** — Gmail API enabled, OAuth2 credentials downloaded as `config/credentials.json`
