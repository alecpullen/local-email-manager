package gmail

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/alecpullen/local-email-manager/internal/models"
	"github.com/sirupsen/logrus"
	"golang.org/x/net/html"
	"google.golang.org/api/gmail/v1"

	"github.com/alecpullen/local-email-manager/internal/state"
)

// Client wraps Gmail API for one account
type Client struct {
	service   *gmail.Service
	account   string
	email     string
	db        *state.DB
	historyID uint64
}

// NewClient creates a Gmail client for an account
func NewClient(account, email, credentialsPath string, db *state.DB) (*Client, error) {
	auth, err := NewAuthenticator(email, credentialsPath, db)
	if err != nil {
		return nil, fmt.Errorf("authenticator: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	srv, err := auth.GetService(ctx)
	if err != nil {
		return nil, fmt.Errorf("get service: %w", err)
	}

	// Load last known history ID
	historyID, _ := db.GetHistoryID(email)

	return &Client{
		service:   srv,
		account:   account,
		email:     email,
		db:        db,
		historyID: historyID,
	}, nil
}

// Poll fetches new emails since last sync
func (c *Client) Poll(ctx context.Context) ([]models.Email, error) {
	if c.historyID == 0 {
		// first run so get current history ID and full inbox scan
		return c.initalSync(ctx)
	}

	return c.incrementalSync(ctx)
}

// initialSync runs on first start to establish baseline
func (c *Client) initalSync(ctx context.Context) ([]models.Email, error) {
	logrus.WithField("account", c.email).Info("First sync - establishing baseline")

	// get current history ID from profile
	profile, err := c.service.Users.GetProfile("me").Do()
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}

	c.historyID = profile.HistoryId

	// fetch recent messages (last 50)
	call := c.service.Users.Messages.List("me").MaxResults(50)
	resp, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}

	var emails []models.Email
	for _, msg := range resp.Messages {
		email, err := c.fetchMessage(msg.Id)
		if err != nil {
			logrus.WithError(err).Warn("Failed to fetch message")
			continue
		}
		emails = append(emails, email)
	}

	// save history ID for next incremental sync
	if err := c.db.UpdateHistoryID(c.email, c.historyID); err != nil {
		logrus.WithError(err).Warn("Failed to save history ID")
	}

	return emails, nil
}

// incrementalSync fetches only changes since last sync
func (c *Client) incrementalSync(ctx context.Context) ([]models.Email, error) {
	call := c.service.Users.History.List("me").StartHistoryId(c.historyID)

	var emails []models.Email
	var latestHistoryID uint64 = c.historyID

	err := call.Pages(ctx, func(page *gmail.ListHistoryResponse) error {
		for _, record := range page.History {
			for _, added := range record.MessagesAdded {
				email, err := c.fetchMessage(added.Message.Id)
				if err != nil {
					logrus.WithError(err).Warn("Failed to fetch message")
					continue
				}
				emails = append(emails, email)
			}
		}

		if page.HistoryId > latestHistoryID {
			latestHistoryID = page.HistoryId
		}

		return nil
	})

	if err != nil {
		// check if history ID is too old
		if strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "Invalid history ID") {
			logrus.WithField("account", c.email).Warn("History ID expired, resetting")
			c.historyID = 0
			return c.initalSync(ctx)
		}
		return nil, fmt.Errorf("history list: %w", err)
	}

	// update history ID if we got new data
	if latestHistoryID > c.historyID {
		c.historyID = latestHistoryID
		if err := c.db.UpdateHistoryID(c.email, c.historyID); err != nil {
			logrus.WithError(err).Warn("Failed to update history ID")
		}
	}

	logrus.WithFields(logrus.Fields{
		"account": c.email,
		"count":   len(emails),
	}).Info("Fetched new emails")

	return emails, nil
}

// fetchMessage retrieves and parses a single email
func (c *Client) fetchMessage(id string) (models.Email, error) {
	msg, err := c.service.Users.Messages.Get("me", id).Format("full").Do()
	if err != nil {
		return models.Email{}, fmt.Errorf("get message: %s %w", id, err)
	}

	email := models.Email{
		ID:       id,
		Account:  c.email,
		ThreadID: msg.ThreadId,
		Headers:  make(map[string]string),
	}

	// parse headers
	for _, header := range msg.Payload.Headers {
		email.Headers[header.Name] = header.Value

		switch header.Name {
		case "From":
			email.Sender = header.Value
		case "Subject":
			email.Subject = header.Value
		case "Message-ID":
			email.Headers["Message-ID"] = header.Value
		}
	}

	// extract sender domain
	email.SenderDomain = extractDomain(email.Sender)

	// parse body
	email.Body = extractBody(msg.Payload)

	// parse internal date
	if msg.InternalDate > 0 {
		email.ReceivedAt = time.Unix(msg.InternalDate/1000, 0)
	}

	return email, nil
}

// extractDomain pulls domain from email address
func extractDomain(from string) string {
	start := strings.Index(from, "@")
	if start == -1 {
		return ""
	}
	end := strings.Index(from[start:], ">")
	if end == -1 {
		return strings.TrimSpace(from[start+1:])
	}
	return strings.TrimSpace(from[start+1 : start+end])
}

// extractBody recursively finds text/plain or text/html content
func extractBody(payload *gmail.MessagePart) string {
	if payload == nil {
		return ""
	}

	if payload.MimeType == "text/plain" {
		data, _ := decodeBase64(payload.Body.Data)
		return data
	}

	if payload.MimeType == "text/html" {
		data, _ := decodeBase64(payload.Body.Data)
		return stripHTML(data)
	}

	for _, part := range payload.Parts {
		body := extractBody(part)
		if body != "" {
			return body
		}
	}

	return ""
}

// decodeBase64 handles Gmail's URL-safe base64
func decodeBase64(data string) (string, error) {
	data = strings.ReplaceAll(data, "-", "+")
	data = strings.ReplaceAll(data, "_", "/")

	switch len(data) % 4 {
	case 2:
		data += "=="
	case 3:
		data += "="
	}

	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", err
	}
	return string(decoded), nil
}

// stripHTML converts HTML to plain text using golang.org/x/net/html.
// It walks the node tree depth-first, skipping <script>, <style>, and <head> nodes,
// extracting text from text nodes, decoding HTML entities, and collapsing whitespace.
func stripHTML(input string) string {
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return ""
	}

	var buf strings.Builder
	extractText(doc, &buf)
	return collapseWhitespace(buf.String())
}

// blockElements are HTML block-level elements that should be separated by a space.
var blockElements = map[string]bool{
	"p": true, "div": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "li": true, "blockquote": true,
	"pre": true, "br": true, "hr": true, "tr": true, "td": true,
}

// extractText recursively walks the HTML node tree, appending text content to buf.
// It skips <script>, <style>, and <head> elements.
func extractText(n *html.Node, buf *strings.Builder) {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "script", "style", "head":
			return
		}
		if blockElements[n.Data] {
			buf.WriteByte(' ')
		}
	}

	if n.Type == html.TextNode {
		buf.WriteString(html.UnescapeString(n.Data))
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		extractText(c, buf)
	}
}

// collapseWhitespace reduces all runs of whitespace to a single space
// and trims leading/trailing whitespace.
func collapseWhitespace(s string) string {
	var buf strings.Builder
	buf.Grow(len(s))
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !space {
				buf.WriteByte(' ')
				space = true
			}
		} else {
			buf.WriteRune(r)
			space = false
		}
	}
	return strings.TrimSpace(buf.String())
}
