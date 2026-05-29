package auth

import httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"

// Authenticator applies credentials to an HTTP client.
type Authenticator interface {
	// Authenticate configures the client with valid session credentials.
	// Returns an error if credentials are missing or invalid.
	Authenticate(c *httpclient.Client) error
}
