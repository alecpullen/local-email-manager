package heuristics

import (
	"regexp"
	"strings"

	"github.com/alecpullen/local-email-manager/internal/models"
)

type subscriptionRule struct {
	pattern *regexp.Regexp
	subType string
}

var (
	subscriptionRules = []subscriptionRule{
		{
			pattern: regexp.MustCompile(`(?i)(payment|charge|card)\s+(failed|declined|unsuccessful|couldn.t\s+be\s+processed)`),
			subType: "PAYMENT_FAILED",
		},
		{
			pattern: regexp.MustCompile(`(?i)(billing\s+issue|billing\s+problem|update\s+(your\s+)?payment)`),
			subType: "PAYMENT_FAILED",
		},
		{
			pattern: regexp.MustCompile(`(?i)(we\s+)?(couldn.t|could\s+not|unable\s+to)\s+(process|charge|collect)\s+(your\s+)?payment`),
			subType: "PAYMENT_FAILED",
		},
		{
			pattern: regexp.MustCompile(`(?i)(free\s+)?trial\s+(ends|expires|expiring|is\s+ending|period\s+ends)`),
			subType: "TRIAL_EXPIRING",
		},
		{
			pattern: regexp.MustCompile(`(?i)(convert|upgrade)\s+(to\s+)?(paid|pro|premium)`),
			subType: "TRIAL_EXPIRING",
		},
		{
			pattern: regexp.MustCompile(`(?i)(your\s+)?(subscription|plan|membership)\s+(renews|renewal|will\s+be\s+charged|auto.renew)`),
			subType: "RENEWAL_UPCOMING",
		},
		{
			pattern: regexp.MustCompile(`(?i)(upcoming|scheduled)\s+(charge|payment|renewal)`),
			subType: "RENEWAL_UPCOMING",
		},
		{
			pattern: regexp.MustCompile(`(?i)you.ll\s+be\s+(charged|billed)\s+\$`),
			subType: "RENEWAL_UPCOMING",
		},
		{
			pattern: regexp.MustCompile(`(?i)(price|pricing|rate)\s+(increase|change|update|adjustment)`),
			subType: "PRICE_INCREASE",
		},
		{
			pattern: regexp.MustCompile(`(?i)new\s+(pricing|price|subscription\s+cost)`),
			subType: "PRICE_INCREASE",
		},
		{
			pattern: regexp.MustCompile(`(?i)(subscription|plan|membership)\s+(cancelled|canceled|terminated|ended)`),
			subType: "CANCELLATION_CONFIRMED",
		},
		{
			pattern: regexp.MustCompile(`(?i)(your\s+)?(account|access)\s+(has\s+been\s+)?(cancelled|canceled|closed|deactivated)`),
			subType: "CANCELLATION_CONFIRMED",
		},
	}

	// Extract dollar amount from email text
	amountPattern = regexp.MustCompile(`\$(\d+(?:\.\d{2})?)`)

	// Extract due/renewal date phrases
	dueDatePattern = regexp.MustCompile(`(?i)(on|by|before|renews?)\s+([A-Z][a-z]+\s+\d{1,2}(?:,\s+\d{4})?|\d{1,2}/\d{1,2}(?:/\d{2,4})?)`)
)

// detectSubscription checks for subscription/payment-related patterns
func detectSubscription(email models.Email, knownServices map[string]string) PreFilterResult {
	_, isKnownService := knownServices[email.SenderDomain]

	text := email.Subject + " " + email.Body

	for _, rule := range subscriptionRules {
		if rule.pattern.MatchString(text) {
			reason := "Subscription pattern: " + rule.subType
			if !isKnownService {
				reason += " (unrecognized service)"
			}

			return PreFilterResult{
				Action:     "SUBSCRIPTION",
				Confidence: confidence(isKnownService),
				SubType:    rule.subType,
				Amount:     extractAmount(text),
				Reason:     reason,
			}
		}
	}

	return PreFilterResult{}
}

func extractAmount(text string) string {
	if m := amountPattern.FindStringSubmatch(text); len(m) > 1 {
		return "$" + m[1]
	}
	return ""
}

func confidence(knownService bool) float64 {
	if knownService {
		return 0.9
	}
	return 0.7
}

// ExtractDueDate pulls a date phrase from email text (exported for classifier use)
func ExtractDueDate(text string) string {
	if m := dueDatePattern.FindStringSubmatch(text); len(m) > 2 {
		return strings.TrimSpace(m[2])
	}
	return ""
}
