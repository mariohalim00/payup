package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// NewWebAuthn configures the relying party from APP_BASE_URL: RP ID is its hostname, origin its origin.
func NewWebAuthn() (*webauthn.WebAuthn, error) {
	base := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	return webauthn.New(&webauthn.Config{
		RPID:          parsed.Hostname(),
		RPDisplayName: "PayUp",
		RPOrigins:     []string{parsed.Scheme + "://" + parsed.Host},
	})
}

// PasskeyUser adapts an account to webauthn.User. The user handle is the account ID,
// which is random, stable and not personal data.
type PasskeyUser struct {
	ID, Name, Email string
	Credentials     []webauthn.Credential
}

func (u PasskeyUser) WebAuthnID() []byte                         { return []byte(u.ID) }
func (u PasskeyUser) WebAuthnName() string                       { return u.Email }
func (u PasskeyUser) WebAuthnDisplayName() string                { return u.Name }
func (u PasskeyUser) WebAuthnCredentials() []webauthn.Credential { return u.Credentials }

// Ceremony is the server-side state of one registration or login in progress.
type Ceremony struct {
	Session     webauthn.SessionData
	AccountID   string // set for signup (new ID) and for adding a passkey
	Name, Email string // signup only
	expires     time.Time
}

// Ceremonies holds challenges for 5 minutes, single use.
// shortcut: in-memory, resets on restart and not shared across instances; move to Postgres if scaling out.
type Ceremonies struct {
	mu        sync.Mutex
	m         map[string]Ceremony
	lastPrune time.Time
}

const maxCeremonies = 10_000

// ErrTooManyCeremonies means the in-memory ceremony store is full of live entries.
var ErrTooManyCeremonies = errors.New("too many passkey ceremonies in progress")

func NewCeremonies() *Ceremonies { return &Ceremonies{m: map[string]Ceremony{}} }

func (c *Ceremonies) Put(ceremony Ceremony) (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now()
	ceremony.expires = now.Add(5 * time.Minute)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= maxCeremonies || now.Sub(c.lastPrune) > time.Minute {
		c.lastPrune = now
		for key, other := range c.m {
			if now.After(other.expires) {
				delete(c.m, key)
			}
		}
	}
	if len(c.m) >= maxCeremonies {
		return "", ErrTooManyCeremonies
	}
	c.m[id] = ceremony
	return id, nil
}

func (c *Ceremonies) Take(id string) (Ceremony, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ceremony, ok := c.m[id]
	delete(c.m, id)
	return ceremony, ok && time.Now().Before(ceremony.expires)
}
