package classifier

import (
	"context"
	"testing"
	"time"

	"github.com/alecpullen/local-email-manager/internal/heuristics"
	"github.com/alecpullen/local-email-manager/internal/models"
)

// testEmail is a helper to create an Email with sensible defaults.
func testEmail(overrides ...func(*models.Email)) models.Email {
	e := models.Email{
		ID:           "test-msg-id",
		Account:      "me@gmail.com",
		ThreadID:     "test-thread",
		Sender:       "GitHub <noreply@github.com>",
		SenderDomain: "github.com",
		Subject:      "Test Subject",
		Body:         "This is a test email body.",
		ReceivedAt:   time.Now(),
		Headers:      map[string]string{},
	}
	for _, o := range overrides {
		o(&e)
	}
	return e
}

func withSender(domain, sender string) func(*models.Email) {
	return func(e *models.Email) {
		e.SenderDomain = domain
		e.Sender = sender
	}
}

func withSubject(subject string) func(*models.Email) {
	return func(e *models.Email) {
		e.Subject = subject
	}
}

func withBody(body string) func(*models.Email) {
	return func(e *models.Email) {
		e.Body = body
	}
}

func withHeader(key, val string) func(*models.Email) {
	return func(e *models.Email) {
		e.Headers[key] = val
	}
}

func TestClassify_BlacklistedDomain(t *testing.T) {
	engine := NewEngine(nil, nil, nil, map[string]string{
		"phishing-site.com": "Known phishing domain",
	})

	email := testEmail(withSender("phishing-site.com", "Scammer <scam@phishing-site.com>"))
	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "BREACH_ALERT" {
		t.Errorf("expected BREACH_ALERT, got %s", result.Action)
	}
	if result.Urgency != "CRITICAL" {
		t.Errorf("expected CRITICAL urgency, got %s", result.Urgency)
	}
	if result.Account != "me@gmail.com" {
		t.Errorf("expected account me@gmail.com, got %s", result.Account)
	}
	if result.Sender != email.Sender {
		t.Errorf("expected sender %s, got %s", email.Sender, result.Sender)
	}
	if result.Subject != email.Subject {
		t.Errorf("expected subject %s, got %s", email.Subject, result.Subject)
	}
}

func TestClassify_CodeEmail(t *testing.T) {
	engine := NewEngine(nil, nil, map[string]string{
		"github.com": "GitHub",
	}, nil)

	email := testEmail(
		withSubject("Your GitHub verification code"),
		withBody("Your verification code is: 482916\nThis code expires in 10 minutes."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "CODE" {
		t.Errorf("expected CODE, got %s", result.Action)
	}
	if result.Code != "482916" {
		t.Errorf("expected code 482916, got %s", result.Code)
	}
	if result.CodeSource != "GitHub" {
		t.Errorf("expected code source GitHub, got %s", result.CodeSource)
	}
	if result.Urgency != "CRITICAL" {
		t.Errorf("expected CRITICAL urgency, got %s", result.Urgency)
	}
}

func TestClassify_CodeEmailWithoutRegexMatch(t *testing.T) {
	// Email that triggers CODE detection but has no extractable code
	engine := NewEngine(nil, nil, nil, nil)

	email := testEmail(
		withSender("unknown-service.com", "Service <noreply@unknown-service.com>"),
		withSubject("Your verification code"),
		withBody("Open the authenticator app to see your code."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "CODE" {
		t.Errorf("expected CODE, got %s", result.Action)
	}
	if result.Code != "CHECK_EMAIL" {
		t.Errorf("expected CHECK_EMAIL, got %s", result.Code)
	}
}

func TestClassify_SecurityEvent(t *testing.T) {
	engine := NewEngine(nil, nil, map[string]string{
		"google.com": "Google",
	}, nil)

	email := testEmail(
		withSender("google.com", "Google <security@google.com>"),
		withSubject("Security Alert"),
		withBody("Your password was changed successfully. If you did not make this change, please contact support immediately."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "SECURITY_EVENT" {
		t.Errorf("expected SECURITY_EVENT, got %s", result.Action)
	}
	if result.SecurityType != "PASSWORD_CHANGED" {
		t.Errorf("expected PASSWORD_CHANGED, got %s", result.SecurityType)
	}
	if result.Urgency != "HIGH" {
		t.Errorf("expected HIGH urgency for PASSWORD_CHANGED, got %s", result.Urgency)
	}
}

func TestClassify_SecurityEventNewDevice(t *testing.T) {
	engine := NewEngine(nil, nil, map[string]string{
		"google.com": "Google",
	}, nil)

	email := testEmail(
		withSender("google.com", "Google <security@google.com>"),
		withSubject("New sign-in detected"),
		withBody("A new device signed in to your Google Account from Chrome on macOS."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "SECURITY_EVENT" {
		t.Errorf("expected SECURITY_EVENT, got %s", result.Action)
	}
	if result.SecurityType != "NEW_DEVICE" {
		t.Errorf("expected NEW_DEVICE, got %s", result.SecurityType)
	}
	if result.Urgency != "MEDIUM" {
		t.Errorf("expected MEDIUM urgency for NEW_DEVICE, got %s", result.Urgency)
	}
}

func TestClassify_SubscriptionPaymentFailed(t *testing.T) {
	engine := NewEngine(nil, nil, map[string]string{
		"stripe.com": "Stripe",
	}, nil)

	email := testEmail(
		withSender("stripe.com", "Stripe <billing@stripe.com>"),
		withSubject("Payment failed"),
		withBody("Your payment of $29.99 was declined. Please update your payment method."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "SUBSCRIPTION" {
		t.Errorf("expected SUBSCRIPTION, got %s", result.Action)
	}
	if result.SubType != "PAYMENT_FAILED" {
		t.Errorf("expected PAYMENT_FAILED, got %s", result.SubType)
	}
	if result.Urgency != "HIGH" {
		t.Errorf("expected HIGH urgency for PAYMENT_FAILED, got %s", result.Urgency)
	}
	if result.Amount != "$29.99" {
		t.Errorf("expected $29.99, got %s", result.Amount)
	}
}

func TestClassify_SubscriptionRenewal(t *testing.T) {
	engine := NewEngine(nil, nil, map[string]string{
		"netflix.com": "Netflix",
	}, nil)

	email := testEmail(
		withSender("netflix.com", "Netflix <info@netflix.com>"),
		withSubject("Your Netflix subscription renews soon"),
		withBody("Your Netflix subscription will renew on March 15, 2026 for $15.99."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "SUBSCRIPTION" {
		t.Errorf("expected SUBSCRIPTION, got %s", result.Action)
	}
	if result.SubType != "RENEWAL_UPCOMING" {
		t.Errorf("expected RENEWAL_UPCOMING, got %s", result.SubType)
	}
	if result.Urgency != "MEDIUM" {
		t.Errorf("expected MEDIUM urgency for RENEWAL_UPCOMING, got %s", result.Urgency)
	}
}

func TestClassify_IgnoreNewsletter(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil)

	email := testEmail(
		withSender("mailchimp.com", "Newsletter <newsletter@mail.chimp.com>"),
		withSubject("Weekly Roundup: Top stories this week"),
		withBody("Here are this week's top stories..."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "IGNORE" {
		t.Errorf("expected IGNORE, got %s", result.Action)
	}
	if result.Urgency != "LOW" {
		t.Errorf("expected LOW urgency for IGNORE, got %s", result.Urgency)
	}
}

func TestClassify_IgnoreSocialMedia(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil)

	email := testEmail(
		withSender("facebookmail.com", "Facebook <notification@facebookmail.com>"),
		withSubject("Someone liked your photo"),
		withBody("You have a new notification on Facebook."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "IGNORE" {
		t.Errorf("expected IGNORE, got %s", result.Action)
	}
}

func TestClassify_LLMFallback(t *testing.T) {
	// When heuristics return LLM and Ollama is unreachable, the engine
	// should return a safe fallback classification.
	engine := NewEngine(nil, nil, nil, nil)

	// This email won't match any heuristic, so it will go to LLM.
	// Since we have no Ollama server running, it will fall back.
	email := testEmail(
		withSender("some-company.com", "Some Company <hello@some-company.com>"),
		withSubject("Important update about your account"),
		withBody("We wanted to let you know about some changes to our terms of service."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "SUMMARY" {
		t.Errorf("expected SUMMARY fallback, got %s", result.Action)
	}
	if result.Urgency != "MEDIUM" {
		t.Errorf("expected MEDIUM urgency for fallback, got %s", result.Urgency)
	}
	if result.Reason != "LLM unavailable; summarizing to avoid miss" {
		t.Errorf("expected LLM unavailable reason, got %s", result.Reason)
	}
	if result.Account != email.Account {
		t.Errorf("expected account %s, got %s", email.Account, result.Account)
	}
	if result.Sender != email.Sender {
		t.Errorf("expected sender %s, got %s", email.Sender, result.Sender)
	}
	if result.Subject != email.Subject {
		t.Errorf("expected subject %s, got %s", email.Subject, result.Subject)
	}
}

func TestClassify_UnknownEmailGoesToLLM(t *testing.T) {
	// An email that doesn't match any heuristic should have pre.Action == "LLM"
	// and thus attempt the LLM call. Without Ollama, it falls back.
	engine := NewEngine(nil, nil, nil, nil)

	email := testEmail(
		withSender("example.com", "Example Corp <noreply@example.com>"),
		withSubject("Quarterly report available"),
		withBody("Your Q2 2026 report is now available for review."),
	)

	result, err := engine.Classify(context.Background(), email)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Action != "SUMMARY" {
		t.Errorf("expected SUMMARY fallback, got %s", result.Action)
	}
}

func TestDomainSet(t *testing.T) {
	input := map[string]string{
		"a.com": "reason a",
		"b.com": "reason b",
	}
	output := domainSet(input)

	if len(output) != 2 {
		t.Errorf("expected 2 entries, got %d", len(output))
	}
	if !output["a.com"] {
		t.Errorf("expected a.com to be in set")
	}
	if !output["b.com"] {
		t.Errorf("expected b.com to be in set")
	}
	if output["c.com"] {
		t.Errorf("did not expect c.com to be in set")
	}
}

func TestUrgencyFromAction(t *testing.T) {
	tests := []struct {
		name     string
		action   string
		secType  string
		subType  string
		expected string
	}{
		{"breach alert", "BREACH_ALERT", "", "", "CRITICAL"},
		{"code", "CODE", "", "", "CRITICAL"},
		{"password changed", "SECURITY_EVENT", "PASSWORD_CHANGED", "", "HIGH"},
		{"recovery initiated", "SECURITY_EVENT", "RECOVERY_INITIATED", "", "HIGH"},
		{"new device", "SECURITY_EVENT", "NEW_DEVICE", "", "MEDIUM"},
		{"suspicious activity", "SECURITY_EVENT", "SUSPICIOUS_ACTIVITY", "", "MEDIUM"},
		{"payment failed", "SUBSCRIPTION", "", "PAYMENT_FAILED", "HIGH"},
		{"trial expiring", "SUBSCRIPTION", "", "TRIAL_EXPIRING", "MEDIUM"},
		{"renewal upcoming", "SUBSCRIPTION", "", "RENEWAL_UPCOMING", "MEDIUM"},
		{"summary", "SUMMARY", "", "", "MEDIUM"},
		{"default", "UNKNOWN", "", "", "LOW"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pre := heuristics.PreFilterResult{
				Action:       tt.action,
				SecurityType: tt.secType,
				SubType:      tt.subType,
			}
			got := urgencyFromAction(pre)
			if got != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, got)
			}
		})
	}
}

func TestBuildSummary(t *testing.T) {
	tests := []struct {
		name   string
		class  *models.Classification
		expect string
	}{
		{
			name: "code with source",
			class: &models.Classification{
				Action:     "CODE",
				CodeSource: "GitHub",
			},
			expect: "Verification code from GitHub",
		},
		{
			name: "code without source",
			class: &models.Classification{
				Action: "CODE",
			},
			expect: "Verification code received",
		},
		{
			name: "security event",
			class: &models.Classification{
				Action:       "SECURITY_EVENT",
				SecurityType: "PASSWORD_CHANGED",
				Sender:       "Google",
			},
			expect: "Security event: PASSWORD_CHANGED from Google",
		},
		{
			name: "breach alert",
			class: &models.Classification{
				Action: "BREACH_ALERT",
				Sender: "scammer@phish.com",
			},
			expect: "BREACH ALERT: Suspicious email from scammer@phish.com",
		},
		{
			name: "subscription payment failed",
			class: &models.Classification{
				Action:  "SUBSCRIPTION",
				SubType: "PAYMENT_FAILED",
				Sender:  "Stripe",
			},
			expect: "Payment failed for Stripe",
		},
		{
			name: "subscription other",
			class: &models.Classification{
				Action:  "SUBSCRIPTION",
				SubType: "RENEWAL_UPCOMING",
				Sender:  "Netflix",
			},
			expect: "Subscription notice from Netflix",
		},
		{
			name: "ignore",
			class: &models.Classification{
				Action: "IGNORE",
			},
			expect: "Low-priority email, ignored",
		},
		{
			name: "summary",
			class: &models.Classification{
				Action:  "SUMMARY",
				Sender:  "boss@work.com",
				Subject: "Meeting tomorrow",
			},
			expect: "New email from boss@work.com: Meeting tomorrow",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildSummary(tt.class)
			if got != tt.expect {
				t.Errorf("expected %q, got %q", tt.expect, got)
			}
		})
	}
}
