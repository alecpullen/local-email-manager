package classifier

import (
	"testing"

	"github.com/alecpullen/local-email-manager/internal/models"
)

func TestFormatter_Format_CODE_WithExtractableCode(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:     "CODE",
		Account:    "me@gmail.com",
		CodeSource: "GitHub",
		Code:       "847291",
	}
	got := f.Format(c)
	want := "🔐 me@gmail.com\n*GitHub verification code*\n```847291```"
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_CODE_CheckEmail(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:     "CODE",
		Account:    "me@gmail.com",
		CodeSource: "Google",
		Code:       "CHECK_EMAIL",
	}
	got := f.Format(c)
	want := "🔐 me@gmail.com\n*Google 2FA code*\nCheck email manually — code not extractable."
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_CODE_EmptyCodeSource(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:     "CODE",
		Account:    "me@gmail.com",
		CodeSource: "",
		Code:       "123456",
	}
	got := f.Format(c)
	want := "🔐 me@gmail.com\n* verification code*\n```123456```"
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_SECURITY_EVENT(t *testing.T) {
	tests := []struct {
		name         string
		securityType string
		wantEmoji    string
	}{
		{"password changed", "PASSWORD_CHANGED", "🔑"},
		{"new device", "NEW_DEVICE", "📱"},
		{"recovery initiated", "RECOVERY_INITIATED", "🚨"},
		{"suspicious activity", "SUSPICIOUS_ACTIVITY", "⚠️"},
		{"account locked", "ACCOUNT_LOCKED", "🔒"},
		{"api key changed", "API_KEY_CHANGED", "🔧"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewFormatter()
			c := models.Classification{
				Action:       "SECURITY_EVENT",
				Account:      "me@gmail.com",
				SecurityType: tt.securityType,
				Summary:      "A new device signed in from Chrome on macOS.",
			}
			got := f.Format(c)
			want := tt.wantEmoji + " me@gmail.com — " + tt.securityType + "\nA new device signed in from Chrome on macOS.\n_Verify via official app if you didn't do this._"
			if got != want {
				t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

func TestFormatter_Format_SECURITY_EVENT_EmptySummary(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:       "SECURITY_EVENT",
		Account:      "me@gmail.com",
		SecurityType: "PASSWORD_CHANGED",
		Summary:      "",
	}
	got := f.Format(c)
	want := "🔑 me@gmail.com — PASSWORD_CHANGED\n\n_Verify via official app if you didn't do this._"
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_BREACH_ALERT(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "BREACH_ALERT",
		Account: "me@gmail.com",
		Reason:  "Spoofed domain: phishing-site.com pretending to be PayPal",
	}
	got := f.Format(c)
	want := "🚨 me@gmail.com — SUSPICIOUS EMAIL\nSpoofed domain: phishing-site.com pretending to be PayPal\n*DO NOT CLICK LINKS.* Verify via official app or type URL manually."
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_BREACH_ALERT_EmptyReason(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "BREACH_ALERT",
		Account: "me@gmail.com",
		Reason:  "",
	}
	got := f.Format(c)
	want := "🚨 me@gmail.com — SUSPICIOUS EMAIL\n\n*DO NOT CLICK LINKS.* Verify via official app or type URL manually."
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_SUBSCRIPTION(t *testing.T) {
	tests := []struct {
		name      string
		subType   string
		wantEmoji string
	}{
		{"payment failed", "PAYMENT_FAILED", "💳"},
		{"trial expiring", "TRIAL_EXPIRING", "⏳"},
		{"renewal upcoming", "RENEWAL_UPCOMING", "📅"},
		{"price increase", "PRICE_INCREASE", "📈"},
		{"cancellation confirmed", "CANCELLATION_CONFIRMED", "✅"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewFormatter()
			c := models.Classification{
				Action:  "SUBSCRIPTION",
				Account: "me@gmail.com",
				SubType: tt.subType,
				Summary: "Your Netflix subscription renews soon.",
				Amount:  "$15.99",
				DueDate: "March 15, 2026",
			}
			got := f.Format(c)
			want := tt.wantEmoji + " me@gmail.com — " + tt.subType + "\nYour Netflix subscription renews soon.\n$15.99 | March 15, 2026"
			if got != want {
				t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

func TestFormatter_Format_SUBSCRIPTION_NoAmount(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "SUBSCRIPTION",
		Account: "me@gmail.com",
		SubType: "TRIAL_EXPIRING",
		Summary: "Your trial expires in 3 days.",
		Amount:  "",
		DueDate: "March 15, 2026",
	}
	got := f.Format(c)
	want := "⏳ me@gmail.com — TRIAL_EXPIRING\nYour trial expires in 3 days.\nMarch 15, 2026"
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_SUBSCRIPTION_NoDueDate(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "SUBSCRIPTION",
		Account: "me@gmail.com",
		SubType: "PAYMENT_FAILED",
		Summary: "Payment declined.",
		Amount:  "$29.99",
		DueDate: "",
	}
	got := f.Format(c)
	want := "💳 me@gmail.com — PAYMENT_FAILED\nPayment declined.\n$29.99"
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_SUBSCRIPTION_NoAmountNoDueDate(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "SUBSCRIPTION",
		Account: "me@gmail.com",
		SubType: "CANCELLATION_CONFIRMED",
		Summary: "Your subscription has been cancelled.",
		Amount:  "",
		DueDate: "",
	}
	got := f.Format(c)
	want := "✅ me@gmail.com — CANCELLATION_CONFIRMED\nYour subscription has been cancelled."
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_SUMMARY(t *testing.T) {
	tests := []struct {
		name      string
		urgency   string
		wantEmoji string
	}{
		{"critical", "CRITICAL", "🔴"},
		{"high", "HIGH", "🟠"},
		{"medium", "MEDIUM", "🟡"},
		{"low", "LOW", "⚪"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewFormatter()
			c := models.Classification{
				Action:  "SUMMARY",
				Account: "me@gmail.com",
				Sender:  "boss@work.com",
				Subject: "Meeting tomorrow",
				Summary: "Please prepare the quarterly report.",
				Urgency: tt.urgency,
			}
			got := f.Format(c)
			want := tt.wantEmoji + " me@gmail.com\n*boss@work.com — Meeting tomorrow*\nPlease prepare the quarterly report."
			if got != want {
				t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

func TestFormatter_Format_SUMMARY_EmptySummary(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "SUMMARY",
		Account: "me@gmail.com",
		Sender:  "someone@example.com",
		Subject: "Hello",
		Summary: "",
		Urgency: "MEDIUM",
	}
	got := f.Format(c)
	want := "🟡 me@gmail.com\n*someone@example.com — Hello*\n"
	if got != want {
		t.Errorf("Format mismatch.\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatter_Format_IGNORE(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "IGNORE",
		Account: "me@gmail.com",
		Sender:  "newsletter@example.com",
		Subject: "Weekly roundup",
	}
	got := f.Format(c)
	if got != "" {
		t.Errorf("expected empty string for IGNORE, got %q", got)
	}
}

func TestFormatter_Format_UnknownAction(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{
		Action:  "UNKNOWN_ACTION",
		Account: "me@gmail.com",
	}
	got := f.Format(c)
	if got != "" {
		t.Errorf("expected empty string for unknown action, got %q", got)
	}
}

func TestFormatter_Format_EmptyClassification(t *testing.T) {
	f := NewFormatter()
	c := models.Classification{}
	got := f.Format(c)
	if got != "" {
		t.Errorf("expected empty string for empty classification, got %q", got)
	}
}

// Test the emoji helper functions directly for completeness.
func TestSecurityEmoji(t *testing.T) {
	tests := []struct {
		secType string
		want    string
	}{
		{"PASSWORD_CHANGED", "🔑"},
		{"NEW_DEVICE", "📱"},
		{"RECOVERY_INITIATED", "🚨"},
		{"SUSPICIOUS_ACTIVITY", "⚠️"},
		{"ACCOUNT_LOCKED", "🔒"},
		{"API_KEY_CHANGED", "🔧"},
		{"UNKNOWN", "⚠️"},
		{"", "⚠️"},
	}

	for _, tt := range tests {
		t.Run(tt.secType, func(t *testing.T) {
			got := securityEmoji(tt.secType)
			if got != tt.want {
				t.Errorf("securityEmoji(%q) = %q, want %q", tt.secType, got, tt.want)
			}
		})
	}
}

func TestSubscriptionEmoji(t *testing.T) {
	tests := []struct {
		subType string
		want    string
	}{
		{"PAYMENT_FAILED", "💳"},
		{"TRIAL_EXPIRING", "⏳"},
		{"RENEWAL_UPCOMING", "📅"},
		{"PRICE_INCREASE", "📈"},
		{"CANCELLATION_CONFIRMED", "✅"},
		{"UNKNOWN", "📅"},
		{"", "📅"},
	}

	for _, tt := range tests {
		t.Run(tt.subType, func(t *testing.T) {
			got := subscriptionEmoji(tt.subType)
			if got != tt.want {
				t.Errorf("subscriptionEmoji(%q) = %q, want %q", tt.subType, got, tt.want)
			}
		})
	}
}

func TestSummaryEmoji(t *testing.T) {
	tests := []struct {
		urgency string
		want    string
	}{
		{"CRITICAL", "🔴"},
		{"HIGH", "🟠"},
		{"MEDIUM", "🟡"},
		{"LOW", "⚪"},
		{"UNKNOWN", "⚪"},
		{"", "⚪"},
	}

	for _, tt := range tests {
		t.Run(tt.urgency, func(t *testing.T) {
			got := summaryEmoji(tt.urgency)
			if got != tt.want {
				t.Errorf("summaryEmoji(%q) = %q, want %q", tt.urgency, got, tt.want)
			}
		})
	}
}
