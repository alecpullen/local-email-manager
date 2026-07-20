package state

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/alecpullen/local-email-manager/internal/models"
)

func TestOpen_CreatesSchemaAndHealth(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	health, err := db.Health()
	if err != nil {
		t.Fatalf("Health() error: %v", err)
	}

	if health["status"] != "healthy" {
		t.Errorf("expected status healthy, got %v", health["status"])
	}
	if health["email_count"] != 0 {
		t.Errorf("expected email_count 0, got %v", health["email_count"])
	}
	if health["account_count"] != 0 {
		t.Errorf("expected account_count 0, got %v", health["account_count"])
	}
}

func TestStoreEmail_InsertAndUpdate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	email := models.Email{
		ID:           "msg-1",
		Account:      "me@gmail.com",
		ThreadID:     "thread-1",
		Sender:       "test@example.com",
		SenderDomain: "example.com",
		Subject:      "Test email",
		ReceivedAt:   time.Now(),
	}

	class := models.Classification{
		Action:  "SUMMARY",
		Urgency: "MEDIUM",
		Reason:  "Test classification",
		Summary: "A test email",
	}

	id, err := db.StoreEmail(email, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero ID")
	}

	// Verify duplicate detection
	dup, err := db.IsDuplicate("me@gmail.com", "msg-1")
	if err != nil {
		t.Fatalf("IsDuplicate() error: %v", err)
	}
	if !dup {
		t.Error("expected IsDuplicate to return true")
	}

	// Verify non-duplicate
	dup, err = db.IsDuplicate("me@gmail.com", "msg-999")
	if err != nil {
		t.Fatalf("IsDuplicate() error: %v", err)
	}
	if dup {
		t.Error("expected IsDuplicate to return false for unknown UID")
	}

	// Update on conflict
	class2 := models.Classification{
		Action:  "CODE",
		Urgency: "CRITICAL",
		Reason:  "Updated classification",
		Code:    "123456",
	}

	id2, err := db.StoreEmail(email, class2)
	if err != nil {
		t.Fatalf("StoreEmail() update error: %v", err)
	}
	if id2 != id {
		t.Errorf("expected same ID on upsert, got %d vs %d", id2, id)
	}
}

func TestMarkAlerted(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	email := models.Email{
		ID:           "msg-2",
		Account:      "me@gmail.com",
		Sender:       "test@example.com",
		SenderDomain: "example.com",
		Subject:      "Alert test",
		ReceivedAt:   time.Now(),
	}

	class := models.Classification{
		Action:  "CODE",
		Urgency: "CRITICAL",
	}

	id, err := db.StoreEmail(email, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}

	if err := db.MarkAlerted(id); err != nil {
		t.Fatalf("MarkAlerted() error: %v", err)
	}

	// Verify by checking that the email is no longer in the "not alerted" set
	// We can verify indirectly by checking that MarkAlerted doesn't error on re-call
	if err := db.MarkAlerted(id); err != nil {
		t.Errorf("MarkAlerted() on already alerted email: %v", err)
	}
}

func TestGetRecentAlerts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	// No alerts yet
	count, err := db.GetRecentAlerts("me@gmail.com", 24)
	if err != nil {
		t.Fatalf("GetRecentAlerts() error: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 alerts, got %d", count)
	}

	// Insert an email and log an SMS
	email := models.Email{
		ID:           "msg-3",
		Account:      "me@gmail.com",
		Sender:       "test@example.com",
		SenderDomain: "example.com",
		Subject:      "SMS test",
		ReceivedAt:   time.Now(),
	}

	class := models.Classification{
		Action:  "CODE",
		Urgency: "CRITICAL",
	}

	id, err := db.StoreEmail(email, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}

	if err := db.LogSMS(id, "me@gmail.com", "CODE", "Test alert", true, ""); err != nil {
		t.Fatalf("LogSMS() error: %v", err)
	}

	count, err = db.GetRecentAlerts("me@gmail.com", 24)
	if err != nil {
		t.Fatalf("GetRecentAlerts() error: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 alert, got %d", count)
	}

	// Different account should have 0
	count, err = db.GetRecentAlerts("other@gmail.com", 24)
	if err != nil {
		t.Fatalf("GetRecentAlerts() error: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 alerts for other account, got %d", count)
	}
}

func TestPurgeOldData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	// Insert an email with an old received_at
	oldEmail := models.Email{
		ID:           "msg-old",
		Account:      "me@gmail.com",
		Sender:       "old@example.com",
		SenderDomain: "example.com",
		Subject:      "Old email",
		ReceivedAt:   time.Now().AddDate(0, 0, -60), // 60 days ago
	}

	class := models.Classification{
		Action:  "SUMMARY",
		Urgency: "MEDIUM",
	}

	_, err = db.StoreEmail(oldEmail, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}

	// Insert a recent email
	recentEmail := models.Email{
		ID:           "msg-recent",
		Account:      "me@gmail.com",
		Sender:       "recent@example.com",
		SenderDomain: "example.com",
		Subject:      "Recent email",
		ReceivedAt:   time.Now(),
	}

	_, err = db.StoreEmail(recentEmail, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}

	// Run purge
	if err := db.PurgeOldData(); err != nil {
		t.Fatalf("PurgeOldData() error: %v", err)
	}

	// Check health - should have 1 email remaining (the recent one)
	health, err := db.Health()
	if err != nil {
		t.Fatalf("Health() error: %v", err)
	}

	emailCount := health["email_count"].(int)
	if emailCount != 1 {
		t.Errorf("expected 1 email after purge, got %d", emailCount)
	}
}

func TestLogSMS(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	// Insert an email first
	email := models.Email{
		ID:           "msg-sms",
		Account:      "me@gmail.com",
		Sender:       "test@example.com",
		SenderDomain: "example.com",
		Subject:      "SMS test",
		ReceivedAt:   time.Now(),
	}

	class := models.Classification{
		Action:  "CODE",
		Urgency: "CRITICAL",
	}

	id, err := db.StoreEmail(email, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}

	// Log successful SMS
	if err := db.LogSMS(id, "me@gmail.com", "CODE", "Test message", true, ""); err != nil {
		t.Fatalf("LogSMS() error: %v", err)
	}

	// Log failed SMS
	if err := db.LogSMS(id, "me@gmail.com", "CODE", "Failed message", false, "network error"); err != nil {
		t.Fatalf("LogSMS() error: %v", err)
	}

	count, err := db.GetRecentAlerts("me@gmail.com", 24)
	if err != nil {
		t.Fatalf("GetRecentAlerts() error: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 SMS logs, got %d", count)
	}
}

func TestAccountState(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	// First call should create the account state and return 0
	hid, err := db.GetHistoryID("me@gmail.com")
	if err != nil {
		t.Fatalf("GetHistoryID() error: %v", err)
	}
	if hid != 0 {
		t.Errorf("expected history ID 0 for new account, got %d", hid)
	}

	// Update history ID
	if err := db.UpdateHistoryID("me@gmail.com", 12345); err != nil {
		t.Fatalf("UpdateHistoryID() error: %v", err)
	}

	// Read it back
	hid, err = db.GetHistoryID("me@gmail.com")
	if err != nil {
		t.Fatalf("GetHistoryID() error: %v", err)
	}
	if hid != 12345 {
		t.Errorf("expected history ID 12345, got %d", hid)
	}

	// Record an error
	if err := db.RecordError("me@gmail.com", "test error"); err != nil {
		t.Fatalf("RecordError() error: %v", err)
	}
}

func TestOAuthTokens(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	expiry := time.Now().Add(time.Hour)

	// Store token
	if err := db.StoreToken("me@gmail.com", "access123", "refresh123", "Bearer", expiry); err != nil {
		t.Fatalf("StoreToken() error: %v", err)
	}

	// Load token
	access, refresh, tokenType, loadedExpiry, err := db.LoadToken("me@gmail.com")
	if err != nil {
		t.Fatalf("LoadToken() error: %v", err)
	}
	if access != "access123" {
		t.Errorf("expected access123, got %s", access)
	}
	if refresh != "refresh123" {
		t.Errorf("expected refresh123, got %s", refresh)
	}
	if tokenType != "Bearer" {
		t.Errorf("expected Bearer, got %s", tokenType)
	}
	if loadedExpiry.IsZero() {
		t.Error("expected non-zero expiry")
	}

	// Load non-existent token
	_, _, _, _, err = db.LoadToken("nonexistent")
	if err == nil {
		t.Fatal("expected error for non-existent token")
	}
}

func TestSecurityEvents(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	// Store a security event
	if err := db.StoreSecurityEvent("PASSWORD_CHANGED", "me@gmail.com", "password changed pattern"); err != nil {
		t.Fatalf("StoreSecurityEvent() error: %v", err)
	}

	// Get events for correlation (should return empty since no events match the window)
	events, err := db.GetSecurityEventsForCorrelation("PASSWORD_CHANGED", 60)
	if err != nil {
		t.Fatalf("GetSecurityEventsForCorrelation() error: %v", err)
	}
	if len(events) != 0 {
		t.Errorf("expected 0 events (alert_sent=0), got %d", len(events))
	}
}
