package classifier

import (
	"testing"

	"github.com/alecpullen/local-email-manager/internal/models"
)

func TestFormat_StubReturnsEmpty(t *testing.T) {
	c := &models.Classification{
		Action:  "SUMMARY",
		Account: "me@gmail.com",
		Sender:  "someone@example.com",
		Subject: "Hello",
		Urgency: "MEDIUM",
	}
	got := Format(c)
	if got != "" {
		t.Errorf("expected empty string from stub Format, got %q", got)
	}
}
