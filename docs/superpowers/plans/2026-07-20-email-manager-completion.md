# Email Manager — Completion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Complete the remaining core pipeline modules (classifier, Signal client, main orchestrator), fill in missing infrastructure (HTML parsing, config files, systemd), and add tests so the daemon can classify, alert, and run continuously.

**Architecture:** Config/State/Gmail/Ollama/Heuristics layers are already complete. The remaining work wires them into a decision-and-delivery pipeline: Gmail fetch → heuristics pre-filter (with optional Ollama fallback) → classifier engine → formatter → Signal client → SQLite log. A goroutine-per-account main loop ties it together and handles graceful shutdown.

**Tech Stack:** Go 1.26, `google.golang.org/api/gmail/v1`, `golang.org/x/oauth2`, `modernc.org/sqlite`, `github.com/sirupsen/logrus`, `github.com/joho/godotenv`, signal-cli via UNIX socket, local Ollama.

## Global Constraints

- Email body is processed in memory only; never persist it to SQLite or logs.
- SQLite driver name is `"sqlite"`; DSN uses `file:` prefix with WAL mode (`_fk=1&_journal_mode=WAL&_busy_timeout=5000`).
- 30-day data retention is enforced on startup via `db.PurgeOldData()`.
- Action values are exactly: `SUMMARY | CODE | SECURITY_EVENT | BREACH_ALERT | SUBSCRIPTION | IGNORE`.
- Urgency values are exactly: `LOW | MEDIUM | HIGH | CRITICAL`.
- Security type values are exactly: `PASSWORD_CHANGED | NEW_DEVICE | RECOVERY_INITIATED | SUSPICIOUS_ACTIVITY | ACCOUNT_LOCKED | API_KEY_CHANGED`.
- Subscription type values are exactly: `PAYMENT_FAILED | TRIAL_EXPIRING | RENEWAL_UPCOMING | PRICE_INCREASE | CANCELLATION_CONFIRMED`.
- Signal message format must follow `AI_Email_Manager_Implementation_Plan.md` §4 and §14.5 (emoji maps, multi-line layout, bold/italic markers where appropriate).
- Signal CLI JSON-RPC request type is `"send"`; success response has `"type": "send_success"`.
- Code style: standard Go, `gofmt`, idiomatic error handling, no panics in library code.
- Every new package file must have a corresponding `_test.go` file with table-driven tests.
- Tests must pass with `go test ./...` before a task is considered complete.
- Commit each task independently with a concise, conventional message.
- Prefer existing project patterns (e.g., `internal/models` types, `state.DB` methods, `logrus` logging).

---

## Task 1: HTML-to-Text Parsing in Gmail Client

**Files:**
- Modify: `internal/gmail/client.go` (`stripHTML` and `extractBody`)
- Create: `internal/gmail/client_test.go`

**Interfaces:**
- Consumes: `gmail.MessagePart`, base64-decoded HTML strings.
- Produces: `models.Email.Body` as plain text when only HTML is available.

**Why:** `stripHTML` currently returns a placeholder, so HTML-only emails are useless for classification. A proper parser is needed before the LLM sees the body.

- [ ] **Step 1: Add `golang.org/x/net` dependency**

Run: `go get golang.org/x/net/html`

- [ ] **Step 2: Write the failing test**

Create `internal/gmail/client_test.go`:

```go
package gmail

import (
	"strings"
	"testing"
)

func TestStripHTML(t *testing.T) {
	cases := []struct {
		name string
		html string
		want string
	}{
		{"simple paragraph", "<p>Hello world</p>", "Hello world"},
		{"nested tags", "<div><p>Line 1</p><p>Line 2</p></div>", "Line 1 Line 2"},
		{"script and style ignored", "<script>alert('x')</script><style>.x{}</style><p>Keep</p>", "Keep"},
		{"entities decoded", "<p>Tom &amp; Jerry</p>", "Tom & Jerry"},
		{"whitespace collapsed", "<p>  a   b  </p>", "a b"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := stripHTML(c.html)
			got = strings.TrimSpace(got)
			want := strings.TrimSpace(c.want)
			if got != want {
				t.Errorf("stripHTML(%q) = %q, want %q", c.html, got, want)
			}
		})
	}
}
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `go test ./internal/gmail/... -run TestStripHTML -v`

Expected: FAIL because `stripHTML` returns placeholder text.

- [ ] **Step 4: Implement proper HTML-to-text conversion**

Replace `stripHTML` in `internal/gmail/client.go` with a parser using `golang.org/x/net/html` that:
- Walks the node tree depth-first.
- Skips `<script>`, `<style>`, and `<head>` nodes.
- Extracts text from text nodes.
- Decodes HTML entities via `html.UnescapeString`.
- Collapses multiple whitespace characters to a single space.
- Returns a single normalized string.

Do not change `extractBody` behavior for `text/plain`; only update the HTML branch to call the new `stripHTML`.

- [ ] **Step 5: Run the test to verify it passes**

Run: `go test ./internal/gmail/... -v`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/gmail/client.go internal/gmail/client_test.go go.mod go.sum
git commit -m "feat(gmail): proper HTML-to-text parsing with tests"
```

---

## Task 2: Classifier Engine

**Files:**
- Create: `internal/classifier/engine.go`
- Create: `internal/classifier/engine_test.go`
- Modify: `internal/classifier/formatter.go` (add `Format` method signature, even if body is empty for now — needed for interface)

**Interfaces:**
- Consumes: `models.Email`, `models.Classification`, `heuristics.PreFilter`, `ollama.Client.Classify`, `state.DB`.
- Produces: `*models.Classification` with action, urgency, summary, etc.

**Why:** The engine decides whether heuristics are sufficient or whether to call the LLM, and builds a consistent `Classification` from either path.

- [ ] **Step 1: Define the engine type and constructor**

Create `internal/classifier/engine.go`:

```go
package classifier

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/alecpullen/local-email-manager/internal/heuristics"
	"github.com/alecpullen/local-email-manager/internal/models"
	"github.com/alecpullen/local-email-manager/internal/ollama"
	"github.com/alecpullen/local-email-manager/internal/state"
)

// Engine routes emails through heuristics or the LLM and builds a Classification.
type Engine struct {
	db            *state.DB
	ollama        *ollama.Client
	knownServices map[string]string
	blacklist     map[string]string // domain -> reason
}

// NewEngine creates a classifier engine.
func NewEngine(db *state.DB, ollama *ollama.Client, knownServices, blacklist map[string]string) *Engine {
	return &Engine{db: db, ollama: ollama, knownServices: knownServices, blacklist: blacklist}
}

// Classify returns an action decision for an email.
func (e *Engine) Classify(ctx context.Context, email models.Email) (*models.Classification, error) {
	// ... steps 2-4
}
```

- [ ] **Step 2: Implement heuristic path in `Classify`**

Inside `Classify`, run:

```go
pre := heuristics.PreFilter(email, domainSet(e.blacklist), e.knownServices)
```

If `pre.Action` is not `"LLM"`, convert `PreFilterResult` to `models.Classification` with:
- `Action` = `pre.Action`
- `Account` = `email.Account`
- `Sender` = `email.Sender`
- `Subject` = `email.Subject`
- `Code` = `pre.Code`
- `CodeSource` = `pre.CodeSource`
- `SecurityType` = `pre.SecurityType`
- `SubType` = `pre.SubType`
- `Amount` = `pre.Amount`
- `Reason` = `pre.Reason`
- `Urgency` = urgencyFromAction(pre)
- `Summary` = short summary based on action/subject

For `CODE` without a regex match, set `Code: "CHECK_EMAIL"` and `CodeSource` from `inferService` logic or `Unknown`.

- [ ] **Step 3: Implement LLM fallback path**

If `pre.Action == "LLM"`, call `e.ollama.Classify(ctx, email)`. If it returns an error, fall back to a safe classification:

```go
&models.Classification{
	Action:  "SUMMARY",
	Account: email.Account,
	Sender:  email.Sender,
	Subject: email.Subject,
	Reason:  "LLM unavailable; summarizing to avoid miss",
	Urgency: "MEDIUM",
	Summary: "New email from " + email.Sender + ": " + email.Subject,
}
```

- [ ] **Step 4: Add helper functions**

Add helpers:

```go
func domainSet(m map[string]string) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

func urgencyFromAction(pre heuristics.PreFilterResult) string {
	switch pre.Action {
	case "BREACH_ALERT", "CODE":
		return "CRITICAL"
	case "SECURITY_EVENT":
		if pre.SecurityType == "PASSWORD_CHANGED" || pre.SecurityType == "RECOVERY_INITIATED" {
			return "HIGH"
		}
		return "MEDIUM"
	case "SUBSCRIPTION":
		if pre.SubType == "PAYMENT_FAILED" {
			return "HIGH"
		}
		return "MEDIUM"
	case "SUMMARY":
		return "MEDIUM"
	default:
		return "LOW"
	}
}
```

- [ ] **Step 5: Write the failing test**

Create `internal/classifier/engine_test.go` with table-driven tests covering:
- Blacklisted domain → `BREACH_ALERT`.
- Code email with 6-digit code → `CODE` with code and source.
- Security email from known service → `SECURITY_EVENT` with correct `SecurityType`.
- Subscription email → `SUBSCRIPTION` with `SubType`.
- Newsletter → `IGNORE`.
- LLM fallback when Ollama client is mocked or unavailable.

Use a minimal `state.DB` and a mock Ollama client if needed. For the LLM path, you can inject a fake `*ollama.Client` by testing the heuristic path first and leaving the LLM path for integration, or by creating a small interface in the test. At minimum, assert the heuristic paths work without an Ollama server.

- [ ] **Step 6: Run tests and fix until passing**

Run: `go test ./internal/classifier/... -v`

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/classifier/engine.go internal/classifier/engine_test.go
git commit -m "feat(classifier): decision engine with heuristics and LLM fallback"
```

---

## Task 3: Signal Message Formatter

**Files:**
- Create: `internal/classifier/formatter.go`
- Create: `internal/classifier/formatter_test.go`

**Interfaces:**
- Consumes: `models.Classification`.
- Produces: `string` formatted for Signal.

**Why:** The formatter turns classifications into human-readable, emoji-prefixed Signal messages.

- [ ] **Step 1: Define the formatter type and constructor**

Create `internal/classifier/formatter.go`:

```go
package classifier

import "github.com/alecpullen/local-email-manager/internal/models"

// Formatter renders a Classification as a Signal message.
type Formatter struct{}

// NewFormatter creates a formatter.
func NewFormatter() *Formatter { return &Formatter{} }

// Format returns a Signal message string for the classification.
func (f *Formatter) Format(c models.Classification) string {
	// ... step 2
}
```

- [ ] **Step 2: Implement action-specific formatting**

Implement formatting per `AI_Email_Manager_Implementation_Plan.md` §14.5 (Signal formatting):

**CODE:**
```
🔐 {account}
*{code_source} verification code*
```{code}```
```
If `Code == "CHECK_EMAIL"`, output:
```
🔐 {account}
*{code_source} 2FA code*
Check email manually — code not extractable.
```

**SECURITY_EVENT:**
```
{emoji} {account} — {security_type}
{summary}
_Verify via official app if you didn't do this._
```
Emoji map: `PASSWORD_CHANGED`🔑, `NEW_DEVICE`📱, `RECOVERY_INITIATED`🚨, `SUSPICIOUS_ACTIVITY`⚠️, `ACCOUNT_LOCKED`🔒, `API_KEY_CHANGED`🔧.

**BREACH_ALERT:**
```
🚨 {account} — SUSPICIOUS EMAIL
{reason}
*DO NOT CLICK LINKS.* Verify via official app or type URL manually.
```

**SUBSCRIPTION:**
```
{emoji} {account} — {sub_type}
{summary}
{amount} | {due_date}
```
Emoji map: `PAYMENT_FAILED`💳, `TRIAL_EXPIRING`⏳, `RENEWAL_UPCOMING`📅, `PRICE_INCREASE`📈, `CANCELLATION_CONFIRMED`✅.

**SUMMARY:**
```
{emoji} {account}
*{sender} — {subject}*
{summary}
```
Emoji map: `CRITICAL`🔴, `HIGH`🟠, `MEDIUM`🟡, `LOW`⚪.

**IGNORE:** return empty string (no alert).

Trim blank lines. Use `_..._` for italic and `*...*` for bold as per Signal formatting rules.

- [ ] **Step 3: Write the failing test**

Create `internal/classifier/formatter_test.go` with table-driven tests for each action type, including `IGNORE` returning empty.

- [ ] **Step 4: Run tests and fix until passing**

Run: `go test ./internal/classifier/... -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/classifier/formatter.go internal/classifier/formatter_test.go
git commit -m "feat(classifier): Signal message formatter with tests"
```

---

## Task 4: Signal Client

**Files:**
- Create: `internal/signal/client.go`
- Create: `internal/signal/client_test.go`

**Interfaces:**
- Consumes: UNIX socket path, recipient phone number, message string.
- Produces: send success/error; logs failed messages to `logs/failed_alerts.log`.

**Why:** Sends alerts through the local signal-cli daemon.

- [ ] **Step 1: Define the client type and constructor**

Create `internal/signal/client.go`:

```go
package signal

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/sirupsen/logrus"
)

// Client sends messages through a signal-cli daemon UNIX socket.
type Client struct {
	socketPath string
	timeout    time.Duration
}

// NewClient creates a Signal client.
func NewClient(socketPath string) *Client {
	return &Client{socketPath: socketPath, timeout: 10 * time.Second}
}
```

- [ ] **Step 2: Implement JSON-RPC send over UNIX socket**

Add to `internal/signal/client.go`:

```go
type sendRequest struct {
	Type             string            `json:"type"`
	Username         string            `json:"username"`
	RecipientAddress map[string]string `json:"recipientAddress"`
	MessageBody      string            `json:"messageBody"`
}

// Send delivers a message to the recipient.
func (c *Client) Send(ctx context.Context, recipient, message string) error {
	conn, err := net.DialTimeout("unix", c.socketPath, c.timeout)
	if err != nil {
		c.logFallback(message, err)
		return fmt.Errorf("signal socket: %w", err)
	}
	defer conn.Close()

	req := sendRequest{
		Type:             "send",
		Username:         recipient,
		RecipientAddress: map[string]string{"number": recipient},
		MessageBody:      message,
	}

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		c.logFallback(message, err)
		return fmt.Errorf("signal encode: %w", err)
	}

	var resp map[string]interface{}
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		c.logFallback(message, err)
		return fmt.Errorf("signal decode: %w", err)
	}

	if resp["type"] != "send_success" {
		c.logFallback(message, fmt.Errorf("send failed: %v", resp))
		return fmt.Errorf("signal send failed: %v", resp)
	}

	return nil
}

func (c *Client) logFallback(message string, err error) {
	logrus.WithError(err).Error("Signal send failed; logging to fallback")
	_ = os.MkdirAll("logs", 0o755)
	path := filepath.Join("logs", "failed_alerts.log")
	f, openErr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if openErr != nil {
		logrus.WithError(openErr).Error("failed to open failed_alerts.log")
		return
	}
	defer f.Close()

	line := fmt.Sprintf("%s: %s\n", time.Now().Format(time.RFC3339), message)
	if _, wErr := f.WriteString(line); wErr != nil {
		logrus.WithError(wErr).Error("failed to write failed_alerts.log")
	}
}
```

- [ ] **Step 3: Write the failing test**

Create `internal/signal/client_test.go`:

```go
package signal

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSendSuccess(t *testing.T) {
	server, client := setupMockServer(t, `{"type":"send_success"}`)
	defer server.Close()

	ctx := context.Background()
	if err := client.Send(ctx, "+123", "hello"); err != nil {
		t.Fatalf("Send failed: %v", err)
	}
}

func TestSendFailure(t *testing.T) {
	server, client := setupMockServer(t, `{"type":"send_error","error":"blocked"}`)
	defer server.Close()

	ctx := context.Background()
	if err := client.Send(ctx, "+123", "hello"); err == nil {
		t.Fatal("expected error")
	}

	// Verify fallback log was written
	path := filepath.Join("logs", "failed_alerts.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("fallback log missing: %v", err)
	}
	if !strings.Contains(string(data), "hello") {
		t.Fatalf("fallback log missing message: %s", string(data))
	}
}

func setupMockServer(t *testing.T, response string) (net.Listener, *Client) {
	t.Helper()
	dir := t.TempDir()
	socket := filepath.Join(dir, "signal.sock")

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		scanner := bufio.NewScanner(conn)
		if scanner.Scan() {
			var req map[string]interface{}
			if err := json.Unmarshal(scanner.Bytes(), &req); err == nil {
				if req["type"] == "send" {
					_, _ = conn.Write([]byte(response + "\n"))
				}
			}
		}
	}()

	// Need a small delay for the goroutine to start listening
	time.Sleep(10 * time.Millisecond)
	return listener, NewClient(socket)
}
```

- [ ] **Step 4: Run tests and fix until passing**

Run: `go test ./internal/signal/... -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/signal/client.go internal/signal/client_test.go
git commit -m "feat(signal): UNIX socket JSON-RPC client with fallback logging"
```

---

## Task 5: Config Files (known services, blacklist, systemd)

**Files:**
- Modify: `config/known_services.json`
- Modify: `config/blacklist_domains.json`
- Modify: `systemd/email-manager.service`
- Create: `Makefile`
- Modify: `internal/config/config.go` (load JSON maps into Config)

**Interfaces:**
- Consumes: JSON files on disk.
- Produces: `Config.KnownServices map[string]string`, `Config.Blacklist map[string]string`.

**Why:** Heuristics and classifier need the known-service and blacklist databases; systemd and Makefile are needed for deployment.

- [ ] **Step 1: Populate known_services.json**

Fill `config/known_services.json` with the service list from `AI_Email_Manager_Implementation_Plan.md` §21 (E6). Use a flat JSON object mapping domain to display name. Include at least the 100+ domains listed. Keep it valid JSON.

- [ ] **Step 2: Populate blacklist_domains.json**

Fill `config/blacklist_domains.json` with the spoof domains from `AI_Email_Manager_Implementation_Plan.md` §21 (E6) blacklisted domains, e.g.:

```json
{
  "githüb.com": "github spoof",
  "googlé-security.com": "google spoof",
  "amaz0n.com": "amazon spoof",
  "paypa1.com": "paypal spoof",
  "app1e.com": "apple spoof",
  "micr0soft.com": "microsoft spoof",
  "netfl1x.com": "netflix spoof",
  "chase-security.net": "chase spoof",
  "bankofamerica-login.com": "bankofamerica spoof",
  "wellsfargo-verify.net": "wellsfargo spoof"
}
```

- [ ] **Step 3: Load JSON maps in Config**

Modify `internal/config/config.go` to read the two JSON files relative to the project root. Add fields to `Config`:

```go
KnownServices map[string]string
Blacklist     map[string]string
```

Add a helper:

```go
func loadJSONMap(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}
```

Call it in `Load` with default paths `config/known_services.json` and `config/blacklist_domains.json`. If a file is missing, return an error.

- [ ] **Step 4: Write systemd service file**

Write `systemd/email-manager.service`:

```ini
[Unit]
Description=AI Email Manager
After=network.target ollama.service signal-cli.service

[Service]
Type=simple
User=emailmanager
WorkingDirectory=/opt/email-manager
Environment=EMAIL_MANAGER_CONFIG=/opt/email-manager/config/.env
ExecStart=/usr/local/bin/email-manager
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

- [ ] **Step 5: Create Makefile**

Create `Makefile`:

```makefile
BINARY=email-manager
BUILD_DIR=./build

.PHONY: build run test install clean

build:
	go build -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY) ./cmd/manager

run: build
	$(BUILD_DIR)/$(BINARY)

test:
	go test ./...

install: build
	sudo cp $(BUILD_DIR)/$(BINARY) /usr/local/bin/
	sudo cp systemd/email-manager.service /etc/systemd/system/
	sudo systemctl daemon-reload
	sudo systemctl enable email-manager

clean:
	rm -rf $(BUILD_DIR)
```

- [ ] **Step 6: Add a test for config loading**

Create `internal/config/config_test.go` with tests that write temporary JSON files, call `config.Load`, and assert `KnownServices` and `Blacklist` contain expected entries.

- [ ] **Step 7: Run tests and fix until passing**

Run: `go test ./internal/config/... ./internal/classifier/... -v`

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add config/known_services.json config/blacklist_domains.json systemd/email-manager.service Makefile internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): known services, blacklist, systemd service, and Makefile"
```

---

## Task 6: Main Orchestrator

**Files:**
- Modify: `cmd/manager/main.go`

**Interfaces:**
- Consumes: Config, State DB, Gmail clients, Ollama client, Signal client, Classifier engine/formatter.
- Produces: continuous polling, alerts, logs, graceful shutdown.

**Why:** Ties all components into a runnable daemon.

- [ ] **Step 1: Refactor main to load config files and clients**

Update `cmd/manager/main.go` to:

```go
func main() {
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

	cfg, err := config.Load("config/.env")
	if err != nil { logrus.Fatal(err) }

	db, err := state.Open(cfg.DBPath)
	if err != nil { logrus.Fatal(err) }
	defer db.Close()

	if err := db.PurgeOldData(); err != nil { logrus.Warn(err) }

	ollamaClient := ollama.New(cfg.OllamaURL, cfg.OllamaModel)
	if err := ollamaClient.Ping(context.Background()); err != nil {
		logrus.WithError(err).Warn("Ollama not reachable")
	}

	signalClient := signal.NewClient(cfg.SignalSocket)

	engine := classifier.NewEngine(db, ollamaClient, cfg.KnownServices, cfg.Blacklist)
	formatter := classifier.NewFormatter()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	for _, acct := range cfg.Accounts {
		wg.Add(1)
		go func(account config.Account) {
			defer wg.Done()
			pollAccount(ctx, account, cfg, db, engine, formatter, signalClient)
		}(acct)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	logrus.Info("Email manager started")
	<-sigChan
	logrus.Info("Shutting down...")
	cancel()
	wg.Wait()
}
```

Add imports for `sync`, `time`, `context`, `os/signal`, `syscall`, and all internal packages.

- [ ] **Step 2: Implement `pollAccount` loop**

Add `pollAccount`:

```go
func pollAccount(ctx context.Context, account config.Account, cfg *config.Config, db *state.DB, engine *classifier.Engine, formatter *classifier.Formatter, signalClient *signal.Client) {
	log := logrus.WithField("account", account.Email)
	ticker := time.NewTicker(time.Duration(cfg.PollInterval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		client, err := gmail.NewClient(account.Name, account.Email, "config/credentials.json", db)
		if err != nil {
			log.WithError(err).Error("failed to create Gmail client")
			if err := db.RecordError(account.Email, err.Error()); err != nil {
				log.WithError(err).Error("failed to record error")
			}
			continue
		}

		emails, err := client.Poll(ctx)
		if err != nil {
			log.WithError(err).Error("failed to poll Gmail")
			if err := db.RecordError(account.Email, err.Error()); err != nil {
				log.WithError(err).Error("failed to record error")
			}
			continue
		}

		for _, email := range emails {
			processEmail(ctx, email, db, engine, formatter, signalClient)
		}
	}
}
```

- [ ] **Step 3: Implement `processEmail`**

Add `processEmail`:

```go
func processEmail(ctx context.Context, email models.Email, db *state.DB, engine *classifier.Engine, formatter *classifier.Formatter, signalClient *signal.Client) {
	log := logrus.WithFields(logrus.Fields{
		"account": email.Account,
		"from":    email.Sender,
		"subject": email.Subject,
	})

	duplicate, err := db.IsDuplicate(email.Account, email.ID)
	if err != nil {
		log.WithError(err).Warn("duplicate check failed")
	}
	if duplicate {
		log.Debug("skipping duplicate email")
		return
	}

	classification, err := engine.Classify(ctx, email)
	if err != nil {
		log.WithError(err).Error("classification failed")
		return
	}

	emailID, err := db.StoreEmail(email, *classification)
	if err != nil {
		log.WithError(err).Error("failed to store email")
		return
	}

	if classification.Action == "IGNORE" {
		log.WithField("action", "IGNORE").Info("ignoring email")
		return
	}

	// Rate limit: max 10 messages per account per hour per the plan
	recent, err := db.GetRecentAlerts(email.Account, 1)
	if err != nil {
		log.WithError(err).Warn("rate limit check failed")
	}
	if recent >= 10 {
		log.Warn("rate limit exceeded for account")
		return
	}

	message := formatter.Format(*classification)
	if message == "" {
		log.Warn("formatter produced empty message")
		return
	}

	if err := signalClient.Send(ctx, email.Account, message); err != nil {
		log.WithError(err).Error("Signal send failed")
		if err := db.LogSMS(emailID, email.Account, classification.Action, message, false, err.Error()); err != nil {
			log.WithError(err).Error("failed to log SMS failure")
		}
		return
	}

	if err := db.MarkAlerted(emailID); err != nil {
		log.WithError(err).Error("failed to mark alerted")
	}
	if err := db.LogSMS(emailID, email.Account, classification.Action, message, true, ""); err != nil {
		log.WithError(err).Error("failed to log SMS success")
	}
}
```

- [ ] **Step 4: Add dry-run mode support**

Read `DRY_RUN` env var. If `true`/`1`, skip Signal sends and log the formatted message instead:

```go
if os.Getenv("DRY_RUN") == "1" || os.Getenv("DRY_RUN") == "true" {
	logrus.WithField("message", message).Info("DRY_RUN: would send")
	_ = db.MarkAlerted(emailID)
	return
}
```

- [ ] **Step 5: Verify the build**

Run: `go build -o ./build/manager ./cmd/manager`

Expected: builds without error.

- [ ] **Step 6: Run tests**

Run: `go test ./...`

Expected: PASS (all previously added tests still pass).

- [ ] **Step 7: Commit**

```bash
git add cmd/manager/main.go
git commit -m "feat(main): goroutine-per-account polling loop and orchestration"
```

---

## Task 7: Tests, Build, and Integration Verification

**Files:**
- Create/expand: any missing `_test.go` files (heuristics, state, etc.)
- Modify: ensure `go test ./...` passes.

**Interfaces:**
- All existing and new public APIs.

**Why:** Verify the integrated pipeline works and guard against regressions.

- [ ] **Step 1: Add heuristic tests**

Create `internal/heuristics/heuristics_test.go` with table-driven tests for:
- `PreFilter` returns `BREACH_ALERT` for blacklisted domain.
- `PreFilter` returns `CODE` for a verification-code email body.
- `PreFilter` returns `SECURITY_EVENT` for a known-service password-changed email.
- `PreFilter` returns `SUBSCRIPTION` for a payment-failed email.
- `PreFilter` returns `IGNORE` for a newsletter with `List-Id` header.
- `PreFilter` returns `LLM` for an ambiguous email from an unknown domain.

- [ ] **Step 2: Add state DB tests**

Create `internal/state/db_test.go` with tests for:
- `Open` creates the schema and `Health` returns counts.
- `StoreEmail` inserts and updates on conflict.
- `MarkAlerted` sets `alerted` and `alert_time`.
- `GetRecentAlerts` counts SMS log entries in the last N hours.
- `PurgeOldData` removes old emails and SMS logs.

Use `t.TempDir()` for the database path.

- [ ] **Step 3: Run the full test suite**

Run: `go test ./...`

Expected: PASS.

- [ ] **Step 4: Build the binary**

Run: `make build` or `go build -o ./build/manager ./cmd/manager`

Expected: binary produced at `./build/manager`.

- [ ] **Step 5: Run format check**

Run: `gofmt -l .`

Expected: no output (all files formatted).

- [ ] **Step 6: Commit**

```bash
git add internal/heuristics/heuristics_test.go internal/state/db_test.go
git commit -m "test: heuristic, state, and integration test coverage"
```

---

## Completion Criteria

- `go test ./...` passes.
- `go build -o ./build/manager ./cmd/manager` succeeds.
- `gofmt -l .` returns no unformatted files.
- All config files are populated and valid JSON.
- The daemon can be started with `DRY_RUN=1 ./build/manager` and will poll Gmail, classify emails, and log the Signal messages it would send without actually sending.
- No email body is persisted to SQLite or logs.
