# AGENTS.md

This file provides guidance when working with code in this repository.

## Project Overview

A self-hosted Go daemon that polls Gmail accounts, classifies emails using a local LLM (Ollama), and sends alerts via Signal. Email bodies are processed in memory only and are never persisted — only metadata and classification results are stored locally.

## Build & Run

```bash
# Build binary
go build -o ./build/manager ./cmd/manager

# Run directly (must run from project root so config/.env resolves)
go run ./cmd/manager

# Run tests
go test ./...
go test ./internal/heuristics/...   # single package example
```

The binary must be invoked from the project root because `config.Load("config/.env")` uses a relative path.

## Architecture

```
Gmail API → heuristics pre-filter → Ollama LLM (if needed) → classifier → Signal alert → SQLite log
```

### Pipeline

1. **Gmail** (`internal/gmail/`) — OAuth2 client using `google.golang.org/api/gmail/v1`. First run performs an `initialSync` (last 50 messages + captures `historyId`). Subsequent runs use `incrementalSync` via `history.list`. OAuth tokens are stored in the SQLite `oauth_tokens` table.

2. **Heuristics** (`internal/heuristics/`) — Pre-filters emails before LLM invocation:
   - `filter.go` — skips bulk mail (header markers, social domains, auto-ignore subjects)
   - `codes.go` — regex extraction for 2FA/verification codes (fast-path `CODE` action)
   - `security.go` — keyword detection for security events
   - `subscription.go` — payment/trial/renewal pattern matching

3. **Classifier** (`internal/classifier/`) — Decision engine that routes heuristic results to a `Classification`, or falls back to the Ollama LLM for ambiguous emails. Also formats Signal messages.

4. **Ollama** (`internal/ollama/`) — HTTP client to a local Ollama server (`http://localhost:11434` by default). Posts email content with a triage system prompt and parses the JSON `Classification` response. Body is truncated to 4000 characters before sending.

5. **Signal** (`internal/signal/`) — UNIX socket JSON-RPC client for signal-cli daemon at `SIGNAL_SOCKET`.

6. **State** (`internal/state/`) — SQLite via `modernc.org/sqlite` (pure Go, no CGO). Uses driver name `"sqlite"` and a `file:` DSN with WAL mode. Schema is created inline in `db.go:migrate()`. 30-day data retention is enforced on startup via `PurgeOldData()`.

7. **Config** (`internal/config/`) — `.env` loaded via `godotenv`. Accounts are numbered: `ACCOUNT_1_EMAIL`, `ACCOUNT_2_EMAIL`, etc.

## Current Implementation Status

| Module | Status |
|--------|--------|
| Config, State (SQLite), Gmail OAuth2, Gmail Client | Complete |
| Heuristics (`filter.go`, `codes.go`, `security.go`, `subscription.go`) | Complete |
| Ollama client | Complete |
| Classifier engine + formatter | Complete |
| Signal client | Complete |
| Main orchestrator loop | Complete — goroutine-per-account polling |
| Test coverage | Present across all major packages |

## Classification Actions

`SUMMARY | CODE | SECURITY_EVENT | BREACH_ALERT | SUBSCRIPTION | IGNORE`

Heuristics return `BREACH_ALERT` immediately for blacklisted domains (`config/blacklist_domains.json`) without hitting the LLM.

## Key Data Types

- `models.Email` — fetched email (body in memory only, never stored)
- `models.Classification` — LLM/heuristic output (stored as metadata in the `emails` table)
- `heuristics.PreFilterResult` — heuristic decision before LLM routing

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

Used by heuristics. `blacklist_domains.json` maps spoof domains to descriptions — hits trigger immediate `BREACH_ALERT`. `known_services.json` maps legitimate domains to service names for accurate `SUBSCRIPTION`/`SECURITY_EVENT` classification.

## External Dependencies

- **Ollama** — local LLM server, must be running: `ollama serve` + `ollama pull llama3.1:8b`
- **signal-cli** — daemon mode on UNIX socket, linked to existing Signal account as secondary device
- **Google Cloud project** — Gmail API enabled, OAuth2 credentials downloaded as `config/credentials.json`

## Testing

```bash
go test ./...
```

Tests exist for:
- `internal/classifier`
- `internal/config`
- `internal/gmail`
- `internal/heuristics`
- `internal/signal`
- `internal/state`

## Notes

- `CLAUDE.md` previously contained an outdated status table listing several modules as stubs. This file (`AGENTS.md`) is the canonical source of project guidance.
- The project uses Go 1.26 (see `go.mod`).
- Run with `DRY_RUN=1` to process emails without sending Signal messages.
