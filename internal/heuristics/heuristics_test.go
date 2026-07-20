package heuristics

import (
	"testing"
	"time"

	"github.com/alecpullen/local-email-manager/internal/models"
)

func TestPreFilter_BlacklistedDomain(t *testing.T) {
	email := models.Email{
		ID:           "test-1",
		Account:      "me@gmail.com",
		Sender:       "scammer@phishing-site.com",
		SenderDomain: "phishing-site.com",
		Subject:      "Your account has been compromised",
		Body:         "Click here to reset your password.",
		ReceivedAt:   time.Now(),
		Headers:      map[string]string{},
	}

	blacklist := map[string]bool{
		"phishing-site.com": true,
	}
	knownServices := map[string]string{}

	result := PreFilter(email, blacklist, knownServices)

	if result.Action != "BREACH_ALERT" {
		t.Errorf("expected BREACH_ALERT, got %s", result.Action)
	}
	if result.Confidence != 1.0 {
		t.Errorf("expected confidence 1.0, got %f", result.Confidence)
	}
	if result.Reason == "" {
		t.Error("expected non-empty reason")
	}
}

func TestPreFilter_CodeEmail(t *testing.T) {
	email := models.Email{
		ID:           "test-2",
		Account:      "me@gmail.com",
		Sender:       "GitHub <noreply@github.com>",
		SenderDomain: "github.com",
		Subject:      "Your GitHub verification code",
		Body:         "Your verification code is: 482916\nThis code expires in 10 minutes.",
		ReceivedAt:   time.Now(),
		Headers:      map[string]string{},
	}

	blacklist := map[string]bool{}
	knownServices := map[string]string{}

	result := PreFilter(email, blacklist, knownServices)

	if result.Action != "CODE" {
		t.Errorf("expected CODE, got %s", result.Action)
	}
	if result.Code != "482916" {
		t.Errorf("expected code 482916, got %s", result.Code)
	}
	if result.CodeSource != "GitHub" {
		t.Errorf("expected code source GitHub, got %s", result.CodeSource)
	}
	if result.Confidence != 0.9 {
		t.Errorf("expected confidence 0.9, got %f", result.Confidence)
	}
}

func TestPreFilter_SecurityEvent(t *testing.T) {
	email := models.Email{
		ID:           "test-3",
		Account:      "me@gmail.com",
		Sender:       "Google <security@google.com>",
		SenderDomain: "google.com",
		Subject:      "Security Alert",
		Body:         "Your password was changed successfully. If you did not make this change, please contact support immediately.",
		ReceivedAt:   time.Now(),
		Headers:      map[string]string{},
	}

	blacklist := map[string]bool{}
	knownServices := map[string]string{
		"google.com": "Google",
	}

	result := PreFilter(email, blacklist, knownServices)

	if result.Action != "SECURITY_EVENT" {
		t.Errorf("expected SECURITY_EVENT, got %s", result.Action)
	}
	if result.SecurityType != "PASSWORD_CHANGED" {
		t.Errorf("expected PASSWORD_CHANGED, got %s", result.SecurityType)
	}
	if result.Confidence != 0.85 {
		t.Errorf("expected confidence 0.85, got %f", result.Confidence)
	}
}

func TestPreFilter_SubscriptionPaymentFailed(t *testing.T) {
	email := models.Email{
		ID:           "test-4",
		Account:      "me@gmail.com",
		Sender:       "Stripe <billing@stripe.com>",
		SenderDomain: "stripe.com",
		Subject:      "Payment failed",
		Body:         "Your payment of $29.99 was declined. Please update your payment method.",
		ReceivedAt:   time.Now(),
		Headers:      map[string]string{},
	}

	blacklist := map[string]bool{}
	knownServices := map[string]string{
		"stripe.com": "Stripe",
	}

	result := PreFilter(email, blacklist, knownServices)

	if result.Action != "SUBSCRIPTION" {
		t.Errorf("expected SUBSCRIPTION, got %s", result.Action)
	}
	if result.SubType != "PAYMENT_FAILED" {
		t.Errorf("expected PAYMENT_FAILED, got %s", result.SubType)
	}
	if result.Amount != "$29.99" {
		t.Errorf("expected $29.99, got %s", result.Amount)
	}
	if result.Confidence != 0.9 {
		t.Errorf("expected confidence 0.9 for known service, got %f", result.Confidence)
	}
}

func TestPreFilter_IgnoreNewsletter(t *testing.T) {
	email := models.Email{
		ID:           "test-5",
		Account:      "me@gmail.com",
		Sender:       "Newsletter <newsletter@example.com>",
		SenderDomain: "example.com",
		Subject:      "Weekly Roundup: Top stories this week",
		Body:         "Here are this week's top stories...",
		ReceivedAt:   time.Now(),
		Headers: map[string]string{
			"List-Id": "<mailing-list.example.com>",
		},
	}

	blacklist := map[string]bool{}
	knownServices := map[string]string{}

	result := PreFilter(email, blacklist, knownServices)

	if result.Action != "IGNORE" {
		t.Errorf("expected IGNORE, got %s", result.Action)
	}
	if result.Confidence != 0.95 {
		t.Errorf("expected confidence 0.95, got %f", result.Confidence)
	}
}

func TestPreFilter_LLMFallback(t *testing.T) {
	email := models.Email{
		ID:           "test-6",
		Account:      "me@gmail.com",
		Sender:       "Some Company <hello@some-company.com>",
		SenderDomain: "some-company.com",
		Subject:      "Important update about your account",
		Body:         "We wanted to let you know about some changes to our terms of service.",
		ReceivedAt:   time.Now(),
		Headers:      map[string]string{},
	}

	blacklist := map[string]bool{}
	knownServices := map[string]string{}

	result := PreFilter(email, blacklist, knownServices)

	if result.Action != "LLM" {
		t.Errorf("expected LLM, got %s", result.Action)
	}
	if result.Reason == "" {
		t.Error("expected non-empty reason")
	}
}

// Test extractCode directly for edge cases
func TestExtractCode_NoMatch(t *testing.T) {
	email := models.Email{
		Subject: "Hello there",
		Body:    "Just a normal email with no codes.",
	}

	result := extractCode(email)
	if result.Action != "" {
		t.Errorf("expected empty action, got %s", result.Action)
	}
}

// Test detectSecurityEvent with unknown domain (should not match)
func TestDetectSecurityEvent_UnknownDomain(t *testing.T) {
	email := models.Email{
		SenderDomain: "unknown-phish.com",
		Subject:      "Your password was changed",
		Body:         "Your password was changed successfully.",
	}

	result := detectSecurityEvent(email, map[string]string{})
	if result.Action != "" {
		t.Errorf("expected empty action for unknown domain, got %s", result.Action)
	}
}

// Test detectSubscription with unknown service (lower confidence)
func TestDetectSubscription_UnknownService(t *testing.T) {
	email := models.Email{
		SenderDomain: "some-random-site.com",
		Subject:      "Payment failed",
		Body:         "Your payment of $9.99 was declined.",
	}

	result := detectSubscription(email, map[string]string{})
	if result.Action != "SUBSCRIPTION" {
		t.Errorf("expected SUBSCRIPTION, got %s", result.Action)
	}
	if result.Confidence != 0.7 {
		t.Errorf("expected confidence 0.7 for unknown service, got %f", result.Confidence)
	}
	if result.Amount != "$9.99" {
		t.Errorf("expected $9.99, got %s", result.Amount)
	}
}

// Test shouldIgnore with social media domain (no security keywords)
func TestShouldIgnore_SocialMedia(t *testing.T) {
	email := models.Email{
		SenderDomain: "facebookmail.com",
		Subject:      "Someone liked your photo",
		Body:         "You have a new notification.",
		Headers:      map[string]string{},
	}

	result := shouldIgnore(email)
	if result.Action != "IGNORE" {
		t.Errorf("expected IGNORE, got %s", result.Action)
	}
}

// Test shouldIgnore with social media domain that has security keywords
func TestShouldIgnore_SocialMediaWithSecurity(t *testing.T) {
	email := models.Email{
		SenderDomain: "facebookmail.com",
		Subject:      "Security alert: new login detected",
		Body:         "Someone logged in from a new device.",
		Headers:      map[string]string{},
	}

	result := shouldIgnore(email)
	if result.Action != "" {
		t.Errorf("expected empty action (not ignored) for security subject, got %s", result.Action)
	}
}

// Test inferService fallback to domain name
func TestInferService_Fallback(t *testing.T) {
	service := inferService("unknown-service.com", "some random body text")
	if service == "Unknown" {
		t.Error("expected inferred service name, got Unknown")
	}
}

// Test ExtractDueDate exported function
func TestExtractDueDate(t *testing.T) {
	date := ExtractDueDate("Your subscription renews on March 15, 2026")
	if date != "March 15, 2026" {
		t.Errorf("expected March 15, 2026, got %s", date)
	}

	date = ExtractDueDate("No date here")
	if date != "" {
		t.Errorf("expected empty string, got %s", date)
	}
}
