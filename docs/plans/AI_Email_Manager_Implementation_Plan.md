
# LOCAL AI EMAIL MANAGER — IMPLEMENTATION PLAN
## Document Version: 1.0
## Date: 2026-06-14
## Classification: Working Draft — Contains Exploration Flags

---

## 1. EXECUTIVE SUMMARY

A self-hosted, locally-running AI system that monitors multiple Gmail accounts, uses a local LLM (7B-8B parameters) to classify and summarize emails, and sends Signal alerts for important messages, 2FA codes, security events, and subscription notifications. All email content stays on local hardware; only summaries and codes leave via Signal.

---

## 2. SYSTEM ARCHITECTURE

```
┌─────────────────────────────────────────────────────────────┐
│                    GMAIL SERVERS (Google)                      │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────────────┐   │
│  │ work@       │ │ personal@   │ │ finance@            │   │
│  │ company.com │ │ gmail.com   │ │ gmail.com            │   │
│  └──────┬──────┘ └──────┬──────┘ └──────────┬──────────┘   │
└─────────┼───────────────┼───────────────────┼──────────────┘
          │               │                   │
          └───────────────┼───────────────────┘
                          │ IMAP/API (encrypted)
                          ▼
┌─────────────────────────────────────────────────────────────┐
│              LOCAL EMAIL MANAGER (Self-Hosted)               │
│  ┌─────────────────────────────────────────────────────┐    │
│  │ 1. EMAIL INGESTION & FETCHING                        │    │
│  │    • IMAP polling or Gmail API webhooks              │    │
│  │    • Multi-account credential management             │    │
│  │    • State tracking (last seen UID per folder)       │    │
│  └─────────────────────────────────────────────────────┘    │
│                          │                                   │
│                          ▼                                   │
│  ┌─────────────────────────────────────────────────────┐    │
│  │ 2. PRE-FILTERING & HEURISTICS LAYER                  │    │
│  │    • Spam skip (Gmail already filtered)              │    │
│  │    • Rule-based phishing heuristics (50ms)           │    │
│  │    • Code extraction regex (fast path)              │    │
│  │    • Subscription pattern matching                  │    │
│  │    • Security event keyword detection               │    │
│  └─────────────────────────────────────────────────────┘    │
│                          │                                   │
│                          ▼                                   │
│  ┌─────────────────────────────────────────────────────┐    │
│  │ 3. LOCAL LLM INFERENCE (Ollama/llama.cpp)            │    │
│  │    • Model: Llama 3.1 8B or Qwen 2.5 7B (4-bit)     │    │
│  │    • System prompt for classification                │    │
│  │    • JSON output parsing                             │    │
│  │    • Only invoked for non-IGNORE emails              │    │
│  └─────────────────────────────────────────────────────┘    │
│                          │                                   │
│                          ▼                                   │
│  ┌─────────────────────────────────────────────────────┐    │
│  │ 4. DECISION & ROUTING ENGINE                         │    │
│  │    • Action routing (SUMMARY/CODE/SECURITY/SUB/BREACH)│   │
│  │    • Rate limiting & deduplication                   │    │
│  │    • Cross-account correlation                       │    │
│  │    • Priority queue management                       │    │
│  └─────────────────────────────────────────────────────┘    │
│                          │                                   │
│                          ▼                                   │
│  ┌─────────────────────────────────────────────────────┐    │
│  │ 5. SIGNAL DELIVERY (E2E encrypted)                   │    │
│  │    • Formatted message generation                    │    │
│  │    • Rate limiting & batching                        │    │
│  │    • Delivery confirmation tracking                  │    │
│  └─────────────────────────────────────────────────────┘    │
│                          │                                   │
│                          ▼                                   │
│  ┌─────────────────────────────────────────────────────┐    │
│  │ 6. STATE & FEEDBACK STORAGE (SQLite)                 │    │
│  │    • Email metadata & classification history           │    │
│  │    • Sender baselines & reputation                   │    │
│  │    • Security event correlation                      │    │
│  │    • Subscription tracking                           │    │
│  │    • User feedback (reply STOP/1-5)                  │    │
│  └─────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────┘
```

---

## 3. SYSTEM PROMPT (FINAL)

```
You are an email triage agent. Your job is to analyze emails and decide what action to take.

For each email, you must respond with ONLY a JSON object in this exact format:

{
  "action": "SUMMARY" | "CODE" | "SECURITY_EVENT" | "BREACH_ALERT" | "SUBSCRIPTION" | "IGNORE",
  "account": "string - the email address this was sent to",
  "reason": "string - one sentence why",
  "summary": "string - 2-3 sentence summary if action is SUMMARY, SECURITY_EVENT, or SUBSCRIPTION, else null",
  "sender": "string - display name and email",
  "subject": "string - email subject",
  "code": "string - verification code if found, else null",
  "code_source": "string - service name (Google, GitHub, AWS, etc.) if code found, else null",
  "security_type": "PASSWORD_CHANGED" | "NEW_DEVICE" | "RECOVERY_INITIATED" | "SUSPICIOUS_ACTIVITY" | "ACCOUNT_LOCKED" | "API_KEY_CHANGED" | null,
  "sub_type": "PAYMENT_FAILED" | "TRIAL_EXPIRING" | "RENEWAL_UPCOMING" | "PRICE_INCREASE" | "CANCELLATION_CONFIRMED" | null,
  "urgency": "LOW" | "MEDIUM" | "HIGH" | "CRITICAL",
  "link_hint": "string - domain of any link if relevant, else null",
  "amount": "string - dollar amount if mentioned, else null",
  "due_date": "string - date if mentioned, else null"
}

Rules:

ACTION SUMMARY: Important emails needing attention. Include summary, urgency, link_hint.

ACTION CODE: Emails containing 2FA/verification codes. Extract the code and identify the source service.

ACTION SECURITY_EVENT: Legitimate security notifications that don't contain codes but require awareness. Set security_type and summary describing what happened.

ACTION BREACH_ALERT: Suspicious security emails, spoofed senders, unexpected credential requests, or security events that don't match expected patterns. Flag for immediate alert.

ACTION SUBSCRIPTION: Payment-related emails from known services. Set sub_type, amount, and due_date if found.

ACTION IGNORE: Newsletters, promotions, social notifications, routine shipping confirmations, successful payment receipts with no action needed.

CODE extraction rules:
- Look for patterns: "Your code is", "Verification code", "OTP", "2FA code", "Security code", "Enter this code", "Authentication code", "Sign-in code", "One-time password"
- Service-specific patterns:
  - GitHub: "verification code", "device verification", digits following "code"
  - AWS: "security code", "MFA code", "console sign-in"
  - Google/Microsoft: "verification code", "sign-in code", "authenticate"
  - Banks: "one-time passcode", "secure code", "OTP" (often 6 digits)
  - Generic: 4-8 digit sequences near "code" or "verify", alphanumeric if explicitly labeled
- Extract exactly as shown (preserve dashes, spaces if part of code: "123-456" or "ABC 123")
- If multiple codes present, extract the one most prominently displayed or labeled as "verification"
- If no explicit code found but email is clearly 2FA-related, set code to "CHECK_EMAIL" and action to CODE

SECURITY_EVENT detection rules:
- "Your password was changed" / "Password updated" → security_type: PASSWORD_CHANGED
- "New device signed in" / "Unrecognized device" / "New login" → security_type: NEW_DEVICE
- "Account recovery initiated" / "Password reset requested" / "Recovery email added" → security_type: RECOVERY_INITIATED
- "Suspicious activity detected" / "Unusual sign-in attempt" → security_type: SUSPICIOUS_ACTIVITY
- "Account temporarily locked" / "Sign-in blocked" → security_type: ACCOUNT_LOCKED
- "API key created" / "Access token generated" / "Secret key changed" → security_type: API_KEY_CHANGED

SECURITY_EVENT validation:
- Verify sender domain matches claimed service (google.com for Google, github.com for GitHub, etc.)
- Check DKIM/SPF passed if headers available
- If sender is suspicious or domain mismatched → escalate to BREACH_ALERT instead

SUBSCRIPTION detection rules:
- "Payment failed" / "Your card was declined" / "We couldn't process your payment" / "Billing issue" → sub_type: PAYMENT_FAILED
- "Free trial ends" / "Trial expires" / "Your trial is ending" / "Convert to paid" / "Trial period ends" → sub_type: TRIAL_EXPIRING
- "Your subscription renews" / "Upcoming charge" / "Auto-renewal" / "Will be charged" → sub_type: RENEWAL_UPCOMING
- "Price increase" / "New pricing" / "Rate change" / "Updated subscription cost" → sub_type: PRICE_INCREASE
- "Subscription cancelled" / "Your plan has ended" / "Membership terminated" → sub_type: CANCELLATION_CONFIRMED

SUBSCRIPTION validation:
- Verify sender domain matches known service (netflix.com, spotify.com, adobe.com, etc.)
- If sender is suspicious or domain mismatched → escalate to BREACH_ALERT
- Extract amount: look for $X.XX, $XX, or "amount of $X"
- Extract due_date: look for "on June 15", "by July 1", "in 3 days", "tomorrow", "within 24 hours"

URGENCY rules:
- CRITICAL: Security events, codes, boss emails with ASAP, medical emergencies, financial fraud alerts, payment failed on critical service (bank, insurance, utilities)
- HIGH: Action required with deadline, important client, financial transaction, password changed (if you didn't initiate), trial expiring within 24 hours, payment failed on active subscription
- MEDIUM: FYI that needs reading, meeting invites, project updates, new device (if you recognize it), renewal upcoming within 7 days, trial expiring within 3 days
- LOW: Everything else that isn't IGNORE

Never include the full email body in output. Never invent information not in the email. Never hallucinate codes, security events, or subscription details.
```

---

## 4. SIGNAL MESSAGE OUTPUT FORMATS

### 4.1 CODE Action
```
🔐 {account}: {code_source} code {code}
```
Example: `🔐 personal@gmail.com: GitHub code 847291`

If code not extractable:
```
🔐 {account}: {code_source} 2FA code — check email manually
```

### 4.2 SECURITY_EVENT Action
```
{emoji} {account} — {security_type}
{summary}
🔗 Check {account_label} if you didn't do this
```
Emoji mapping:
- PASSWORD_CHANGED: 🔑
- NEW_DEVICE: 📱
- RECOVERY_INITIATED: 🚨
- SUSPICIOUS_ACTIVITY: ⚠️
- ACCOUNT_LOCKED: 🔒
- API_KEY_CHANGED: 🔧

### 4.3 BREACH_ALERT Action
```
🚨 {account}: SUSPICIOUS — {reason}
DO NOT CLICK LINKS. Verify via official app or type URL manually.
```

### 4.4 SUBSCRIPTION Action
```
{emoji} {account} — {sub_type}
{summary}
{amount} | {due_date}
🔗 Check {account_label}
```
Emoji mapping:
- PAYMENT_FAILED: 💳
- TRIAL_EXPIRING: ⏳
- RENEWAL_UPCOMING: 📅
- PRICE_INCREASE: 📈
- CANCELLATION_CONFIRMED: ✅

### 4.5 SUMMARY Action
```
{emoji} {account}
{sender}
{subject}
{summary}
🔗 Check {account_label}
```
Emoji mapping:
- CRITICAL: 🔴
- HIGH: 🟠
- MEDIUM: 🟡
- LOW: ⚪

---

## 5. HARDWARE REQUIREMENTS

### Minimum Setup
- **CPU**: Any modern quad-core (Intel i5 8th gen+, AMD Ryzen 5, Apple M1)
- **RAM**: 8GB minimum, 16GB recommended
- **Storage**: 20GB free (10GB for OS, 10GB for model weights)
- **Network**: Broadband for IMAP/API polling and Signal messaging
- **GPU**: Optional — CPU inference is sufficient for 7B models at this volume

### Recommended Setup
- **CPU**: 6-core modern processor
- **RAM**: 16GB
- **Storage**: SSD with 30GB free
- **GPU**: 6GB+ VRAM for 3-5x faster inference (optional but pleasant)
- **Example hardware**: Intel NUC, Beelink mini PC, old gaming desktop, Raspberry Pi 5 (8GB) with reduced model

### Performance Expectations
- 7B model on CPU: ~10-20 emails/minute, 1-3s latency per email
- 7B model on GPU (6GB VRAM): ~50-100+ emails/minute, 0.2-0.5s latency
- Daily compute: ~4-5 minutes for 150 emails across 3 accounts
- LLM invoked on ~20-30% of emails after heuristics filtering

---

## 6. SOFTWARE STACK

### 6.1 Core Components
| Layer | Tool | Purpose | Alternative |
|-------|------|---------|-------------|
| **Model Serving** | Ollama | Run local LLM, REST API | llama.cpp, vLLM |
| **Model** | Llama 3.1 8B (4-bit) | Classification & summarization | Qwen 2.5 7B, Mistral 7B |
| **Workflow Engine** | Go + goroutines + `github.com/robfig/cron/v3` | Orchestration, polling, routing | n8n, Huginn, Node-RED |
| **Email Fetching** | `google.golang.org/api/gmail/v1` | Gmail API client | IMAP (deprecated) |
| **State Storage** | SQLite | Metadata, baselines, tracking | PostgreSQL if scaling |
| **Messaging** | Signal CLI (UNIX socket) | E2E encrypted alerts | Telegram, ntfy.sh |
| **Process Manager** | systemd / docker-compose | Keep services running | pm2, supervisord |

### 6.2 Optional Enhancements
| Feature | Tool | Purpose |
|---------|------|---------|
| GPU Acceleration | CUDA/ROCm | Faster inference |
| Reverse Proxy | nginx | If adding web dashboard later |
| Monitoring | Prometheus + Grafana | Track volumes, latency, errors |
| Secrets Management | `github.com/joho/godotenv` + file permissions | Store API keys, credentials |

---

## 7. DATABASE SCHEMA (SQLite)

```sql
-- Core email metadata
CREATE TABLE emails (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account TEXT NOT NULL,
    uid TEXT NOT NULL,
    message_id TEXT,
    sender TEXT,
    sender_domain TEXT,
    subject TEXT,
    received_at TIMESTAMP,
    fetched_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    action TEXT,
    urgency TEXT,
    reason TEXT,
    summary TEXT,
    code TEXT,
    code_source TEXT,
    security_type TEXT,
    sub_type TEXT,
    amount TEXT,
    due_date TEXT,
    link_hint TEXT,
    alerted BOOLEAN DEFAULT 0,
    alert_time TIMESTAMP,
    UNIQUE(account, uid)
);

-- Per-account fetch state
CREATE TABLE account_state (
    account TEXT PRIMARY KEY,
    last_checked TIMESTAMP,
    last_uid TEXT,
    error_count INTEGER DEFAULT 0,
    last_error TEXT,
    active BOOLEAN DEFAULT 1
);

-- Sender reputation baselines
CREATE TABLE sender_baseline (
    email_address TEXT PRIMARY KEY,
    first_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_seen TIMESTAMP,
    email_count INTEGER DEFAULT 0,
    typical_flags TEXT,          -- JSON array of common actions
    last_security_event TIMESTAMP,
    last_wire_request TIMESTAMP,
    trust_score REAL DEFAULT 0.5  -- 0.0 to 1.0
);

-- Security events for correlation
CREATE TABLE security_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    detected_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    event_type TEXT,
    accounts_involved TEXT,      -- JSON array
    pattern TEXT,
    source_ips TEXT,             -- JSON array if available
    alert_sent BOOLEAN DEFAULT 0,
    resolved BOOLEAN DEFAULT 0
);

-- Subscription tracking
CREATE TABLE subscription_tracker (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    service_name TEXT,
    account TEXT,
    sub_type TEXT,
    amount TEXT,
    billing_cycle TEXT,
    next_renewal DATE,
    trial_end_date DATE,
    active BOOLEAN DEFAULT 1,
    first_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_updated TIMESTAMP
);

-- Signal delivery log
CREATE TABLE sms_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email_id INTEGER,
    account TEXT,
    action TEXT,
    message_preview TEXT,
    sent_at TIMESTAMP,
    delivered BOOLEAN,
    error TEXT,
    FOREIGN KEY (email_id) REFERENCES emails(id)
);

-- User feedback (reply to Signal)
CREATE TABLE feedback (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email_id INTEGER,
    feedback_type TEXT,          -- 'STOP', 'URGENT', 'FALSE_POSITIVE', '1-5'
    received_at TIMESTAMP,
    FOREIGN KEY (email_id) REFERENCES emails(id)
);

-- Indexes for performance
CREATE INDEX idx_emails_account ON emails(account);
CREATE INDEX idx_emails_received ON emails(received_at);
CREATE INDEX idx_emails_action ON emails(action);
CREATE INDEX idx_emails_alerted ON emails(alerted);
CREATE INDEX idx_security_events_time ON security_events(detected_at);
```

---

## 8. SETUP STEPS

### Phase 1: Environment Preparation
1. **Provision hardware** (see Section 5)
2. **Install OS**: Ubuntu 22.04 LTS or Debian 12 recommended
3. **Install base dependencies**:
   ```bash
   sudo apt update && sudo apt install -y golang-go git curl make
   # Verify: go version
   ```
4. **Install Ollama**:
   ```bash
   curl -fsSL https://ollama.com/install.sh | sh
   ollama pull llama3.1:8b
   # Verify: ollama run llama3.1:8b "Say hello"
   ```
5. **Create project directory**:
   ```bash
   mkdir -p ~/email-manager/{cmd/manager,internal,config,data,logs,systemd}
   cd ~/email-manager
   go mod init github.com/yourname/email-manager
   ```

### Phase 2: Go Dependencies
```bash
go get google.golang.org/api/gmail/v1
go get golang.org/x/oauth2
go get modernc.org/sqlite
go get github.com/robfig/cron/v3
go get github.com/joho/godotenv
go get github.com/sirupsen/logrus
```

### Phase 3: Configuration
Create `config/.env`:
```bash
# Gmail IMAP credentials (app passwords, NOT regular passwords)
WORK_EMAIL=work@company.com
WORK_PASSWORD=xxxx-xxxx-xxxx-xxxx
PERSONAL_EMAIL=personal@gmail.com
PERSONAL_PASSWORD=xxxx-xxxx-xxxx-xxxx
FINANCE_EMAIL=finance@gmail.com
FINANCE_PASSWORD=xxxx-xxxx-xxxx-xxxx

# Signal
SIGNAL_SOCKET=/run/signal-cli/socket
USER_PHONE=+19876543210

# Ollama
OLLAMA_URL=http://localhost:11434
OLLAMA_MODEL=llama3.1:8b

# Polling interval (seconds)
POLL_INTERVAL=120

# Rate limits
MAX_SMS_PER_HOUR=5
MAX_SMS_PER_ACCOUNT_PER_2MIN=1
```

### Phase 4: Core Implementation
**[EXPLORATION FLAG: E1]** — Need to determine if Go's `google.golang.org/api/gmail/v1` generated client is sufficient or if custom HTTP client is needed. OAuth2 is required for reliable multi-account polling.

Develop the following modules:
1. `email_fetcher.py` — IMAP connection, polling, UID tracking
2. `heuristics.py` — Pre-filtering, regex extraction, sender validation
3. `llm_client.py` — Ollama API wrapper, prompt formatting, JSON parsing
4. `classifier.py` — Decision engine, action routing, urgency logic
5. `signal_client.py` — Signal daemon socket, JSON-RPC, message formatting
6. `state_manager.py` — SQLite operations, baselines, correlation
7. `main.py` — Orchestration loop, error handling, logging

### Phase 5: Testing
1. **Dry run mode**: Process emails without sending Signal messages, log actions
2. **Single account test**: Connect one Gmail, verify classification accuracy
3. **Multi-account test**: Add second and third accounts, verify no cross-contamination
4. **Breach simulation**: Send test phishing email to verify BREACH_ALERT triggering
5. **Code extraction test**: Register for 2FA on test services, verify code Signal accuracy
6. **Subscription test**: Monitor trial expiration emails, verify SUBSCRIPTION action

### Phase 6: Deployment
1. **Systemd service**:
   ```ini
   [Unit]
   Description=AI Email Manager
   After=network.target ollama.service

   [Service]
   Type=simple
   User=emailmanager
   WorkingDirectory=/home/emailmanager/email-manager
   Environment=EMAIL_MANAGER_CONFIG=/opt/email-manager/config/.env
   ExecStart=/usr/local/bin/email-manager
   Restart=always
   RestartSec=10

   [Install]
   WantedBy=multi-user.target
   ```
2. **Log rotation**: Configure via `logrotate`
3. **Backup**: SQLite database to external storage daily

---

## 9. EXPLORATION FLAGS & CLARIFICATIONS NEEDED

### [E1] GMAIL ACCESS METHOD: IMAP vs. API
**Status**: NEEDS DECISION
**Description**: Gmail supports both IMAP and Google API (Gmail API). Each has tradeoffs for this use case.

| Factor | IMAP | Gmail API |
|--------|------|-----------|
| Authentication | App password (less secure, being phased out) | OAuth2 (more secure, more complex) |
| Real-time | Polling only | Webhooks (push notifications) |
| Rate limits | ~10 queries/second | 1 billion quota units/day (generous) |
| Label access | Can read labels | Can read AND use Gmail's own classifications |
| Setup complexity | Simple | Requires Google Cloud project, OAuth consent screen |
| Multi-account | Separate connections per account | Same OAuth app, different tokens |
| DKIM/SPF headers | Available in raw fetch | Available in raw fetch |

**Recommendation**: Start with IMAP + app passwords for rapid prototyping. Migrate to Gmail API with OAuth2 if app passwords are deprecated or if webhook latency becomes important.

**Action**: Test IMAP app password generation for target accounts. If blocked, pivot to API immediately.

---

### [E2] MESSAGING: Signal vs. Alternatives
**Status**: NEEDS DECISION
**Description**: Signal provides free, E2E encrypted messaging. Alternatives exist with different trade-offs.

| Option | Cost | Pros | Cons |
|--------|------|------|------|
| Signal | $0 | E2E encrypted, no per-message fees, open source | Requires app installation, phone-linked device |
| Telegram Bot | $0 | Easy setup, no phone linking | Less private, requires Telegram app |
| ntfy.sh | $0 (self-hosted) | Simple HTTP push, no app ecosystem | Self-hosted server required |
| Matrix | $0 | Decentralized, federated | Complex setup, smaller user base |
| WhatsApp Business API | ~$0.005/msg | Huge user base | Meta charges, business verification required |

**Recommendation**: Signal for privacy-first personal use. Links as secondary device to existing phone number.

**Action**: Install signal-cli, link to existing Signal account.

---

### [E3] MODEL SELECTION & QUANTIZATION
**Status**: NEEDS TESTING
**Description**: 7B-8B models at 4-bit quantization are recommended, but exact model choice affects accuracy and speed.

| Model | Size | Speed (CPU) | Code Accuracy | Security Accuracy | Notes |
|-------|------|-------------|---------------|-------------------|-------|
| Llama 3.1 8B | 4.7GB | Baseline | Good | Good | Safe default |
| Qwen 2.5 7B | 4.4GB | Similar | Excellent | Very good | Better instruction following |
| Mistral 7B | 4.1GB | Similar | Good | Good | Established, well-tested |
| Gemma 2 9B | 5.4GB | Slower | Good | Good | Google model, may align with Gmail patterns |

**Recommendation**: Test Llama 3.1 8B and Qwen 2.5 7B on 50-100 real emails. Measure:
1. JSON parse rate (should be >95%)
2. Code extraction accuracy (should be >90%)
3. False positive rate on IGNORE emails (should be <5%)

**Action**: Run A/B test with both models on exported email samples. No PII in test data.

---

### [E4] CROSS-ACCOUNT CORRELATION DEPTH
**Status**: NEEDS SCOPE DEFINITION
**Description**: How sophisticated should cross-account pattern detection be?

**Options**:
1. **Basic**: Same sender domain hits multiple accounts within time window → possible campaign
2. **Intermediate**: Same subject pattern or similar body text across accounts → coordinated phishing
3. **Advanced**: IP geolocation correlation, header analysis, timing clustering with statistical significance

**Recommendation**: Implement Basic in v1.0. Intermediate in v1.1 if false positive rate is acceptable. Advanced only if running dedicated security operations.

**Action**: Define time window (suggest 60 minutes) and minimum account threshold (suggest 2 accounts) for correlation alerts.

---

### [E5] USER FEEDBACK MECHANISM
**Status**: NEEDS DESIGN
**Description**: How does user reply to Signal messages to provide feedback?

**Options**:
1. **Reply with number**: Reply "1" through "5" to rate importance accuracy. Reply "STOP" to suppress future similar emails.
2. **Reply with keyword**: Reply "URGENT" if we missed urgency. Reply "IGNORE" if false positive. Reply "DONE" after handling.
3. **No reply**: One-way alerts only. Feedback via separate channel (web UI, weekly email digest).
4. **Smart replies**: Signal CLI receive mode captures reply, updates sender baseline automatically.

**Recommendation**: Start with Option 3 (no reply) for simplicity. Add Option 4 (Signal receive mode) in v1.1 if desired.

**Action**: Determine if two-way Signal is worth the receive mode complexity for v1.0.

---

### [E6] SECURITY EMAIL VALIDATION
**Status**: NEEDS IMPLEMENTATION DETAIL
**Description**: How strictly should we validate security email authenticity?

**Questions**:
- Should we maintain a whitelist of exact sender addresses for security emails (e.g., `noreply@google.com`)?
- How to handle forwarded security emails (legitimate but breaking SPF/DKIM)?
- Should we query DNS for DMARC records on flagged emails, or trust IMAP headers?
- What about internal company security emails with custom domains?

**Recommendation**: 
- Maintain service → domain mapping (google.com, github.com, etc.)
- Check DKIM/SPF if headers present, but don't block on failure alone
- Allow user-configured custom domains for work/internal security emails
- When in doubt, escalate to BREACH_ALERT rather than trust

**Action**: Create `config/trusted_domains.json` for user-editable whitelist.

---

### [E7] SUBSCRIPTION SERVICE DATABASE
**Status**: NEEDS COMPLETION
**Description**: The subscription tracker needs a known-service database to validate senders.

**Initial service list** (expandable):
```json
{
  "netflix.com": "Netflix",
  "spotify.com": "Spotify",
  "apple.com": "Apple",
  "adobe.com": "Adobe",
  "microsoft.com": "Microsoft",
  "github.com": "GitHub",
  "amazon.com": "Amazon",
  "aws.amazon.com": "AWS",
  "dropbox.com": "Dropbox",
  "notion.so": "Notion",
  "slack.com": "Slack",
  "zoom.us": "Zoom",
  "hulu.com": "Hulu",
  "disneyplus.com": "Disney+",
  "playstation.com": "PlayStation",
  "xbox.com": "Xbox",
  "chase.com": "Chase",
  "bankofamerica.com": "Bank of America",
  "wellsfargo.com": "Wells Fargo"
}
```

**Action**: User to review and expand list based on actual subscriptions. Unknown services can still trigger SUBSCRIPTION action if patterns match, but with lower confidence.

---

### [E8] PRIVACY & DATA RETENTION
**Status**: NEEDS POLICY DECISION
**Description**: How long to retain email metadata and content?

**Options**:
1. **Minimal**: Keep only last 30 days of metadata, no email body storage ever
2. **Standard**: Keep 90 days metadata for baseline learning, no body storage
3. **Analytical**: Keep 1 year metadata, store first 1000 chars of body for model improvement

**Recommendation**: Option 1 (Minimal) for maximum privacy. Email body is never stored locally; only processed in memory and passed to local LLM.

**Action**: Confirm retention policy. Implement automatic SQLite vacuum and purge.

---

### [E9] FAILOVER & ERROR HANDLING
**Status**: NEEDS DESIGN
**Description**: What happens when components fail?

**Scenarios to handle**:
- Ollama crashes or model unload: Queue emails, retry with backoff, alert user after 3 failures
- Gmail IMAP disconnects: Exponential backoff reconnect, don't spam connections
- Signal daemon failure: Queue messages, retry, log undelivered
- SQLite corruption: Backup restoration, graceful degradation to stateless mode
- System reboot: Resume from last known UID, don't re-process old emails

**Recommendation**: Implement circuit breaker pattern for external services. Maintain dead-letter queue for failed Signal messages. Log everything to local files.

**Action**: Define maximum retry counts and backoff intervals. Design alert mechanism for system health (separate from email alerts).

---

### [E10] SCALING BEYOND 3 ACCOUNTS
**Status**: FUTURE CONSIDERATION
**Description**: Current design targets 3-5 personal accounts. What if needs grow?

**Scaling triggers**:
- 10+ accounts: Consider PostgreSQL instead of SQLite
- 1000+ emails/day: Add Redis for queue buffering, consider GPU
- Multiple users: Add authentication layer, separate per-user databases
- Enterprise: Add audit logging, role-based access, compliance features

**Recommendation**: Don't over-engineer v1.0. SQLite + Go handles 5 accounts and 500 emails/day comfortably.

**Action**: Document scaling thresholds in code comments. No action needed for initial deployment.

---

## 10. SUCCESS CRITERIA

| Metric | Target | Measurement Method |
|--------|--------|-------------------|
| False positive rate (IGNORE → SUMMARY) | <5% | Weekly manual review of 20 random Signal alerts |
| False negative rate (SUMMARY → IGNORE) | <2% | Track emails user later marks as missed |
| Code extraction accuracy | >95% | Count correct codes vs. total 2FA emails |
| Security event detection | 100% of real events | Simulate/test with known security emails |
| Breach alert false positive | <10% | Track BREACH_ALERTs that were legitimate |
| System uptime | >99% | Monitor with systemd status + log checks |
| Signal delivery latency | <30s from email receipt | Log fetch_time → alert_time delta |
| User satisfaction | "Set it and forget it" | Subjective, quarterly review |

---

## 11. RISK REGISTER

| Risk | Likelihood | Impact | Mitigation |
|------|-----------|--------|------------|
| Gmail app passwords deprecated | Medium | High | [E1] Plan OAuth2 migration path |
| Signal daemon offline | Low | High | [E2] Log fallback, queue for retry |
| LLM hallucinates code | Low | High | Regex pre-extraction + validation |
| False BREACH_ALERT on legitimate email | Medium | Medium | [E6] Conservative validation, user whitelist |
| System offline during critical email | Low | High | [E9] Health monitoring, user awareness |
| SQLite corruption | Low | High | Daily backups, WAL mode |
| Model bias misses non-English emails | Medium | Medium | [E3] Test multilingual capability |
| Privacy leak via Signal metadata | Low | Medium | E2E encrypted, minimal metadata |

---

## 12. DOCUMENT CONTROL

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | 2026-06-14 | AI Assistant | Initial comprehensive plan |

**Next Review**: After [E1] through [E5] are resolved and initial prototype is running.

**Distribution**: Local file system only. No cloud storage.

---

*END OF IMPLEMENTATION PLAN*


## 13. MESSAGING PLATFORM DECISION (RESOLVED)

### [E2-RESOLVED] Signal as Linked Device
**Status**: DECIDED — 2026-06-14
**Decision**: Signal via signal-cli linked as secondary device
**Rationale**: User already has Signal installed, sufficient linked device slots available, zero per-message cost, end-to-end encryption

**Implementation**: signal-cli daemon running as systemd service, communicating via UNIX socket. Bot links to user's existing Signal phone number as secondary device (no extra phone number required). Messages sent to user's own number create a dedicated self-chat alert thread.

**Setup**: See Section 8, Phase 2 — signal-cli installation and linking

**Trade-offs accepted**:
- Requires phone to be online for initial linking (one-time)
- If phone is offline, signal-cli cannot send (acceptable for home server use)
- Occupies one linked device slot (user confirmed availability)

---

## 14. SIGNAL INTEGRATION SPECIFICATION

### 14.1 Architecture
```
[Gmail API] -> [Local AI Manager] -> [signal-cli daemon] -> [Signal Server] -> [Your Phone]
  (OAuth2)       (Ollama/JSON)        (UNIX socket)        (E2E encrypted)    (Your #)
```

### 14.2 signal-cli Daemon Setup
```bash
# Install
wget https://github.com/AsamK/signal-cli/releases/download/v0.13.5/signal-cli-0.13.5.tar.gz
tar xf signal-cli-0.13.5.tar.gz
sudo cp -r signal-cli-0.13.5 /opt/signal-cli

# Link to existing account (generates QR code)
/opt/signal-cli/bin/signal-cli link --name "EmailManager"
# Scan QR code with Signal phone app: Settings -> Linked Devices -> Link New Device

# Create systemd service
sudo tee /etc/systemd/system/signal-cli.service << 'EOF'
[Unit]
Description=Signal CLI Daemon
After=network.target

[Service]
Type=simple
User=emailmanager
ExecStart=/opt/signal-cli/bin/signal-cli daemon --socket /run/signal-cli/socket
RuntimeDirectory=signal-cli
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now signal-cli
```

### 14.3 Go Client Module
```go
# src/signal_client.py
import socket
import json
import logging
import os
from datetime import datetime

logger = logging.getLogger(__name__)

SIGNAL_SOCKET = "/run/signal-cli/socket"

class SignalClient:
    def __init__(self, socket_path: str = SIGNAL_SOCKET):
        self.socket_path = socket_path
        self.timeout = 10

    def send_alert(self, recipient: str, message: str) -> bool:
        try:
            sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            sock.settimeout(self.timeout)
            sock.connect(self.socket_path)

            request = {
                "type": "send",
                "username": recipient,
                "recipientAddress": {"number": recipient},
                "messageBody": message
            }

            sock.send((json.dumps(request) + "
").encode())
            response_data = sock.recv(4096).decode()
            sock.close()

            response = json.loads(response_data)
            success = response.get("type") == "send_success"

            if not success:
                logger.error(f"Signal send failed: {response}")

            return success

        except Exception as e:
            logger.error(f"Signal connection failed: {e}")
            self._log_fallback(message)
            return False

    def _log_fallback(self, message: str):
        os.makedirs("logs", exist_ok=True)
        with open("logs/failed_alerts.log", "a") as f:
            f.write(f"{datetime.now().isoformat()}: {message}
")
```

### 14.4 Messaging Module
The messaging layer uses Signal CLI via UNIX socket. `signal_client.go` handles JSON-RPC communication.

**Rate limiting adjusted for Signal**:
- Signal has no strict rate limits for personal use, but we maintain courtesy limits
- Max 10 messages per minute to avoid flooding
- Max 50 messages per hour
- CODE and BREACH_ALERT actions bypass batching (immediate send)
- SUMMARY and SUBSCRIPTION actions batch within 2-minute window if multiple arrive

### 14.5 Message Formatting for Signal
Signal supports basic formatting:
- *bold* for emphasis
- _italic_ for secondary info
- Code blocks with triple backticks for extracted codes

Updated format examples:

**CODE action:**
```
🔐 personal@gmail.com
*GitHub verification code*
```847291```
```

**SECURITY_EVENT:**
```
🔑 work@company.com
*PASSWORD CHANGED*
GitHub password changed June 14, 2:30 PM from California IP.
_Verify via official app if you didn't do this._
```

**BREACH_ALERT:**
```
🚨 finance@gmail.com
*SUSPICIOUS EMAIL DETECTED*
Fake Chase security alert from non-Chase domain.
*DO NOT CLICK LINKS.* Verify via official app only.
```

**SUBSCRIPTION:**
```
💳 personal@gmail.com
*PAYMENT FAILED — Netflix*
Monthly charge $15.49 failed. Update payment method by June 16 to avoid interruption.
```

**SUMMARY:**
```
🟠 work@company.com
*Sarah Chen (CTO) — Q3 Roadmap*
Need draft by Friday EOD for board presentation Tuesday. Reply needed to confirm scope.
```

---

## 15. UPDATED COST STRUCTURE (FINAL)

| Component | Cost | Notes |
|-----------|------|-------|
| Gmail API | $0 | Generous free quota for personal use |
| Signal messaging | $0 | E2E encrypted, no per-message fees |
| Ollama / LLM | $0 | Local inference, no API costs |
| Hardware | $0 | Existing machine or one-time purchase |
| **Total ongoing** | **$0** | Fully self-hosted, zero recurring costs |

---

## 16. UPDATED EXPLORATION FLAGS (POST-RESOLUTION)

| Flag | Status | Resolution |
|------|--------|------------|
| E1 | ACTIVE | Gmail API with OAuth2 — implementation needed |
| E2 | **RESOLVED** | Signal linked device, no extra number, $0 cost |
| E3 | ACTIVE | Model A/B testing — Llama 3.1 8B default, Qwen 2.5 7B alternative |
| E4 | ACTIVE | Cross-account correlation — Basic v1.0, Intermediate v1.1 |
| E5 | ACTIVE | User feedback — One-way v1.0, two-way v1.1 if needed |
| E6 | ACTIVE | Security validation — User-editable domain whitelist |
| E7 | ACTIVE | Subscription service database — 20 initial services, user-expandable |
| E8 | ACTIVE | Data retention — 30-day metadata, no body storage |
| E9 | ACTIVE | Failover design — Circuit breaker, dead-letter queue |
| E10 | FUTURE | Scaling — SQLite sufficient for 3-5 accounts |
| E11 | **RESOLVED** | Signal device linking — User confirmed sufficient slots |
| E12 | ACTIVE | Push vs. polling — Gmail API history.list polling default, Pub/Sub optional |

---

## 17. REVISED SETUP PHASES

### Phase 1: Environment (unchanged)
### Phase 2: Signal Setup (Messaging layer)
1. Download and install signal-cli
2. Link to existing Signal account via QR code
3. Create systemd service for daemon mode
4. Test send/receive to self
5. Verify daemon socket accessible from Go

### Phase 3: Gmail API Setup (replaces IMAP setup)
1. Create Google Cloud project
2. Enable Gmail API
3. Configure OAuth consent screen (External, personal use)
4. Add `gmail.readonly` scope
5. Download credentials.json
6. Run OAuth flow for each account, store refresh tokens
7. Test `history.list` incremental sync

### Phase 4: Core Implementation (updated)
Develop modules:
1. `gmail_client.py` — Gmail API wrapper, OAuth management, incremental sync
2. `signal_client.py` — Signal daemon socket communication, message formatting
3. `heuristics.py` — Pre-filtering (unchanged)
4. `llm_client.py` — Ollama API (unchanged)
5. `classifier.py` — Decision engine (unchanged)
6. `state_manager.py` — SQLite (unchanged)
7. `main.py` — Orchestration (updated for Gmail API + Signal)

### Phase 5-6: Testing & Deployment (unchanged)

---

## 18. DOCUMENT REVISION HISTORY

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | 2026-06-14 | AI Assistant | Initial comprehensive plan |
| 1.1 | 2026-06-14 | AI Assistant | Resolved E2 (Signal linked device), added Signal integration spec, switched to Signal messaging, updated cost structure to $0, added E11/E12, revised setup phases |

**Next Review**: After E1, E3, E6 resolution and initial prototype testing.

---

*END OF REVISED IMPLEMENTATION PLAN*


## 19. LANGUAGE STACK DECISION (RESOLVED)

### [E13-RESOLVED] Language Stack
**Status**: DECIDED — 2026-06-14
**Decision**: Go (Golang)
**Rationale**: User already familiar with Go, prefers single binary deployment, type safety, and goroutine concurrency. Accepts additional upfront complexity for long-term maintainability.

**Trade-offs accepted**:
- Hand-written Gmail API client (lower-level than high-level SDKs)
- Explicit OAuth2 token refresh logic
- Verbose error handling (`if err != nil` pattern)
- Struct definitions required for all JSON parsing

**Mitigations**:
- `google.golang.org/api/gmail/v1` provides generated client (lower-level but functional)
- `golang.org/x/oauth2` handles token exchange and refresh
- `modernc.org/sqlite` provides pure-Go SQLite (no CGO)
- `net` stdlib handles UNIX socket to signal-cli trivially

---

## 20. GO STACK SPECIFICATION

### 20.1 Module Structure
```
email-manager/
├── cmd/
│   └── manager/
│       └── main.go              # Entry point, orchestration
├── internal/
│   ├── config/
│   │   └── config.go            # .env loading, struct validation
│   ├── gmail/
│   │   ├── client.go            # Gmail API wrapper, history.list sync
│   │   ├── oauth.go             # OAuth2 flow, token storage/refresh
│   │   └── parse.go             # Email parsing, header extraction
│   ├── signal/
│   │   └── client.go            # signal-cli UNIX socket, JSON-RPC
│   ├── ollama/
│   │   └── client.go            # HTTP API, prompt formatting
│   ├── heuristics/
│   │   ├── filter.go            # Pre-filtering rules
│   │   ├── codes.go             # Regex code extraction
│   │   ├── security.go          # Security event keywords
│   │   └── subscription.go      # Subscription pattern matching
│   ├── classifier/
│   │   ├── engine.go            # Decision routing, action mapping
│   │   └── formatter.go         # Signal message formatting
│   ├── state/
│   │   └── db.go                # SQLite schema, queries, migrations
│   └── models/
│       └── types.go             # Shared structs: Email, Classification, Alert
├── config/
│   ├── .env                     # Secrets (gitignored)
│   └── trusted_domains.json     # E6: User-editable domain whitelist
├── data/
│   └── email_manager.db         # SQLite database
├── logs/
│   └── *.log                    # Application logs
├── go.mod
├── go.sum
└── Makefile                     # Build, test, install targets
```

### 20.2 Dependencies (go.mod)
```go
module github.com/user/email-manager

go 1.22

require (
	google.golang.org/api v0.180.0          // Gmail API generated client
	golang.org/x/oauth2 v0.20.0             // OAuth2 flow + token refresh
	modernc.org/sqlite v1.29.5              // Pure-Go SQLite (no CGO)
	github.com/robfig/cron/v3 v3.0.1        // Cron scheduling for polling
	github.com/joho/godotenv v1.5.1         // .env file loading
	github.com/sirupsen/logrus v1.9.3       // Structured logging
)
```

### 20.3 Key Implementation Patterns

**Goroutine-per-account polling**:
```go
func main() {
    cfg := config.Load("config/.env")
    db := state.Open(cfg.DBPath)
    ollama := ollama.NewClient(cfg.OllamaURL, cfg.Model)
    signal := signal.NewClient(cfg.SignalSocket)

    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    var wg sync.WaitGroup
    for _, acct := range cfg.Accounts {
        wg.Add(1)
        go func(account config.Account) {
            defer wg.Done()
            pollAccount(ctx, account, db, ollama, signal)
        }(acct)
    }

    // Graceful shutdown on SIGINT/SIGTERM
    sigChan := make(chan os.Signal, 1)
    signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
    <-sigChan
    cancel()
    wg.Wait()
}
```

**Gmail incremental sync**:
```go
type Client struct {
    service   *gmail.Service
    account   string
    historyID uint64
    db        *state.DB
}

func (c *Client) Poll(ctx context.Context) ([]models.Email, error) {
    // history.list returns changes since last sync
    call := c.service.Users.History.List("me").StartHistoryId(c.historyID)
    resp, err := call.Context(ctx).Do()
    if err != nil {
        return nil, fmt.Errorf("history.list failed: %w", err)
    }

    var emails []models.Email
    for _, record := range resp.History {
        for _, added := range record.MessagesAdded {
            msg, err := c.service.Users.Messages.Get("me", added.Message.Id).
                Format("full").Context(ctx).Do()
            if err != nil {
                logrus.WithError(err).Warn("failed to fetch message")
                continue
            }
            emails = append(emails, c.parseMessage(msg))
        }
    }

    if resp.HistoryId > c.historyID {
        c.historyID = resp.HistoryId
        c.db.UpdateHistoryID(c.account, c.historyID)
    }

    return emails, nil
}
```

**Signal JSON-RPC over UNIX socket**:
```go
type Client struct {
    socketPath string
}

type sendRequest struct {
    Type             string            `json:"type"`
    Username         string            `json:"username"`
    RecipientAddress map[string]string `json:"recipientAddress"`
    MessageBody      string            `json:"messageBody"`
}

func (c *Client) SendAlert(recipient, message string) error {
    conn, err := net.Dial("unix", c.socketPath)
    if err != nil {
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
        return fmt.Errorf("encode: %w", err)
    }

    var resp map[string]interface{}
    if err := json.NewDecoder(conn).Decode(&resp); err != nil {
        return fmt.Errorf("decode: %w", err)
    }

    if resp["type"] != "send_success" {
        return fmt.Errorf("send failed: %v", resp)
    }
    return nil
}
```

**Ollama HTTP client**:
```go
type Client struct {
    baseURL string
    model   string
    client  *http.Client
}

func (c *Client) Classify(ctx context.Context, email models.Email) (*models.Classification, error) {
    payload := map[string]interface{}{
        "model": c.model,
        "prompt": buildPrompt(email),
        "format": "json",
        "options": map[string]interface{}{
            "temperature": 0.1,
            "num_predict": 512,
        },
    }

    body, _ := json.Marshal(payload)
    req, _ := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/generate", bytes.NewReader(body))

    resp, err := c.client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    var result struct {
        Response string `json:"response"`
    }
    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, err
    }

    return parseClassification(result.Response)
}
```

### 20.4 Build & Deployment

```makefile
# Makefile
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

```ini
# systemd/email-manager.service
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

---

## 21. UPDATED EXPLORATION FLAGS (POST-RESOLUTION)

| Flag | Status | Resolution |
|------|--------|------------|
| E1 | ACTIVE | Gmail API with OAuth2 — Go implementation needed |
| E2 | **RESOLVED** | Signal linked device, no extra number, $0 cost |
| E3 | ACTIVE | Model A/B testing — Llama 3.1 8B default, Qwen 2.5 7B alternative |
| E4 | ACTIVE | Cross-account correlation — Basic v1.0, Intermediate v1.1 |
| E5 | ACTIVE | User feedback — One-way v1.0, two-way v1.1 if needed |
| E6 | ACTIVE | Security validation — User-editable domain whitelist |
| E7 | ACTIVE | Subscription service database — 20 initial services, user-expandable |
| E8 | ACTIVE | Data retention — 30-day metadata, no body storage |
| E9 | ACTIVE | Failover design — Circuit breaker, dead-letter queue |
| E10 | FUTURE | Scaling — SQLite sufficient for 3-5 accounts |
| E11 | **RESOLVED** | Signal device linking — User confirmed sufficient slots |
| E12 | ACTIVE | Push vs. polling — Gmail API history.list polling default, Pub/Sub optional |
| E13 | **RESOLVED** | Language stack — Go selected, single binary, goroutine concurrency |

---

## 22. REVISED DOCUMENT REVISION HISTORY

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | 2026-06-14 | AI Assistant | Initial comprehensive plan (since migrated to Go v1.2) |
| 1.1 | 2026-06-14 | AI Assistant | Resolved E2 (Signal), E11 (device slots), switched to Signal, $0 cost |
| 1.2 | 2026-06-14 | AI Assistant | Resolved E13 (Go stack), added Go module structure, dependencies, implementation patterns, Makefile, systemd service |

**Next Review**: After E1, E3, E6 resolution and initial prototype testing.

---

*END OF REVISED IMPLEMENTATION PLAN v1.2*


## 23. EXPLORATION FLAGS — ALL RESOLVED

### [E1-RESOLVED] Gmail API OAuth2
**Status**: DECIDED — 2026-06-14
**Decision**: Use `google.golang.org/api/gmail/v1` generated client with out-of-band OAuth flow
**Implementation**:
- `gmail/oauth.go` handles OAuth2 flow via `golang.org/x/oauth2`
- Out-of-band (copy-paste) flow for headless server: generate URL, user opens in browser, copies auth code, pastes back to CLI
- Refresh tokens stored in SQLite per account
- Token refresh handled automatically by oauth2 library
- `history.list` incremental sync with per-account `historyId` stored in database
**Trade-off accepted**: More boilerplate than high-level SDKs, but generated client is functional and well-maintained

---

### [E2-RESOLVED] Signal as Linked Device
**Status**: DECIDED — 2026-06-14
**Decision**: Signal via signal-cli linked as secondary device
**Rationale**: User already has Signal installed, sufficient linked device slots available, zero per-message cost, end-to-end encryption
**Implementation**: signal-cli daemon running as systemd service, communicating via UNIX socket. Bot links to user's existing Signal phone number as secondary device (no extra phone number required). Messages sent to user's own number create a dedicated self-chat alert thread.
**Trade-offs accepted**:
- Requires phone to be online for initial linking (one-time)
- If phone is offline, signal-cli cannot send (acceptable for home server use)
- Occupies one linked device slot (user confirmed availability)

---

### [E3-RESOLVED] Model Choice
**Status**: DECIDED — 2026-06-14
**Decision**: Llama 3.1 8B as default, Qwen 2.5 7B as alternative for future testing
**Implementation**:
- Default: `ollama pull llama3.1:8b` (4.7GB, 4-bit quantization)
- A/B test with Qwen 2.5 7B if accuracy feels off after initial deployment
- Selection criteria: JSON parse rate >95%, code extraction accuracy >90%, false positive rate on IGNORE <5%
**Trade-off accepted**: Llama 3.1 is safe default; Qwen may have better instruction following but less proven at this specific task

---

### [E4-RESOLVED] Cross-Account Correlation
**Status**: DECIDED — 2026-06-14
**Decision**: Basic correlation for v1.0, Intermediate deferred to v1.1
**Implementation v1.0**:
- Same sender domain hits 2+ accounts within 60-minute window → alert "Possible campaign targeting multiple accounts"
- No content analysis or IP correlation
- Minimum threshold: 2 accounts, same sender domain, 60-minute window
**Implementation v1.1 (future)**:
- Same subject pattern or similar body text across accounts → coordinated phishing detection
- Statistical timing clustering
**Trade-off accepted**: Basic catches obvious bulk campaigns. Advanced correlation requires more state and risks false positives.

---

### [E5-RESOLVED] User Feedback
**Status**: DECIDED — 2026-06-14
**Decision**: One-way alerts only for v1.0, two-way feedback deferred to v1.1 if needed
**Implementation**:
- Signal messages are alerts only, not conversations
- No webhook handling for replies
- Feedback collected via separate mechanism if needed: manual review of `logs/` or weekly summary
- v1.1 option: Signal CLI receive mode for "STOP" / "1-5" rating replies
**Trade-off accepted**: Simpler architecture, no reply-state management. May miss user correction signals for model improvement.

---

### [E6-RESOLVED] Security Validation — Hybrid Approach
**Status**: DECIDED — 2026-06-14
**Decision**: Hybrid approach — Blacklist + Known Services + Neutral Default + Auto-Learn
**Rationale**: Whitelist was too aggressive — would trigger false BREACH_ALERTs on every new SaaS service until manually added. Hybrid assumes innocence until content proves otherwise.

**Implementation**:

#### 1. Blacklist (`config/blacklist_domains.json`)
Known phishing/spoof domains → instant BREACH_ALERT, no LLM needed.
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
  "bankofamerica-login.com": "bofa spoof",
  "wellsfargo-verify.net": "wells fargo spoof"
}
```

#### 2. Known Services (`config/known_services.json`)
100+ domains for accurate SUBSCRIPTION and SECURITY_EVENT classification. Unknown domains get normal LLM analysis.
```json
{
  "google.com": "Google",
  "github.com": "GitHub",
  "microsoft.com": "Microsoft",
  "apple.com": "Apple",
  "amazon.com": "Amazon",
  "aws.amazon.com": "AWS",
  "netflix.com": "Netflix",
  "spotify.com": "Spotify",
  "adobe.com": "Adobe",
  "dropbox.com": "Dropbox",
  "slack.com": "Slack",
  "zoom.us": "Zoom",
  "notion.so": "Notion",
  "figma.com": "Figma",
  "linear.app": "Linear",
  "vercel.com": "Vercel",
  "cloudflare.com": "Cloudflare",
  "digitalocean.com": "DigitalOcean",
  "heroku.com": "Heroku",
  
  "stripe.com": "Stripe",
  "paypal.com": "PayPal",
  "chase.com": "Chase",
  "bankofamerica.com": "Bank of America",
  "wellsfargo.com": "Wells Fargo",
  "citi.com": "Citi",
  "amex.com": "American Express",
  "discover.com": "Discover",
  "capitalone.com": "Capital One",
  "usbank.com": "US Bank",
  "ally.com": "Ally Bank",
  "schwab.com": "Charles Schwab",
  "fidelity.com": "Fidelity",
  "vanguard.com": "Vanguard",
  "turbotax.intuit.com": "TurboTax",
  "mint.intuit.com": "Mint",
  "creditkarma.com": "Credit Karma",
  "experian.com": "Experian",
  "equifax.com": "Equifax",
  "transunion.com": "TransUnion",
  "hulu.com": "Hulu",
  "disneyplus.com": "Disney+",
  "hbomax.com": "HBO Max",
  "paramountplus.com": "Paramount+",
  "peacocktv.com": "Peacock",
  "appletv.com": "Apple TV+",
  "youtube.com": "YouTube",
  "twitch.tv": "Twitch",
  "playstation.com": "PlayStation",
  "xbox.com": "Xbox",
  "nintendo.com": "Nintendo",
  "steam.com": "Steam",
  "epicgames.com": "Epic Games",
  "ubisoft.com": "Ubisoft",
  "ea.com": "EA",
  "activision.com": "Activision",
  "blizzard.com": "Blizzard",
  "linkedin.com": "LinkedIn",
  "twitter.com": "Twitter",
  "x.com": "X",
  "meta.com": "Meta",
  "instagram.com": "Instagram",
  "facebook.com": "Facebook",
  "whatsapp.com": "WhatsApp",
  "telegram.org": "Telegram",
  "discord.com": "Discord",
  "reddit.com": "Reddit",
  "pinterest.com": "Pinterest",
  "tiktok.com": "TikTok",
  "snapchat.com": "Snapchat",
  "uber.com": "Uber",
  "lyft.com": "Lyft",
  "airbnb.com": "Airbnb",
  "booking.com": "Booking.com",
  "expedia.com": "Expedia",
  "kayak.com": "Kayak",
  "delta.com": "Delta",
  "united.com": "United",
  "americanairlines.com": "American Airlines",
  "southwest.com": "Southwest",
  "jetblue.com": "JetBlue",
  "fedex.com": "FedEx",
  "ups.com": "UPS",
  "usps.com": "USPS",
  "dhl.com": "DHL",
  "costco.com": "Costco",
  "samsclub.com": "Sam's Club",
  "walmart.com": "Walmart",
  "target.com": "Target",
  "amazon.com": "Amazon",
  "bestbuy.com": "Best Buy",
  "home-depot.com": "Home Depot",
  "lowes.com": "Lowe's",
  "ikea.com": "IKEA",
  "wayfair.com": "Wayfair",
  "chewy.com": "Chewy",
  "zappos.com": "Zappos",
  "nordstrom.com": "Nordstrom",
  "macys.com": "Macy's",
  "sephora.com": "Sephora",
  "ulta.com": "Ulta",
  "grubhub.com": "Grubhub",
  "doordash.com": "DoorDash",
  "ubereats.com": "Uber Eats",
  "postmates.com": "Postmates",
  "instacart.com": "Instacart",
  "hellofresh.com": "HelloFresh",
  "blueapron.com": "Blue Apron",
  "nytimes.com": "New York Times",
  "wsj.com": "Wall Street Journal",
  "washingtonpost.com": "Washington Post",
  "theguardian.com": "The Guardian",
  "economist.com": "The Economist",
  "bloomberg.com": "Bloomberg",
  "ft.com": "Financial Times",
  "reuters.com": "Reuters",
  "ap.org": "Associated Press",
  "npr.org": "NPR",
  "pbs.org": "PBS",
  "coursera.org": "Coursera",
  "udemy.com": "Udemy",
  "edx.org": "edX",
  "khanacademy.org": "Khan Academy",
  "duolingo.com": "Duolingo",
  "strava.com": "Strava",
  "fitbit.com": "Fitbit",
  "garmin.com": "Garmin",
  "whoop.com": "WHOOP",
  "peloton.com": "Peloton",
  "nike.com": "Nike",
  "adidas.com": "Adidas",
  "underarmour.com": "Under Armour",
  "lululemon.com": "Lululemon",
  "patagonia.com": "Patagonia",
  "northface.com": "The North Face",
  "rei.com": "REI",
  "backcountry.com": "Backcountry",
  "cabelas.com": "Cabela's",
  "basspro.com": "Bass Pro Shops",
  "dickssportinggoods.com": "Dick's Sporting Goods",
  "academy.com": "Academy Sports",
  "autozone.com": "AutoZone",
  "oreillyauto.com": "O'Reilly Auto",
  "advanceautoparts.com": "Advance Auto Parts",
  "napaonline.com": "NAPA",
  "goodyear.com": "Goodyear",
  "michelinman.com": "Michelin",
  "firestone.com": "Firestone",
  "jiffylube.com": "Jiffy Lube",
  "valvoline.com": "Valvoline",
  "geico.com": "GEICO",
  "progressive.com": "Progressive",
  "statefarm.com": "State Farm",
  "allstate.com": "Allstate",
  "nationwide.com": "Nationwide",
  "libertymutual.com": "Liberty Mutual",
  "usaa.com": "USAA",
  "farmers.com": "Farmers",
  "travelers.com": "Travelers",
  "aetna.com": "Aetna",
  "anthem.com": "Anthem",
  "bluecross.com": "Blue Cross",
  "cigna.com": "Cigna",
  "humana.com": "Humana",
  "kaiserpermanente.org": "Kaiser Permanente",
  "unitedhealthcare.com": "UnitedHealthcare",
  "medicare.gov": "Medicare",
  "irs.gov": "IRS",
  "ssa.gov": "Social Security",
  "uscis.gov": "USCIS",
  "state.gov": "State Department",
  "usps.com": "USPS",
  "dmv.org": "DMV",
  "court": "Various Courts"
}
```

#### 3. Neutral Default
- Unknown domain not in blacklist or known services → normal LLM analysis with full system prompt
- No auto-escalation to BREACH_ALERT based on domain alone
- LLM evaluates content, sender patterns, urgency markers

#### 4. Auto-Learn
- When user manually corrects a BREACH_ALERT (e.g., "this was actually legitimate"), add sender domain to known services
- When user reports a missed phishing email, add domain to blacklist
- Log all corrections to `logs/domain_learning.log` for periodic batch review
- Optional v1.1: Automatic whitelist expansion based on sender reputation scoring

**Trade-off accepted**: Larger initial config file (100+ domains). Requires occasional maintenance to add new services. But dramatically lower false positive rate than whitelist-only approach.

---

### [E7-RESOLVED] Subscription Service Database
**Status**: DECIDED — 2026-06-14
**Decision**: 100+ initial services in `config/known_services.json` (shared with E6 known services). Expand as encountered.
**Implementation**:
- Subscription detection uses same known_services.json as security validation
- Unknown services still trigger SUBSCRIPTION action if regex patterns match (payment/trial/renewal keywords)
- Lower confidence for unknown services → include "Unrecognized service" in summary
- User adds new services to JSON config as needed
**Trade-off accepted**: Some unknown SaaS tools may not be recognized immediately, but LLM content analysis catches them via keyword patterns.

---

### [E8-RESOLVED] Data Retention
**Status**: DECIDED — 2026-06-14
**Decision**: 30-day metadata retention, no email body storage ever
**Implementation**:
- SQLite stores: account, sender, subject, action, urgency, timestamp, classification JSON
- Email body processed in memory only, passed to Ollama, then garbage collected
- No full text, no attachments, no raw MIME stored
- Weekly `VACUUM` on SQLite database
- Automatic purge of records older than 30 days via cron job or application startup cleanup
**Trade-off accepted**: Cannot re-analyze old emails if model improves. But maximum privacy and minimal storage.

---

### [E9-RESOLVED] Failover & Error Handling
**Status**: DECIDED — 2026-06-14
**Decision**: 3 retries with exponential backoff, circuit breaker pattern, dead-letter queue
**Implementation**:

#### Gmail API Failures:
- 3 retries: 1s, 2s, 4s backoff
- After 3 failures: pause account polling for 5 minutes, log to `logs/gmail_errors.log`
- Resume automatically, alert user if account offline >30 minutes

#### Signal Failures:
- 3 retries: immediate, 2s, 5s
- After 3 failures: write to `logs/failed_alerts.log` with timestamp
- Queue alerts in memory, burst-send when Signal reconnects
- If Signal down >10 minutes, alert user on next successful send: "⚠️ N alerts queued while Signal was offline"

#### Ollama Failures:
- 2 retries: immediate, 3s
- After 2 failures: mark email as "unclassified", store for later retry
- If Ollama down >15 minutes: fallback to heuristics-only mode (regex code extraction, keyword security detection)

#### System Health:
- Heartbeat log every 5 minutes to `logs/heartbeat.log`
- systemd `Restart=always` for all services
- Alert on startup if any dependency (Ollama, signal-cli) is not running

**Trade-off accepted**: Some alerts may be delayed during outages. But no alerts are lost permanently.

---

### [E10-RESOLVED] Scaling
**Status**: DECIDED — 2026-06-14
**Decision**: Defer scaling concerns. SQLite + Go sufficient for current scope.
**Implementation**:
- Current target: 3-5 accounts, <500 emails/day
- SQLite handles this comfortably
- Revisit if: 10+ accounts, 1000+ emails/day, multiple users, or audit/compliance requirements
- Scaling path documented in code comments: PostgreSQL for 10+ accounts, Redis for queue buffering, dedicated GPU for 1000+ emails/day
**Trade-off accepted**: No over-engineering for hypothetical future needs.

---

### [E11-RESOLVED] Signal Device Linking
**Status**: DECIDED — 2026-06-14
**Decision**: User confirmed sufficient linked device slots on Signal account
**Implementation**: signal-cli links as secondary device to existing phone number. No extra phone number required.
**Trade-off accepted**: Occupies one device slot. If slots become scarce, user can unlink less-used devices.

---

### [E12-RESOLVED] Push vs. Polling
**Status**: DECIDED — 2026-06-14
**Decision**: Polling with `history.list` every 2 minutes. Pub/Sub deferred to future if latency becomes critical.
**Implementation**:
- Each account goroutine polls `history.list` every 2 minutes
- `historyId` stored per account for incremental sync (only fetches changes)
- `startHistoryId` parameter ensures no duplicate processing
- If no changes, API call is lightweight (~50ms)
- Pub/Sub push notifications require Google Cloud billing, HTTPS webhook endpoint, SSL certificate — not worth complexity for personal use
**Trade-off accepted**: 2-minute max latency between email arrival and alert. Acceptable for non-real-time use case.

---

### [E13-RESOLVED] Language Stack
**Status**: DECIDED — 2026-06-14
**Decision**: Go (Golang)
**Rationale**: User already familiar with Go, prefers single binary deployment, type safety, goroutine concurrency. Accepts additional upfront complexity for long-term maintainability.
**Trade-offs accepted**:
- Hand-written Gmail API client (lower-level than high-level SDKs)
- Explicit OAuth2 token refresh logic
- Verbose error handling (`if err != nil` pattern)
- Struct definitions required for all JSON parsing
**Mitigations**:
- `google.golang.org/api/gmail/v1` provides generated client (lower-level but functional)
- `golang.org/x/oauth2` handles token exchange and refresh
- `modernc.org/sqlite` provides pure-Go SQLite (no CGO)
- `net` stdlib handles UNIX socket to signal-cli trivially

---

## 24. FINAL EXPLORATION FLAGS SUMMARY

| Flag | Status | Resolution | Key Decision |
|------|--------|------------|--------------|
| E1 | **RESOLVED** | Gmail API OAuth2 | `google.golang.org/api/gmail/v1`, out-of-band flow, SQLite token storage |
| E2 | **RESOLVED** | Signal linked device | $0 cost, E2E encrypted, no extra number |
| E3 | **RESOLVED** | Model choice | Llama 3.1 8B default, Qwen 2.5 7B for future A/B test |
| E4 | **RESOLVED** | Cross-account correlation | Basic v1.0 (same sender, 60min, 2+ accounts), Intermediate v1.1 |
| E5 | **RESOLVED** | User feedback | One-way v1.0, two-way v1.1 if needed |
| E6 | **RESOLVED** | Security validation | **Hybrid**: Blacklist (10 domains) + Known Services (100+ domains) + Neutral Default + Auto-Learn |
| E7 | **RESOLVED** | Subscription database | Shared known_services.json (100+ services), expand as encountered |
| E8 | **RESOLVED** | Data retention | 30-day metadata, no body storage, weekly VACUUM |
| E9 | **RESOLVED** | Failover | 3 retries exponential backoff, circuit breaker, dead-letter queue |
| E10 | **RESOLVED** | Scaling | Defer. SQLite + Go sufficient for 3-5 accounts |
| E11 | **RESOLVED** | Signal device slots | User confirmed availability |
| E12 | **RESOLVED** | Push vs. polling | `history.list` every 2 minutes, Pub/Sub deferred |
| E13 | **RESOLVED** | Language stack | Go, single binary, goroutine concurrency |

**ALL FLAGS RESOLVED. Ready for implementation.**

---

## 25. UPDATED DOCUMENT REVISION HISTORY

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | 2026-06-14 | AI Assistant | Initial comprehensive plan (since migrated to Go v1.2) |
| 1.1 | 2026-06-14 | AI Assistant | Resolved E2 (Signal), E11 (device slots), switched to Signal, $0 cost |
| 1.2 | 2026-06-14 | AI Assistant | Resolved E13 (Go stack), added Go module structure, dependencies, implementation patterns |
| 1.3 | 2026-06-14 | AI Assistant | **Resolved all remaining flags (E1, E3, E4, E5, E6, E7, E8, E9, E10, E12)**. Added hybrid security validation spec with blacklist + known services + auto-learn. Added 100+ domain known_services.json. Finalized all architectural decisions. |

**Status: READY FOR IMPLEMENTATION**
**Next Step: Draft `go.mod`, `cmd/manager/main.go`, and core module scaffolding**

---

*END OF REVISED IMPLEMENTATION PLAN v1.3 — ALL FLAGS RESOLVED*


## 26. IMPLEMENTATION PROGRESS TRACKER

### 26.1 Completed Modules

| Module | Status | Date | Notes |
|--------|--------|------|-------|
| **Project Structure** | ✅ COMPLETE | 2026-06-14 | Go module initialized, 14 packages, GoLand IDE configured |
| **Config Loading** | ✅ COMPLETE | 2026-06-14 | `internal/config/config.go` — `.env` parsing, multi-account struct, validation |
| **State (SQLite)** | ✅ COMPLETE | 2026-06-14 | `internal/state/db.go` + `queries.go` — Schema, migrations, WAL mode, 30-day purge, health check, all CRUD operations |
| **Gmail OAuth2** | ✅ COMPLETE | 2026-06-14 | `internal/gmail/oauth.go` — Full OAuth2 flow: auth URL → browser → code → token → DB storage → auto-refresh. Tested and working. |
| **Gmail Client** | ✅ COMPLETE | 2026-06-14 | `internal/gmail/client.go` — `history.list` incremental sync, `initialSync` for first run, message parsing, header extraction, sender/domain parsing, base64 decoding |

### 26.2 Partial / Needs Work

| Module | Status | Gap | Priority |
|--------|--------|-----|----------|
| **HTML Parsing** | 🔄 STUB | `stripHTML` returns raw HTML with placeholder text. Need proper HTML→text converter for emails without `text/plain` part. | Medium |
| **Body Truncation** | 🔄 MISSING | No limit on email body size sent to LLM. Risk of OOM or token overflow. Need ~4000 char limit. | High |
| **Attachment Handling** | ⬜ SKIPPED | Intentionally omitted for v1.0. Acceptable for privacy-focused design. | Future |

### 26.3 Remaining Modules (Priority Order)

| # | Module | Files | Purpose | Complexity |
|---|--------|-------|---------|------------|
| 1 | **Heuristics** | `internal/heuristics/filter.go`, `codes.go`, `security.go`, `subscription.go` | Pre-filtering: skip obvious spam, regex code extraction, security keyword detection, subscription pattern matching | Medium |
| 2 | **Ollama Client** | `internal/ollama/client.go` | HTTP API to local LLM, prompt building with system prompt, JSON response parsing | Medium |
| 3 | **Classifier** | `internal/classifier/engine.go`, `formatter.go` | Decision routing: heuristics + LLM → action selection, Signal message formatting with emoji/templates | Medium |
| 4 | **Signal Client** | `internal/signal/client.go` | UNIX socket JSON-RPC to signal-cli daemon, message sending, error fallback | Medium |
| 5 | **Main Orchestrator** | `cmd/manager/main.go` (refactor) | Goroutine-per-account polling loop, error handling, rate limiting, graceful shutdown, health monitoring | Medium |
| 6 | **Infrastructure Setup** | `systemd/`, `config/*.json` | Install Ollama, install signal-cli, create blacklist/known_services JSON, systemd service units | Low |
| 7 | **Testing & Tuning** | — | Dry run mode, accuracy validation, false positive measurement, model A/B test if needed | Ongoing |
| 8 | **Deployment** | `Makefile`, `install.sh` | `go build`, binary install, systemd enable, log rotation | Low |

### 26.4 Known Issues & Decisions

| Issue | Decision | Date |
|-------|----------|------|
| Database driver name | `modernc.org/sqlite` uses `"sqlite"` driver, DSN needs `file:` prefix | 2026-06-14 |
| Log formatting | `logrus.Infof` (not `logrus.Info`) for printf-style formatting | 2026-06-14 |
| Relative paths | `config/.env` works when run from project root; executable-path detection for production | 2026-06-14 |
| OAuth flow | Out-of-band (copy-paste code) working; tested with real Gmail account | 2026-06-14 |
| Incremental sync | `history.list` with `historyId` persistence; fallback to `initialSync` on expired history | 2026-06-14 |

### 26.5 Next Immediate Task

**Module: Heuristics Layer**

Build `internal/heuristics/` package to pre-filter emails before LLM invocation:
- `filter.go` — Skip newsletters, promotions, automated receipts (rule-based)
- `codes.go` — Regex extraction for 2FA/verification codes (fast path)
- `security.go` — Keyword detection for security events (password changed, new device, etc.)
- `subscription.go` — Pattern matching for payment/trial/renewal emails

This reduces LLM calls by ~70% and enables instant CODE alerts without LLM latency.

---

## 27. UPDATED DOCUMENT REVISION HISTORY

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | 2026-06-14 | AI Assistant | Initial comprehensive plan (since migrated to Go v1.2) |
| 1.1 | 2026-06-14 | AI Assistant | Resolved E2 (Signal), E11 (device slots), switched to Signal, $0 cost |
| 1.2 | 2026-06-14 | AI Assistant | Resolved E13 (Go stack), added Go module structure, dependencies, implementation patterns |
| 1.3 | 2026-06-14 | AI Assistant | Resolved all remaining flags (E1, E3, E4, E5, E6, E7, E8, E9, E10, E12), hybrid security validation, 100+ domain known_services.json |
| 1.4 | 2026-06-14 | AI Assistant | **Added implementation progress tracker** — documented completed modules (Config, State, Gmail OAuth2, Gmail Client), identified partial work (HTML parsing, body truncation), and mapped remaining priority order |

**Status: IN PROGRESS — Core pipeline modules under development**
**Next Step: Build Heuristics Layer (`internal/heuristics/`)**

---

*END OF REVISED IMPLEMENTATION PLAN v1.4 — IN PROGRESS*
