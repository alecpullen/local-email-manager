# Local AI Email Manager

A self-hosted Go daemon that monitors Gmail accounts, classifies incoming email with a local LLM, and sends concise alerts to Signal. All email content stays on your machine — only metadata and classifications are stored locally.

## Features

- **Multi-account Gmail polling** via the Gmail API with OAuth2 token management
- **Heuristic pre-filtering** for 2FA codes, security events, subscription notices, and spam-like mail
- **Local LLM classification** via Ollama for messages that need deeper triage
- **Signal alerts** through a local signal-cli daemon UNIX socket
- **SQLite state** with 30-day retention and WAL mode
- **Privacy-first design**: email bodies are processed in memory and never written to disk

## Architecture

```
Gmail API
    ↓
Heuristics pre-filter (fast path)
    ↓
Ollama LLM (fallback for ambiguous email)
    ↓
Classifier decision + Signal message formatter
    ↓
signal-cli daemon → Signal → your phone
    ↓
SQLite metadata log
```

## Requirements

- Go 1.26+
- A Google Cloud project with the Gmail API enabled
- An Ollama server running locally (`ollama pull llama3.1:8b`)
- signal-cli running in daemon mode on a UNIX socket

## Quick start

1. **Clone the repository** and change into the project root.

2. **Install Go dependencies:**

   ```bash
   go mod tidy
   ```

3. **Configure the environment:**

   ```bash
   cp config/.env.example config/.env   # or create config/.env manually
   ```

   Edit `config/.env`:

   ```bash
   ACCOUNT_1_EMAIL=you@gmail.com
   ACCOUNT_2_EMAIL=other@gmail.com

   OLLAMA_URL=http://localhost:11434
   OLLAMA_MODEL=llama3.1:8b
   SIGNAL_SOCKET=/run/signal-cli/socket
   DB_PATH=data/email_manager.db
   POLL_INTERVAL=120
   ```

4. **Add Gmail OAuth2 credentials:**

   Download `credentials.json` from Google Cloud Console → APIs & Services → Credentials, and place it at:

   ```
   config/credentials.json
   ```

5. **Run the daemon:**

   ```bash
   go run ./cmd/manager
   ```

   On first run you will be prompted to complete OAuth for each account.

6. **Dry-run mode** (process emails without sending Signal messages):

   ```bash
   DRY_RUN=1 go run ./cmd/manager
   ```

## Build

```bash
go build -o ./build/manager ./cmd/manager
```

The binary must be run from the project root so it can resolve `config/.env`.

## Test

```bash
go test ./...
```

## Classification actions

| Action | Description |
|--------|-------------|
| `SUMMARY` | Important email needing attention |
| `CODE` | 2FA or verification code extracted |
| `SECURITY_EVENT` | Legitimate security notification |
| `BREACH_ALERT` | Suspicious or spoofed security email |
| `SUBSCRIPTION` | Payment, trial, or renewal notice |
| `IGNORE` | Newsletters, promotions, social noise |

## Configuration files

- `config/.env` — accounts, Ollama, Signal socket, DB path, poll interval
- `config/credentials.json` — Google OAuth2 client credentials (gitignored)
- `config/known_services.json` — domain-to-service mappings for accurate classification
- `config/blacklist_domains.json` — spoof domains that trigger immediate `BREACH_ALERT`

## Privacy

- Email bodies are decoded, classified, and discarded in memory.
- Only metadata (sender, subject, classification, timestamps) is written to SQLite.
- Data older than 30 days is purged automatically on startup.

## Development

See [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) for local setup, running the daemon in dry-run mode, testing, and debugging tips.

## License

[Specify your license here]
