package heuristics

import (
	"regexp"
	"strings"

	"github.com/alecpullen/local-email-manager/internal/models"
)

var (
	// Trigger phrases that indicate a code is present
	codeTriggerPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(verification|security|authentication|sign.?in|one.?time|2fa|mfa|otp)\s*(code|password|passcode)`),
		regexp.MustCompile(`(?i)(your|enter|use)\s*(this\s*)?(code|otp|pin)\s*[:,]?\s*\d`),
		regexp.MustCompile(`(?i)device\s*verification`),
		regexp.MustCompile(`(?i)confirm\s*(your\s*)?(identity|sign.?in|login)`),
	}

	// Extract the actual code value — ordered most-specific first
	codeExtractPatterns = []*regexp.Regexp{
		// "code: 123456" or "code is 123456"
		regexp.MustCompile(`(?i)(?:code|otp|pin)\s*(?:is|:|=)\s*([A-Z0-9]{4,8})`),
		// Prominent standalone 6-digit block (most common 2FA format)
		regexp.MustCompile(`\b(\d{6})\b`),
		// 4-digit codes
		regexp.MustCompile(`\b(\d{4})\b`),
		// 8-digit codes
		regexp.MustCompile(`\b(\d{8})\b`),
		// Alphanumeric codes explicitly labeled
		regexp.MustCompile(`(?i)(?:code|otp)\s*[:,]?\s*([A-Z0-9]{6,10})`),
	}

	// Service name hints from sender domain or body keywords
	serviceHints = map[string]string{
		"github.com":        "GitHub",
		"github":            "GitHub",
		"google.com":        "Google",
		"google":            "Google",
		"apple.com":         "Apple",
		"apple":             "Apple",
		"microsoft.com":     "Microsoft",
		"microsoft":         "Microsoft",
		"amazon.com":        "Amazon",
		"aws":               "AWS",
		"facebook.com":      "Facebook",
		"instagram.com":     "Instagram",
		"twitter.com":       "Twitter",
		"x.com":             "X",
		"linkedin.com":      "LinkedIn",
		"dropbox.com":       "Dropbox",
		"slack.com":         "Slack",
		"stripe.com":        "Stripe",
		"paypal.com":        "PayPal",
		"chase.com":         "Chase",
		"bankofamerica.com": "Bank of America",
		"wellsfargo.com":    "Wells Fargo",
		"coinbase.com":      "Coinbase",
		"notion.so":         "Notion",
		"vercel.com":        "Vercel",
		"cloudflare.com":    "Cloudflare",
		"discord.com":       "Discord",
		"twilio.com":        "Twilio",
		"authy.com":         "Authy",
	}
)

// extractCode attempts fast-path code extraction without LLM
func extractCode(email models.Email) PreFilterResult {
	text := email.Subject + " " + email.Body
	textLower := strings.ToLower(text)

	isCodeEmail := false
	for _, pattern := range codeTriggerPatterns {
		if pattern.MatchString(textLower) {
			isCodeEmail = true
			break
		}
	}

	if !isCodeEmail {
		return PreFilterResult{}
	}

	code := ""
	for _, pattern := range codeExtractPatterns {
		if m := pattern.FindStringSubmatch(text); len(m) > 1 {
			code = m[1]
			break
		}
	}

	if code == "" {
		code = "CHECK_EMAIL"
	}

	return PreFilterResult{
		Action:     "CODE",
		Confidence: 0.9,
		Code:       code,
		CodeSource: inferService(email.SenderDomain, textLower),
		Reason:     "Verification code detected",
	}
}

// inferService guesses the service name from sender domain or body keywords
func inferService(domain, bodyLower string) string {
	domainLower := strings.ToLower(domain)

	for key, name := range serviceHints {
		if strings.Contains(domainLower, key) {
			return name
		}
	}

	for key, name := range serviceHints {
		if strings.Contains(bodyLower, key) {
			return name
		}
	}

	parts := strings.Split(domain, ".")
	if len(parts) >= 2 {
		base := parts[len(parts)-2]
		if len(base) > 2 {
			return strings.Title(base)
		}
	}

	return "Unknown"
}
