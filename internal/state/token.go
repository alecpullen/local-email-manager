package state

import (
	"golang.org/x/oauth2"
)

// GetOAuthToken retrieves a token as oauth2.Token
func (d *DB) GetOAuthToken(account string) (*oauth2.Token, error) {
	accessToken, refreshToken, tokenType, expiry, err := d.LoadToken(account)
	if err != nil {
		return nil, err
	}

	return &oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    tokenType,
		Expiry:       expiry,
	}, nil
}

// SaveOAuthToken stores an oauth2.Token
func (d *DB) SaveOAuthToken(account string, token *oauth2.Token) error {
	return d.StoreToken(account, token.AccessToken, token.RefreshToken, token.TokenType, token.Expiry)
}
