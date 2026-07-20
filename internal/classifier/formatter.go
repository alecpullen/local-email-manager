package classifier

import (
	"strings"

	"github.com/alecpullen/local-email-manager/internal/models"
)

// Formatter renders a Classification as a Signal message.
type Formatter struct{}

// NewFormatter creates a formatter.
func NewFormatter() *Formatter { return &Formatter{} }

// Format returns a Signal message string for the classification.
// Returns an empty string for IGNORE actions.
func (f *Formatter) Format(c models.Classification) string {
	var msg string
	switch c.Action {
	case "CODE":
		msg = formatCode(c)
	case "SECURITY_EVENT":
		msg = formatSecurityEvent(c)
	case "BREACH_ALERT":
		msg = formatBreachAlert(c)
	case "SUBSCRIPTION":
		msg = formatSubscription(c)
	case "SUMMARY":
		msg = formatSummary(c)
	case "IGNORE":
		return ""
	default:
		return ""
	}
	return trimBlankLines(msg)
}

// trimBlankLines removes leading, trailing, and consecutive blank lines
// from a string. A blank line is one that contains only whitespace.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	var result []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			result = append(result, line)
		}
	}
	return strings.Join(result, "\n")
}

// formatCode formats a CODE classification.
func formatCode(c models.Classification) string {
	var b strings.Builder
	b.WriteString("🔐 ")
	b.WriteString(c.Account)
	b.WriteString("\n*")
	b.WriteString(c.CodeSource)
	if c.Code == "CHECK_EMAIL" {
		b.WriteString(" 2FA code*\nCheck email manually — code not extractable.")
	} else {
		b.WriteString(" verification code*\n```")
		b.WriteString(c.Code)
		b.WriteString("```")
	}
	return b.String()
}

// formatSecurityEvent formats a SECURITY_EVENT classification.
func formatSecurityEvent(c models.Classification) string {
	emoji := securityEmoji(c.SecurityType)
	var b strings.Builder
	b.WriteString(emoji)
	b.WriteString(" ")
	b.WriteString(c.Account)
	b.WriteString(" — ")
	b.WriteString(c.SecurityType)
	b.WriteString("\n")
	b.WriteString(c.Summary)
	b.WriteString("\n_Verify via official app if you didn't do this._")
	return b.String()
}

// formatBreachAlert formats a BREACH_ALERT classification.
func formatBreachAlert(c models.Classification) string {
	var b strings.Builder
	b.WriteString("🚨 ")
	b.WriteString(c.Account)
	b.WriteString(" — SUSPICIOUS EMAIL\n")
	b.WriteString(c.Reason)
	b.WriteString("\n*DO NOT CLICK LINKS.* Verify via official app or type URL manually.")
	return b.String()
}

// formatSubscription formats a SUBSCRIPTION classification.
func formatSubscription(c models.Classification) string {
	emoji := subscriptionEmoji(c.SubType)
	var b strings.Builder
	b.WriteString(emoji)
	b.WriteString(" ")
	b.WriteString(c.Account)
	b.WriteString(" — ")
	b.WriteString(c.SubType)
	b.WriteString("\n")
	b.WriteString(c.Summary)
	if c.Amount != "" || c.DueDate != "" {
		b.WriteString("\n")
		b.WriteString(c.Amount)
		if c.Amount != "" && c.DueDate != "" {
			b.WriteString(" | ")
		}
		b.WriteString(c.DueDate)
	}
	return b.String()
}

// formatSummary formats a SUMMARY classification.
func formatSummary(c models.Classification) string {
	emoji := summaryEmoji(c.Urgency)
	var b strings.Builder
	b.WriteString(emoji)
	b.WriteString(" ")
	b.WriteString(c.Account)
	b.WriteString("\n*")
	b.WriteString(c.Sender)
	b.WriteString(" — ")
	b.WriteString(c.Subject)
	b.WriteString("*\n")
	b.WriteString(c.Summary)
	return b.String()
}

// securityEmoji returns the emoji for a security event type.
func securityEmoji(secType string) string {
	switch secType {
	case "PASSWORD_CHANGED":
		return "🔑"
	case "NEW_DEVICE":
		return "📱"
	case "RECOVERY_INITIATED":
		return "🚨"
	case "SUSPICIOUS_ACTIVITY":
		return "⚠️"
	case "ACCOUNT_LOCKED":
		return "🔒"
	case "API_KEY_CHANGED":
		return "🔧"
	default:
		return "⚠️"
	}
}

// subscriptionEmoji returns the emoji for a subscription sub-type.
func subscriptionEmoji(subType string) string {
	switch subType {
	case "PAYMENT_FAILED":
		return "💳"
	case "TRIAL_EXPIRING":
		return "⏳"
	case "RENEWAL_UPCOMING":
		return "📅"
	case "PRICE_INCREASE":
		return "📈"
	case "CANCELLATION_CONFIRMED":
		return "✅"
	default:
		return "📅"
	}
}

// summaryEmoji returns the emoji for a summary urgency level.
func summaryEmoji(urgency string) string {
	switch urgency {
	case "CRITICAL":
		return "🔴"
	case "HIGH":
		return "🟠"
	case "MEDIUM":
		return "🟡"
	case "LOW":
		return "⚪"
	default:
		return "⚪"
	}
}
