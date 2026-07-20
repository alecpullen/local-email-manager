package heuristics

import (
	"regexp"
	"strings"

	"github.com/alecpullen/local-email-manager/internal/models"
)

// PreFilterResult tells what to do with an email prior to LLM analysis
type PreFilterResult struct {
	Action       string // "IGNORE", "CODE", "SECURITY_EVENT", "BREACH_ALERT", "SUBSCRIPTION", "LLM"
	Confidence   float64
	Code         string
	CodeSource   string
	SecurityType string // PASSWORD_CHANGED, NEW_DEVICE, etc.
	SubType      string // PAYMENT_FAILED, TRIAL_EXPIRING, etc.
	Amount       string
	Reason       string
}

var (
	// newsletters or bulk mail
	newsletterHeaders = []string{
		"list-id", "x-campaign", "x-mailchimp", "x-mailer: mailchimp", "precedence: bulk", "precedence: list",
	}

	// auto ignore patterns
	autoIgnoreSubjects = []*regexp.Regexp{
		regexp.MustCompile(`(?i)unsubscribe`),
		regexp.MustCompile(`(?i)your .* is ready`),
		regexp.MustCompile(`(?i)order confirmed|shipment shipped|package delivered`),
		regexp.MustCompile(`(?i)welcome to|thanks for signing up`),
		regexp.MustCompile(`(?i)survey|feedback request|rate your`),
		regexp.MustCompile(`(?i)newsletter|digest|weekly roundup|daily update`),
	}

	// sender domains that are always low-signal
	autoIgnoreDomains = []string{
		"notify.github.com", "notifications.google.com", "bounce.linkedin.com",
		"marketing.", "promo.", "news.", "noreply-ads.", "email.medium.com",
	}

	// social media domains — safe to ignore unless it's a security email
	socialDomains = []string{
		"facebookmail.com", "linkedin.com", "twitter.com", "x.com", "instagram.com", "pinterest.com",
		"tiktok.com", "snapchat.com", "reddit.com", "twitch.tv",
	}

	// security-related subject keywords that override social/ignore checks
	securitySubjectKeywords = []string{"security", "login", "suspicious", "unauthorized", "verify", "2fa", "code"}
)

// PreFilter analyses an email and decides if it goes to LLM
func PreFilter(email models.Email, blacklist map[string]bool, knownServices map[string]string) PreFilterResult {
	if blacklist[email.SenderDomain] {
		return PreFilterResult{
			Action:     "BREACH_ALERT",
			Confidence: 1.0,
			Reason:     "Sender domain on blacklist: " + email.SenderDomain,
		}
	}

	if codeResult := extractCode(email); codeResult.Action == "CODE" {
		return codeResult
	}

	if securityResult := detectSecurityEvent(email, knownServices); securityResult.Action == "SECURITY_EVENT" {
		return securityResult
	}

	if subResult := detectSubscription(email, knownServices); subResult.Action == "SUBSCRIPTION" {
		return subResult
	}

	if ignoreResult := shouldIgnore(email); ignoreResult.Action == "IGNORE" {
		return ignoreResult
	}

	return PreFilterResult{
		Action:     "LLM",
		Confidence: 0.0,
		Reason:     "No heuristic match, needs LLM analysis",
	}
}

// shouldIgnore checks if email is obvious bulk/automated
func shouldIgnore(email models.Email) PreFilterResult {
	for key, val := range email.Headers {
		keyLower := strings.ToLower(key)
		valLower := strings.ToLower(val)
		for _, indicator := range newsletterHeaders {
			if strings.Contains(keyLower+" "+valLower, indicator) {
				return PreFilterResult{
					Action:     "IGNORE",
					Confidence: 0.95,
					Reason:     "Bulk mail header: " + key,
				}
			}
		}
	}

	subjectLower := strings.ToLower(email.Subject)
	for _, rx := range autoIgnoreSubjects {
		if rx.MatchString(subjectLower) {
			return PreFilterResult{
				Action:     "IGNORE",
				Confidence: 0.9,
				Reason:     "Auto-ignore subject pattern",
			}
		}
	}

	domainLower := strings.ToLower(email.SenderDomain)
	for _, ignoreDomain := range autoIgnoreDomains {
		if strings.Contains(domainLower, ignoreDomain) {
			return PreFilterResult{
				Action:     "IGNORE",
				Confidence: 0.9,
				Reason:     "Auto-ignore sender pattern: " + ignoreDomain,
			}
		}
	}

	for _, social := range socialDomains {
		if strings.Contains(domainLower, social) {
			if !hasSecurityKeyword(subjectLower) {
				return PreFilterResult{
					Action:     "IGNORE",
					Confidence: 0.85,
					Reason:     "Social media notification: " + social,
				}
			}
		}
	}

	return PreFilterResult{}
}

func hasSecurityKeyword(subject string) bool {
	for _, kw := range securitySubjectKeywords {
		if strings.Contains(subject, kw) {
			return true
		}
	}
	return false
}
