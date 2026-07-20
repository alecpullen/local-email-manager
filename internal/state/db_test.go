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

	// Verify initial state: alerted = 0, alert_time IS NULL
	var alerted int
	var alertTime *time.Time
	err = db.db.QueryRow("SELECT alerted, alert_time FROM emails WHERE id = ?", id).Scan(&alerted, &alertTime)
	if err != nil {
		t.Fatalf("query before MarkAlerted: %v", err)
	}
	if alerted != 0 {
		t.Errorf("expected alerted=0 before MarkAlerted, got %d", alerted)
	}
	if alertTime != nil {
		t.Errorf("expected alert_time=NULL before MarkAlerted, got %v", alertTime)
	}

	// Mark alerted
	if err := db.MarkAlerted(id); err != nil {
		t.Fatalf("MarkAlerted() error: %v", err)
	}

	// Verify state change: alerted = 1, alert_time is populated
	err = db.db.QueryRow("SELECT alerted, alert_time FROM emails WHERE id = ?", id).Scan(&alerted, &alertTime)
	if err != nil {
		t.Fatalf("query after MarkAlerted: %v", err)
	}
	if alerted != 1 {
		t.Errorf("expected alerted=1 after MarkAlerted, got %d", alerted)
	}
	if alertTime == nil || alertTime.IsZero() {
		t.Error("expected non-zero alert_time after MarkAlerted")
	}

	// Verify idempotency: calling MarkAlerted again should not error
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

	oldEmailID, err := db.StoreEmail(oldEmail, class)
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

	recentEmailID, err := db.StoreEmail(recentEmail, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}

	// Insert an old SMS log entry (associated with the old email)
	// We need to manipulate sent_at directly since LogSMS always uses time.Now()
	_, err = db.db.Exec(
		"INSERT INTO sms_log (email_id, account, action, message_preview, sent_at, delivered, error) VALUES (?, ?, ?, ?, ?, ?, ?)",
		oldEmailID, "me@gmail.com", "CODE", "old alert", time.Now().AddDate(0, 0, -60), 1, "",
	)
	if err != nil {
		t.Fatalf("insert old sms_log: %v", err)
	}

	// Insert a recent SMS log entry
	_, err = db.db.Exec(
		"INSERT INTO sms_log (email_id, account, action, message_preview, sent_at, delivered, error) VALUES (?, ?, ?, ?, ?, ?, ?)",
		recentEmailID, "me@gmail.com", "CODE", "recent alert", time.Now(), 1, "",
	)
	if err != nil {
		t.Fatalf("insert recent sms_log: %v", err)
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

	// Verify old SMS log entry was purged
	var smsCount int
	err = db.db.QueryRow("SELECT COUNT(*) FROM sms_log").Scan(&smsCount)
	if err != nil {
		t.Fatalf("count sms_log: %v", err)
	}
	if smsCount != 1 {
		t.Errorf("expected 1 sms_log entry after purge (recent only), got %d", smsCount)
	}

	// Verify the remaining SMS log is the recent one
	var remainingPreview string
	err = db.db.QueryRow("SELECT message_preview FROM sms_log").Scan(&remainingPreview)
	if err != nil {
		t.Fatalf("query remaining sms_log: %v", err)
	}
	if remainingPreview != "recent alert" {
		t.Errorf("expected remaining sms_log to be 'recent alert', got %q", remainingPreview)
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

	// Get events for correlation — the freshly inserted event has alert_sent=0
	// and detected_at is within the 60-minute window, so it should match.
	events, err := db.GetSecurityEventsForCorrelation("PASSWORD_CHANGED", 60)
	if err != nil {
		t.Fatalf("GetSecurityEventsForCorrelation() error: %v", err)
	}
	if len(events) != 1 {
		t.Errorf("expected 1 event (freshly inserted, alert_sent=0), got %d", len(events))
	}
	if len(events) > 0 && events[0] != "me@gmail.com" {
		t.Errorf("expected accounts_involved 'me@gmail.com', got %q", events[0])
	}
}

func TestEmailBodyNotPersisted(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	email := models.Email{
		ID:           "msg-body-test",
		Account:      "me@gmail.com",
		ThreadID:     "thread-body",
		Sender:       "sender@example.com",
		SenderDomain: "example.com",
		Subject:      "Body persistence test",
		Body:         "sensitive content — this must never be stored",
		ReceivedAt:   time.Now(),
	}

	class := models.Classification{
		Action:  "SUMMARY",
		Urgency: "LOW",
	}

	id, err := db.StoreEmail(email, class)
	if err != nil {
		t.Fatalf("StoreEmail() error: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero ID")
	}

	// Query the database directly — the emails table has no body column,
	// so the sensitive content should not be present anywhere.
	var subject, sender string
	err = db.db.QueryRow("SELECT subject, sender FROM emails WHERE id = ?", id).Scan(&subject, &sender)
	if err != nil {
		t.Fatalf("query stored email: %v", err)
	}
	if subject != "Body persistence test" {
		t.Errorf("expected subject 'Body persistence test', got %q", subject)
	}

	// Verify there is no 'body' column in the emails table
	var colCount int
	row := db.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('emails') WHERE name = 'body'")
	if err := row.Scan(&colCount); err != nil {
		t.Fatalf("pragma_table_info query: %v", err)
	}
	if colCount != 0 {
		t.Error("emails table has a 'body' column — email body may be persisted, violating the no-persistence constraint")
	}
}
