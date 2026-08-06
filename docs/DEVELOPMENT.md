# Development Guide

This guide covers how to set up a local development environment and run the email manager daemon.

## Prerequisites

- Go 1.26 or later
- A Google Cloud project with the **Gmail API** enabled
- An Ollama server running locally
- signal-cli running in daemon mode (only needed for real Signal sends)

## Project layout

```
cmd/manager/          # Main daemon entry point
internal/classifier/  # Decision engine + Signal message formatter
internal/config/      # .env + JSON config loading
internal/gmail/       # Gmail API OAuth2 client and sync
internal/heuristics/  # Rule-based pre-filtering
internal/models/      # Shared data types
internal/ollama/      # Local LLM HTTP client
internal/signal/      # signal-cli UNIX socket client
internal/state/       # SQLite persistence layer
config/               # .env, credentials.json, known_services.json, blacklist_domains.json
systemd/              # systemd service file
```

## Initial setup

1. **Install Go dependencies:**

   ```bash
   go mod tidy
   ```

2. **Create the environment file:**

   ```bash
   cp config/.env.example config/.env   # if an example exists, otherwise create manually
   ```

   Minimum required contents:

   ```bash
   ACCOUNT_1_EMAIL=you@gmail.com

   OLLAMA_URL=http://localhost:11434
   OLLAMA_MODEL=llama3.1:8b
   SIGNAL_SOCKET=/run/signal-cli/socket
   DB_PATH=data/email_manager.db
   POLL_INTERVAL=120
   ```

3. **Add Gmail OAuth2 credentials:**

   - Go to Google Cloud Console → APIs & Services → Credentials.
   - Create an OAuth 2.0 client ID for a Desktop application.
   - Download the JSON and save it as `config/credentials.json`.

4. **Ensure config data files exist:**

   ```bash
   ls config/known_services.json config/blacklist_domains.json
   ```

   These are used by heuristics for service recognition and breach detection.

## Running the daemon locally

### Start Ollama

```bash
ollama serve
ollama pull llama3.1:8b
```

Verify with:

```bash
curl http://localhost:11434/api/tags
```

### Run in dry-run mode

Dry-run mode processes emails and logs the Signal messages it would send, but never calls Signal. This is the safest way to validate classification during development.

```bash
DRY_RUN=1 go run ./cmd/manager
```

On first run, the daemon prints an OAuth URL for each configured account. Open the URL in a browser, authorize access, paste the returned code into the terminal, and the refresh token is stored in SQLite for future runs.

### Run with real Signal sends

1. **Install and link signal-cli:**

   ```bash
   # Download from https://github.com/AsamK/signal-cli/releases
   tar xf signal-cli-*.tar.gz
   sudo cp -r signal-cli-* /opt/signal-cli
   /opt/signal-cli/bin/signal-cli link --name "EmailManager"
   # Scan the QR code with Signal on your phone
   ```

2. **Start the signal-cli daemon:**

   ```bash
   /opt/signal-cli/bin/signal-cli daemon --socket /run/signal-cli/socket
   ```

3. **Run the daemon:**

   ```bash
   go run ./cmd/manager
   ```

## Testing

Run the full test suite:

```bash
go test ./...
```

Run a single package:

```bash
go test ./internal/heuristics/... -v
```

Run with race detection:

```bash
go test -race ./...
```

## Build

```bash
go build -o ./build/manager ./cmd/manager
```

Then run the binary from the project root:

```bash
./build/manager
```

## Useful development commands

```bash
# Check formatting
gofmt -l .

# Format all Go files
gofmt -w .

# Vet
go vet ./...

# Build release binary with stripped symbols
go build -ldflags="-s -w" -o ./build/manager ./cmd/manager
```

## Inspecting state

The SQLite database is at the path configured by `DB_PATH` (default `data/email_manager.db`). You can inspect it with the `sqlite3` CLI or any SQLite viewer:

```bash
sqlite3 data/email_manager.db "SELECT account, action, subject, alerted FROM emails ORDER BY fetched_at DESC LIMIT 20;"
```

## Debugging tips

- Use `DRY_RUN=1` to test classification without sending messages.
- Set `logrus` level to debug by importing `github.com/sirupsen/logrus` and calling `logrus.SetLevel(logrus.DebugLevel)` in `cmd/manager/main.go` if needed.
- If OAuth fails, delete the token row from `oauth_tokens` and re-run to re-authenticate.
- If `history.list` returns a 404, the daemon automatically resets to an initial sync.

## Security notes

- Never commit `config/credentials.json`, `config/.env`, or the SQLite database.
- Email bodies are held in memory only; they are not written to SQLite or logs.
