package heuristics

import (
	"regexp"
	"strings"

	"github.com/alecpullen/local-email-manager/internal/models"
)

type securityRule struct {
	pattern      *regexp.Regexp
	securityType string
}

var securityRules = []securityRule{
	{
		pattern:      regexp.MustCompile(`(?i)(your\s+)?password\s+(was|has been|is)\s+(changed|updated|reset)`),
		securityType: "PASSWORD_CHANGED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)password\s+(change|reset)\s+(confirmed|successful)`),
		securityType: "PASSWORD_CHANGED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)(new|unrecognized|unknown)\s+(device|browser|location)\s+(signed in|logged in|detected)`),
		securityType: "NEW_DEVICE",
	},
	{
		pattern:      regexp.MustCompile(`(?i)sign.?in\s+(from|on)\s+(a\s+)?(new|unrecognized)`),
		securityType: "NEW_DEVICE",
	},
	{
		pattern:      regexp.MustCompile(`(?i)(new\s+)?login\s+(detected|from\s+new|on\s+new)`),
		securityType: "NEW_DEVICE",
	},
	{
		pattern:      regexp.MustCompile(`(?i)(account\s+)?recovery\s+(initiated|requested|started)`),
		securityType: "RECOVERY_INITIATED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)password\s+reset\s+(requested|initiated)`),
		securityType: "RECOVERY_INITIATED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)recovery\s+(email|phone)\s+(added|changed|updated)`),
		securityType: "RECOVERY_INITIATED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)(suspicious|unusual|unrecognized)\s+(activity|sign.?in|access|login)\s+(detected|attempted|blocked)`),
		securityType: "SUSPICIOUS_ACTIVITY",
	},
	{
		pattern:      regexp.MustCompile(`(?i)we\s+(noticed|detected)\s+(unusual|suspicious)`),
		securityType: "SUSPICIOUS_ACTIVITY",
	},
	{
		pattern:      regexp.MustCompile(`(?i)(account\s+)?(temporarily\s+)?(locked|suspended|blocked|disabled)`),
		securityType: "ACCOUNT_LOCKED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)sign.?in\s+(was\s+)?blocked`),
		securityType: "ACCOUNT_LOCKED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)(api\s+key|access\s+token|secret\s+key|personal\s+access\s+token)\s+(created|generated|changed|rotated|revoked)`),
		securityType: "API_KEY_CHANGED",
	},
	{
		pattern:      regexp.MustCompile(`(?i)new\s+(api\s+key|ssh\s+key|deploy\s+key)\s+added`),
		securityType: "API_KEY_CHANGED",
	},
}

// detectSecurityEvent checks for security-related email patterns
func detectSecurityEvent(email models.Email, knownServices map[string]string) PreFilterResult {
	// Only flag as security event if sender is a known service.
	// Unknown domains with security language go to LLM for BREACH_ALERT evaluation.
	if _, ok := knownServices[email.SenderDomain]; !ok {
		return PreFilterResult{}
	}

	text := email.Subject + " " + email.Body

	for _, rule := range securityRules {
		if rule.pattern.MatchString(text) {
			return PreFilterResult{
				Action:       "SECURITY_EVENT",
				Confidence:   0.85,
				SecurityType: rule.securityType,
				Reason:       "Security event detected: " + rule.securityType,
			}
		}
	}

	// Also catch generic security subject lines from known senders
	subjectLower := strings.ToLower(email.Subject)
	if strings.Contains(subjectLower, "security alert") ||
		strings.Contains(subjectLower, "important security") ||
		strings.Contains(subjectLower, "action required") {
		return PreFilterResult{
			Action:       "SECURITY_EVENT",
			Confidence:   0.7,
			SecurityType: "SUSPICIOUS_ACTIVITY",
			Reason:       "Security subject from known service",
		}
	}

	return PreFilterResult{}
}
