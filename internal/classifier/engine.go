package classifier

import (
	"context"
	"fmt"

	"github.com/alecpullen/local-email-manager/internal/heuristics"
	"github.com/alecpullen/local-email-manager/internal/models"
	"github.com/alecpullen/local-email-manager/internal/ollama"
)

// Engine routes emails through heuristics or the LLM and builds a Classification.
type Engine struct {
	ollama        *ollama.Client
	knownServices map[string]string
	blacklist     map[string]string // domain -> reason
}

// NewEngine creates a classifier engine.
func NewEngine(ollama *ollama.Client, knownServices, blacklist map[string]string) *Engine {
	return &Engine{ollama: ollama, knownServices: knownServices, blacklist: blacklist}
}

// Classify returns an action decision for an email.
// It runs heuristics first and only falls back to the LLM when heuristics
// cannot determine the action.
func (e *Engine) Classify(ctx context.Context, email models.Email) (*models.Classification, error) {
	pre := heuristics.PreFilter(email, domainSet(e.blacklist), e.knownServices)

	if pre.Action != "LLM" {
		return heuristicToClassification(email, pre), nil
	}

	// LLM fallback path
	if e.ollama == nil {
		return llmFallback(email), nil
	}
	// Truncate body to 4000 characters before passing to LLM
	if len(email.Body) > 4000 {
		email.Body = email.Body[:4000]
	}
	llmResult, err := e.ollama.Classify(ctx, email)
	if err != nil {
		return llmFallback(email), nil
	}

	// Fill in account/sender/subject from email if LLM didn't set them
	if llmResult.Account == "" {
		llmResult.Account = email.Account
	}
	if llmResult.Sender == "" {
		llmResult.Sender = email.Sender
	}
	if llmResult.Subject == "" {
		llmResult.Subject = email.Subject
	}

	return llmResult, nil
}

// heuristicToClassification converts a PreFilterResult to a Classification.
func heuristicToClassification(email models.Email, pre heuristics.PreFilterResult) *models.Classification {
	c := &models.Classification{
		Action:       pre.Action,
		Account:      email.Account,
		Sender:       email.Sender,
		Subject:      email.Subject,
		Code:         pre.Code,
		CodeSource:   pre.CodeSource,
		SecurityType: pre.SecurityType,
		SubType:      pre.SubType,
		Amount:       pre.Amount,
		Reason:       pre.Reason,
		Urgency:      urgencyFromAction(pre),
	}

	// For CODE without a regex match, set Code: "CHECK_EMAIL"
	if pre.Action == "CODE" && pre.Code == "" {
		c.Code = "CHECK_EMAIL"
		if pre.CodeSource == "" {
			c.CodeSource = "Unknown"
		}
	}

	c.Summary = buildSummary(c)
	return c
}

// llmFallback returns a safe classification when the LLM is unavailable.
func llmFallback(email models.Email) *models.Classification {
	return &models.Classification{
		Action:  "SUMMARY",
		Account: email.Account,
		Sender:  email.Sender,
		Subject: email.Subject,
		Reason:  "LLM unavailable; summarizing to avoid miss",
		Urgency: "MEDIUM",
		Summary: "New email from " + email.Sender + ": " + email.Subject,
	}
}

// buildSummary creates a human-readable summary based on the classification.
func buildSummary(c *models.Classification) string {
	switch c.Action {
	case "CODE":
		if c.CodeSource != "" && c.CodeSource != "Unknown" {
			return fmt.Sprintf("Verification code from %s", c.CodeSource)
		}
		return "Verification code received"
	case "SECURITY_EVENT":
		return fmt.Sprintf("Security event: %s from %s", c.SecurityType, c.Sender)
	case "BREACH_ALERT":
		return fmt.Sprintf("BREACH ALERT: Suspicious email from %s", c.Sender)
	case "SUBSCRIPTION":
		if c.SubType == "PAYMENT_FAILED" {
			return fmt.Sprintf("Payment failed for %s", c.Sender)
		}
		return fmt.Sprintf("Subscription notice from %s", c.Sender)
	case "IGNORE":
		return "Low-priority email, ignored"
	case "SUMMARY":
		return fmt.Sprintf("New email from %s: %s", c.Sender, c.Subject)
	default:
		return fmt.Sprintf("New email from %s: %s", c.Sender, c.Subject)
	}
}

// domainSet converts a map[string]string to a set (map[string]bool) for
// the heuristics blacklist parameter.
func domainSet(m map[string]string) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

// urgencyFromAction maps a heuristic action and its details to an urgency level.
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
