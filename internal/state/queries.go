package state

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/alecpullen/local-email-manager/internal/models"
)

// StoreEmail saves email metadata and classification
func (d *DB) StoreEmail(e models.Email, c models.Classification) (int64, error) {
	result, err := d.db.Exec(`
		INSERT INTO emails (
			account, uid, message_id, sender, sender_domain, subject, received_at, action, urgency,
			reason, summary, code, code_source, security_type, sub_type, amount, due_date, link_hint
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account, uid) DO UPDATE SET
			action = excluded.action,
			urgency = excluded.urgency,
			reason = excluded.reason,
			summary = excluded.summary,
			code = excluded.code,
			code_source = excluded.code_source,
			security_type = excluded.security_type,
			sub_type = excluded.sub_type,
			amount = excluded.amount,
			due_date = excluded.due_date,
			link_hint = excluded.link_hint
		`,
		e.Account, e.ID, e.ThreadID, e.Sender, e.SenderDomain, e.Subject, e.ReceivedAt,
		c.Action, c.Urgency, c.Reason, c.Summary, c.Code, c.CodeSource, c.SecurityType,
		c.SubType, c.Amount, c.DueDate, c.LinkHint,
	)
	if err != nil {
		return 0, fmt.Errorf("store email: %w", err)
	}

	return result.LastInsertId()
}

// MarkAlerted updates the alert status for an email
func (d *DB) MarkAlerted(emailId int64) error {
	_, err := d.db.Exec(
		"UPDATE emails SET alerted = 1, alert_time = ? WHERE id = ?",
		time.Now(), emailId,
	)
	return err
}

// GetHistoryID retrieves the last known history ID for an account
func (d *DB) GetHistoryID(account string) (uint64, error) {
	var historyID uint64
	err := d.db.QueryRow(
		"SELECT COALESCE(history_id, 0) FROM account_state WHERE account = ?",
		account,
	).Scan(&historyID)

	if err == sql.ErrNoRows {
		// first time seeing this account
		_, err := d.db.Exec(
			"INSERT INTO account_state (account, last_checked) VALUES (?, ?)",
			account, time.Now(),
		)
		if err != nil {
			return 0, fmt.Errorf("init account state: %w", err)
		}
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("get history id: %w", err)
	}

	return historyID, nil
}

// UpdateHistoryID saves the latest history ID after successful sync
func (d *DB) UpdateHistoryID(account string, historyID uint64) error {
	_, err := d.db.Exec(`
		UPDATE account_state
		SET history_id = ?, last_checked = ?, error_count = 0, last_error = NULL WHERE account = ?`,
		historyID, time.Now(), account)
	return err
}

// RecordError increments error count and stores last error message
func (d *DB) RecordError(account string, errMsg string) error {
	_, err := d.db.Exec(`
		UPDATE account_state
		SET error_count = error_count + 1, last_error = ?, last_checked = ? WHERE account = ?`,
		errMsg, time.Now(), account)
	return err
}

// IsDuplicate checks if we've already processed this email
func (d *DB) IsDuplicate(account, uid string) (bool, error) {
	var exists bool
	err := d.db.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM emails WHERE account = ? AND uid = ?)",
		account, uid,
	).Scan(&exists)
	return exists, err
}

// StoreToken saves OAauth2 tokens for an account
func (d *DB) StoreToken(account, accessToken, refreshToken, tokenType string, expiry time.Time) error {
	_, err := d.db.Exec(`
		INSERT INTO oauth_tokens (account, access_token, refresh_token, token_type, expiry, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(account) DO UPDATE SET
			access_token = excluded.access_token,
			refresh_token = excluded.refresh_token,
			token_type = excluded.token_type,
			expiry = excluded.expiry,
			updated_at = excluded.updated_at
		`, account, accessToken, refreshToken, tokenType, expiry, time.Now())
	return err
}

// LoadToken retrieves OAuth2 tokens for an account
func (d *DB) LoadToken(account string) (accessToken, refreshToken, tokenType string, expiry time.Time, err error) {
	err = d.db.QueryRow(`
		SELECT access_token, refresh_token, token_type, expiry
		FROM oauth_tokens WHERE account = ?
		`, account).Scan(&accessToken, &refreshToken, &tokenType, &expiry)

	if err == sql.ErrNoRows {
		return "", "", "", time.Time{}, fmt.Errorf("no access token found for %s", account)
	}
	return
}

// LogSMS records a sent alert
func (d *DB) LogSMS(emailID int64, account, action, preview string, delivered bool, errMsg string) error {
	deliveredInt := 0
	if delivered {
		deliveredInt = 1
	}

	_, err := d.db.Exec(
		"INSERT INTO sms_log (email_id, account, action, message_preview, sent_at, delivered, error) VALUES (?, ?, ?, ?, ?, ?, ?)",
		emailID, account, action, preview, time.Now(), deliveredInt, errMsg)
	return err
}

// GetRecentAlerts returns alerts from the last N hours for rate limiting
func (d *DB) GetRecentAlerts(account string, hours int) (int, error) {
	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour)
	var count int
	err := d.db.QueryRow(
		"SELECT COUNT(*) FROM sms_log WHERE account = ? AND sent_at > ?",
		account, cutoff).Scan(&count)
	return count, err
}

// GetSecurityEventsForCorrelation checks for recent similar events
func (d *DB) GetSecurityEventsForCorrelation(eventType string, windowMinutes int) ([]string, error) {
	cutoff := time.Now().UTC().Add(-time.Duration(windowMinutes) * time.Minute)
	rows, err := d.db.Query(
		"SELECT accounts_involved FROM security_events WHERE event_type = ? AND detected_at > ? AND alert_sent = 0",
		eventType, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []string
	for rows.Next() {
		var account string
		if err := rows.Scan(&account); err != nil {
			continue
		}
		results = append(results, account)
	}
	return results, nil
}

// StoreSecurityEvent records a correlated security event
func (d *DB) StoreSecurityEvent(eventType, accounts, pattern string) error {
	_, err := d.db.Exec(
		"INSERT INTO security_events (event_type, accounts_involved, pattern) VALUES (?, ?, ?)",
		eventType, accounts, pattern,
	)
	return err
}

// MarkSecurityAlertSent marks a security event as alerted
func (d *DB) MarkSecurityAlertSent(eventID int64) error {
	_, err := d.db.Exec(
		"UPDATE security_events SET alert_sent = 1 WHERE id = ?",
		eventID)
	return err
}
