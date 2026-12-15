package store

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"payup/internal/migrate"

	"github.com/go-webauthn/webauthn/webauthn"
)

// newTestStore needs a disposable Postgres in TEST_DATABASE_URL; skipped otherwise.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	s, err := New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := migrate.Run(ctx, s.Pool, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	return s
}

func uniq() string { return strconv.FormatInt(time.Now().UnixNano(), 36) }

func TestSignupRejectsExistingEmailCaseInsensitively(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	exp := time.Now().Add(time.Hour)
	u := uniq()
	if _, err := s.CreateAccountWithPassword(ctx, "account-dup1"+u, "A", "dup"+u+"@example.com", "hash", "sess-dup1"+u, exp); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateAccountWithPassword(ctx, "account-dup2"+u, "B", "DUP"+u+"@example.com", "hash", "sess-dup2"+u, exp)
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
}

func TestMagicLinkResetsCredentialsOfUnverifiedAccountOnly(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	exp := time.Now().Add(time.Hour)
	u := uniq()
	email := "reset" + u + "@example.com"
	tok1, tok2 := "tok1-"+u+"-0123456789abcdef", "tok2-"+u+"-0123456789abcdef"
	if _, err := s.CreateAccountWithPassword(ctx, "account-rst1"+u, "A", email, "hash", "sess-old"+u+u, exp); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestMagicLink(ctx, email, tok1, exp); err != nil {
		t.Fatal(err)
	}
	account, reset, err := s.ConsumeMagicLink(ctx, tok1, "sess-new"+u, exp)
	if err != nil {
		t.Fatal(err)
	}
	if !reset || !account.EmailVerified || account.HasPassword {
		t.Fatalf("reset=%v account=%+v", reset, account)
	}
	if _, err := s.AccountForSession(ctx, "sess-old"+u); err == nil {
		t.Fatal("old session should be revoked")
	}
	if _, err := s.AccountForSession(ctx, "sess-new"+u); err != nil {
		t.Fatalf("new session should work: %v", err)
	}

	// Verified now: a password set afterwards survives the next magic link.
	if err := s.SetPassword(ctx, account.ID, "hash2", "sess-new"+u); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestMagicLink(ctx, email, tok2, exp); err != nil {
		t.Fatal(err)
	}
	account, reset, err = s.ConsumeMagicLink(ctx, tok2, "sess-new2"+u, exp)
	if err != nil {
		t.Fatal(err)
	}
	if reset || !account.HasPassword {
		t.Fatalf("verified account must keep its password: reset=%v account=%+v", reset, account)
	}
	if _, err := s.AccountForSession(ctx, "sess-new"+u); err != nil {
		t.Fatal("verified account sessions must survive")
	}
}

func TestMagicLinkDeletesPasskeysOfUnverifiedAccount(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	exp := time.Now().Add(time.Hour)
	u := uniq()
	email := "pk" + u + "@example.com"
	credential := webauthn.Credential{ID: []byte("cred-" + u), PublicKey: []byte("key")}
	if _, err := s.CreateAccountWithPasskey(ctx, "account-pk"+u, "A", email, "Passkey", credential, "sess-pk"+u, exp); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ListPasskeys(ctx, "account-pk"+u); err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if _, err := s.RequestMagicLink(ctx, email, "tok-pk-"+u+"-0123456789abcdef", exp); err != nil {
		t.Fatal(err)
	}
	_, reset, err := s.ConsumeMagicLink(ctx, "tok-pk-"+u+"-0123456789abcdef", "sess-pk2"+u, exp)
	if err != nil || !reset {
		t.Fatalf("reset=%v err=%v", reset, err)
	}
	if list, _ := s.ListPasskeys(ctx, "account-pk"+u); len(list) != 0 {
		t.Fatalf("passkeys should be deleted, got %v", list)
	}
}
