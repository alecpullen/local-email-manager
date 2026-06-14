package gmail

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"

	"github.com/alecpullen/local-email-manager/internal/state"
)

// Authenticator handles OAuth2 for Gmail
type Authenticator struct {
	config  *oauth2.Config
	account string
	db      *state.DB
}

// NewAuthenticator creates an authenticator for an account
func NewAuthenticator(account string, credentialsPath string, db *state.DB) (*Authenticator, error) {
	b, err := os.ReadFile(credentialsPath)
	if err != nil {
		return nil, fmt.Errorf("read credentials: %w", err)
	}

	config, err := google.ConfigFromJSON(b, gmail.GmailReadonlyScope)
	if err != nil {
		return nil, fmt.Errorf("parse credentials: %w", err)
	}

	// Force out-of-band for headless server
	config.RedirectURL = "urn:ietf:wg:oauth:2.0:oob"

	return &Authenticator{
		config:  config,
		account: account,
		db:      db,
	}, nil
}

// Authenticate gets or refreshes a token
func (a *Authenticator) Authenticate(ctx context.Context) (*http.Client, error) {
	// Try to load existing token from DB
	token, err := a.db.GetOAuthToken(a.account)
	if err != nil {
		// No token - need to do full OAuth flow
		return a.doInitialAuth(ctx)
	}

	// Check if token needs refresh
	if token.Expiry.Before(time.Now()) {
		tokenSource := a.config.TokenSource(ctx, token)
		token, err = tokenSource.Token()
		if err != nil {
			return nil, fmt.Errorf("refresh token: %w", err)
		}
		if err := a.db.SaveOAuthToken(a.account, token); err != nil {
			return nil, fmt.Errorf("save refreshed token: %w", err)
		}
	}

	return a.config.Client(ctx, token), nil
}

// doInitialAuth runs the browser-based OAuth flow
func (a *Authenticator) doInitialAuth(ctx context.Context) (*http.Client, error) {
	authURL := a.config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)

	fmt.Printf("\n========================================\n")
	fmt.Printf("Account: %s\n", a.account)
	fmt.Printf("Please visit this URL to authorize:\n\n%s\n\n", authURL)
	fmt.Printf("After authorization, paste the code here: ")

	var code string
	if _, err := fmt.Scan(&code); err != nil {
		return nil, fmt.Errorf("read code: %w", err)
	}

	tok, err := a.config.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("exchange code: %w", err)
	}

	if err := a.db.SaveOAuthToken(a.account, tok); err != nil {
		return nil, fmt.Errorf("save token: %w", err)
	}

	fmt.Printf("Token saved successfully!\n")
	fmt.Printf("========================================\n\n")

	return a.config.Client(ctx, tok), nil
}

// refreshToken gets a new access token using the refresh token
func (a *Authenticator) refreshToken(ctx context.Context, oldToken *oauth2.Token) (*oauth2.Token, error) {
	tokenSource := a.config.TokenSource(ctx, oldToken)
	newToken, err := tokenSource.Token()
	if err != nil {
		return nil, err
	}

	// Save updated token
	if err := a.saveToken(newToken); err != nil {
		return nil, err
	}

	return newToken, nil
}

// saveToken stores token in database
func (a *Authenticator) saveToken(token *oauth2.Token) error {
	return a.db.StoreToken(
		a.account,
		token.AccessToken,
		token.RefreshToken,
		token.TokenType,
		token.Expiry,
	)
}

// GetService creates a Gmail API service
func (a *Authenticator) GetService(ctx context.Context) (*gmail.Service, error) {
	client, err := a.Authenticate(ctx)
	if err != nil {
		return nil, err
	}

	return gmail.NewService(ctx, option.WithHTTPClient(client))
}
