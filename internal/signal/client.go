package signal

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/sirupsen/logrus"
)

// Client sends messages through a signal-cli daemon UNIX socket.
type Client struct {
	socketPath string
	timeout    time.Duration
	logDir     string
}

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithLogDir sets the fallback log directory.
func WithLogDir(dir string) ClientOption {
	return func(c *Client) {
		c.logDir = dir
	}
}

// NewClient creates a Signal client with the given options.
// Default log directory is "logs".
func NewClient(socketPath string, opts ...ClientOption) *Client {
	c := &Client{
		socketPath: socketPath,
		timeout:    10 * time.Second,
		logDir:     "logs",
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type sendRequest struct {
	Type             string            `json:"type"`
	Username         string            `json:"username"`
	RecipientAddress map[string]string `json:"recipientAddress"`
	MessageBody      string            `json:"messageBody"`
}

// Send delivers a message to the recipient.
func (c *Client) Send(ctx context.Context, recipient, message string) error {
	conn, err := net.DialTimeout("unix", c.socketPath, c.timeout)
	if err != nil {
		c.logFallback(message, err)
		return fmt.Errorf("signal socket: %w", err)
	}
	defer conn.Close()

	req := sendRequest{
		Type:             "send",
		Username:         recipient,
		RecipientAddress: map[string]string{"number": recipient},
		MessageBody:      message,
	}

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		c.logFallback(message, err)
		return fmt.Errorf("signal encode: %w", err)
	}

	var resp map[string]interface{}
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		c.logFallback(message, err)
		return fmt.Errorf("signal decode: %w", err)
	}

	if resp["type"] != "send_success" {
		c.logFallback(message, fmt.Errorf("send failed: %v", resp))
		return fmt.Errorf("signal send failed: %v", resp)
	}

	return nil
}

func (c *Client) logFallback(message string, err error) {
	logrus.WithError(err).Error("Signal send failed; logging to fallback")
	_ = os.MkdirAll(c.logDir, 0o755)
	path := filepath.Join(c.logDir, "failed_alerts.log")
	f, openErr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if openErr != nil {
		logrus.WithError(openErr).Error("failed to open failed_alerts.log")
		return
	}
	defer f.Close()

	line := fmt.Sprintf("%s: %s\n", time.Now().Format(time.RFC3339), message)
	if _, wErr := f.WriteString(line); wErr != nil {
		logrus.WithError(wErr).Error("failed to write failed_alerts.log")
	}
}
