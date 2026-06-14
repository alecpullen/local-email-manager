package state

import (
	"database/sql"
	"embed"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// go:embed migrations/*.sql
var migrationsFs embed.FS

type DB struct {
	db *sql.DB
}

func Open(path string) (*DB, error) {
	// open with fk and WAL mode enabled
	dsn := fmt.Sprintf("%s?_fk=1&_journal_mode=WAL&busy_timeout=5000", path)
	rawDb, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// verify connection
	if err := rawDb.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// set connection pool limits
	rawDb.SetMaxOpenConns(1)
	rawDb.SetMaxIdleConns(1)
	rawDb.SetConnMaxLifetime(time.Hour)

	d := &DB{db: rawDb}

	// run migrations
	if err := d.migrate(); err != nil {
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}

	return d, nil
}

func (d *DB) Close() error {
	return d.db.Close()
}

func (d *DB) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS emails (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account TEXT NOT NULL,
    uid TEXT NOT NULL,
    message_id TEXT,
    sender TEXT,
    sender_domain TEXT,
    subject TEXT,
    received_at TIMESTAMP,
    fetched_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    action TEXT,
    urgency TEXT,
    reason TEXT,
    summary TEXT,
    code TEXT,
    code_source TEXT,
    security_type TEXT,
    sub_type TEXT,
    amount TEXT,
    due_date TEXT,
    link_hint TEXT,
    alerted INTEGER DEFAULT 0,
    alert_time TIMESTAMP,
    UNIQUE(account, uid)
);

CREATE INDEX IF NOT EXISTS idx_emails_account ON emails(account);
CREATE INDEX IF NOT EXISTS idx_emails_received ON emails(received_at);
CREATE INDEX IF NOT EXISTS idx_emails_action ON emails(action);
CREATE INDEX IF NOT EXISTS idx_emails_alerted ON emails(alerted);

CREATE TABLE IF NOT EXISTS account_state (
		account TEXT PRIMARY KEY,
		last_checked TIMESTAMP,
		last_uid TEXT,
		history_id INTEGER DEFAULT 0,
		error_count INTEGER DEFAULT 0,
		last_error TEXT,
		active INTEGER DEFAULT 1
	);

	CREATE TABLE IF NOT EXISTS sender_baseline (
		email_address TEXT PRIMARY KEY,
		first_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		last_seen TIMESTAMP,
		email_count INTEGER DEFAULT 0,
		typical_flags TEXT,
		last_security_event TIMESTAMP,
		last_wire_request TIMESTAMP,
		trust_score REAL DEFAULT 0.5
	);

	CREATE TABLE IF NOT EXISTS security_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		detected_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		event_type TEXT,
		accounts_involved TEXT,
		pattern TEXT,
		source_ips TEXT,
		alert_sent INTEGER DEFAULT 0,
		resolved INTEGER DEFAULT 0
	);

	CREATE INDEX IF NOT EXISTS idx_security_events_time ON security_events(detected_at);

	CREATE TABLE IF NOT EXISTS subscription_tracker (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		service_name TEXT,
		account TEXT,
		sub_type TEXT,
		amount TEXT,
		billing_cycle TEXT,
		next_renewal DATE,
		trial_end_date DATE,
		active INTEGER DEFAULT 1,
		first_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		last_updated TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS sms_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email_id INTEGER,
		account TEXT,
		action TEXT,
		message_preview TEXT,
		sent_at TIMESTAMP,
		delivered INTEGER,
		error TEXT,
		FOREIGN KEY (email_id) REFERENCES emails(id)
	);

	CREATE TABLE IF NOT EXISTS feedback (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email_id INTEGER,
		feedback_type TEXT,
		received_at TIMESTAMP,
		FOREIGN KEY (email_id) REFERENCES emails(id)
	);

	CREATE TABLE IF NOT EXISTS oauth_tokens (
		account TEXT PRIMARY KEY,
		access_token TEXT,
		refresh_token TEXT,
		expiry TIMESTAMP,
		token_type TEXT,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);
`
	_, err := d.db.Exec(schema)
	return err
}

func (d *DB) PurgeOldData() error {
	cutoff := time.Now().AddDate(0, 0, -30)

	_, err := d.db.Exec(
		"DELETE FROM emails WHERE fetched_at < ?",
		cutoff,
	)
	if err != nil {
		return fmt.Errorf("purge emails: %w", err)
	}

	_, err = d.db.Exec(
		"DELETE FROM sms_log WHERE sent_at < ?",
		cutoff,
	)
	if err != nil {
		return fmt.Errorf("purge sms: %w", err)
	}

	_, err = d.db.Exec("VACUUM")
	return err
}

func (d *DB) Health() (map[string]interface{}, error) {
	var emailCount, accountCount int

	if err := d.db.QueryRow("SELECT COUNT(*) FROM emails").Scan(&emailCount); err != nil {
		return nil, err
	}
	if err := d.db.QueryRow("SELECT COUNT(*) FROM account_state").Scan(&accountCount); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"email_count":   emailCount,
		"account_count": accountCount,
		"status":        "healthy",
	}, nil
}
