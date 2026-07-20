package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/alecpullen/local-email-manager/internal/models"
)

const (
	maxBodyChars = 4000
	systemPrompt = `You are an email triage agent. Your job is to analyze emails and decide what action to take.

For each email, you must respond with ONLY a JSON object in this exact format:

{
  "action": "SUMMARY" | "CODE" | "SECURITY_EVENT" | "BREACH_ALERT" | "SUBSCRIPTION" | "IGNORE",
  "account": "string - the email address this was sent to",
  "reason": "string - one sentence why",
  "summary": "string - 2-3 sentence summary if action is SUMMARY, SECURITY_EVENT, or SUBSCRIPTION, else null",
  "sender": "string - display name and email",
  "subject": "string - email subject",
  "code": "string - verification code if found, else null",
  "code_source": "string - service name if code found, else null",
  "security_type": "PASSWORD_CHANGED" | "NEW_DEVICE" | "RECOVERY_INITIATED" | "SUSPICIOUS_ACTIVITY" | "ACCOUNT_LOCKED" | "API_KEY_CHANGED" | null,
  "sub_type": "PAYMENT_FAILED" | "TRIAL_EXPIRING" | "RENEWAL_UPCOMING" | "PRICE_INCREASE" | "CANCELLATION_CONFIRMED" | null,
  "urgency": "LOW" | "MEDIUM" | "HIGH" | "CRITICAL",
  "link_hint": "string - domain of any link if relevant, else null",
  "amount": "string - dollar amount if mentioned, else null",
  "due_date": "string - date if mentioned, else null"
}

ACTION rules:
- SUMMARY: Important emails needing attention. Include summary, urgency, link_hint.
- CODE: Emails containing 2FA/verification codes. Extract the code and identify the source service.
- SECURITY_EVENT: Legitimate security notifications from verified senders that don't contain codes.
- BREACH_ALERT: Suspicious security emails, spoofed senders, unexpected credential requests.
- SUBSCRIPTION: Payment-related emails. Set sub_type, amount, due_date if found.
- IGNORE: Newsletters, promotions, social notifications, routine shipping, successful payment receipts.

URGENCY rules:
- CRITICAL: Security events, codes, financial fraud, payment failed on critical service.
- HIGH: Action required with deadline, password changed, trial expiring within 24 hours.
- MEDIUM: FYI needing reading, new device, renewal within 7 days.
- LOW: Everything else not IGNORE.

Never include the full email body. Never invent codes, security events, or subscription details.`
)

// Client talks to a local Ollama instance
type Client struct {
	baseURL    string
	model      string
	httpClient *http.Client
}

// New creates an Ollama client
func New(baseURL, model string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

type generateRequest struct {
	Model   string                 `json:"model"`
	System  string                 `json:"system"`
	Prompt  string                 `json:"prompt"`
	Format  string                 `json:"format"`
	Stream  bool                   `json:"stream"`
	Options map[string]interface{} `json:"options"`
}

type generateResponse struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

// Classify sends an email to Ollama and parses the classification response
func (c *Client) Classify(ctx context.Context, email models.Email) (*models.Classification, error) {
	payload := generateRequest{
		Model:  c.model,
		System: systemPrompt,
		Prompt: buildPrompt(email),
		Format: "json",
		Stream: false,
		Options: map[string]interface{}{
			"temperature": 0.1,
			"num_predict": 512,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama returned %d", resp.StatusCode)
	}

	var genResp generateResponse
	if err := json.NewDecoder(resp.Body).Decode(&genResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	classification, err := parseClassification(genResp.Response)
	if err != nil {
		return nil, fmt.Errorf("parse classification (raw: %.200s): %w", genResp.Response, err)
	}

	return classification, nil
}

// Ping checks that Ollama is reachable and the model is available
func (c *Client) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/tags", nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("ollama unreachable at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama /api/tags returned %d", resp.StatusCode)
	}

	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode tags: %w", err)
	}

	for _, m := range result.Models {
		if strings.HasPrefix(m.Name, c.model) {
			return nil
		}
	}

	return fmt.Errorf("model %q not found in Ollama — run: ollama pull %s", c.model, c.model)
}

func buildPrompt(email models.Email) string {
	body := email.Body
	if len(body) > maxBodyChars {
		body = body[:maxBodyChars] + "\n[truncated]"
	}

	return fmt.Sprintf(
		"Account: %s\nFrom: %s\nSubject: %s\n\n%s",
		email.Account,
		email.Sender,
		email.Subject,
		body,
	)
}

func parseClassification(raw string) (*models.Classification, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") {
		raw = strings.TrimPrefix(raw, "```json")
		raw = strings.TrimPrefix(raw, "```")
		raw = strings.TrimSuffix(raw, "```")
		raw = strings.TrimSpace(raw)
	}

	var c models.Classification
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return nil, err
	}

	if c.Action == "" {
		return nil, fmt.Errorf("missing action field")
	}

	return &c, nil
}
