package auth

import (
	"errors"
	"fmt"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

// CookieAuth loads a session cookie from the database and applies it.
type CookieAuth struct {
	sessions *repositories.SessionRepository
}

func NewCookieAuth(sessions *repositories.SessionRepository) *CookieAuth {
	return &CookieAuth{sessions: sessions}
}

func (a *CookieAuth) Authenticate(c *httpclient.Client) error {
	session, err := a.sessions.Get()
	if err != nil {
		return fmt.Errorf("no session in database: %w — add your cookie with: twbot --set-cookie '<cookie>'", err)
	}
	if session.Cookie == "" {
		return errors.New("stored session cookie is empty")
	}
	return c.SetCookie(session.Cookie)
}
