package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"payup/internal/auth"
	"payup/internal/domain"
	"payup/internal/logging"
	"payup/internal/migrate"
	"payup/internal/receipt"
	"payup/internal/store"
)

type createGroupRequest struct {
	Name        string   `json:"name"`
	Currency    string   `json:"currency"`
	MemberNames []string `json:"memberNames"`
}

type updateGroupCurrencyRequest struct {
	Currency string `json:"currency"`
}

type createExpenseRequest struct {
	Description    string                  `json:"description"`
	AmountMinor    int64                   `json:"amountMinor"`
	ExpenseDate    string                  `json:"expenseDate"`
	Payers         []store.Payer           `json:"payers"`
	ParticipantIDs []string                `json:"participantIds"`
	SplitMethod    string                  `json:"splitMethod"`
	ExactShares    []int64                 `json:"exactShares"`
	Percentages    []int64                 `json:"percentages"`
	Items          []domain.ItemAllocation `json:"items"`
	Version        int                     `json:"version,omitempty"`
}

type createSettlementRequest struct {
	FromMemberID string `json:"fromMemberId"`
	ToMemberID   string `json:"toMemberId"`
	MinorUnits   int64  `json:"minorUnits"`
}

type magicLinkRequest struct {
	Email    string `json:"email"`
	ReturnTo string `json:"returnTo"`
}

type verifyMagicLinkRequest struct {
	Token string `json:"token"`
}

type signupRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type setPasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type createInviteRequest struct {
	Email             string `json:"email"`
	PlaceholderMember string `json:"placeholderMemberId"`
}

func id(prefix string) string {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return prefix + "-" + hex.EncodeToString([]byte(time.Now().Format("150405.000000")))
	}
	return prefix + "-" + hex.EncodeToString(raw[:])
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

const (
	invalidLogin    = "Invalid email or password."
	tooManyAttempts = "Too many attempts. Try again later."
)

const sessionLifetime = 7 * 24 * time.Hour

func setSessionCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookie, Value: value, Path: "/", HttpOnly: true,
		Secure: os.Getenv("APP_ENV") != "development", SameSite: http.SameSiteLaxMode,
		MaxAge: maxAge,
	})
}

// validateSignup returns the trimmed name and normalized email, or an error safe to show the user.
func validateSignup(request signupRequest) (name, email string, err error) {
	if email, err = auth.NormalizeEmail(request.Email); err != nil {
		return "", "", err
	}
	name = strings.TrimSpace(request.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", "", errors.New("enter a name up to 100 characters")
	}
	return name, email, nil
}

// storeFailure writes a store error to the client; raw database errors are logged and replaced by a generic message.
func storeFailure(w http.ResponseWriter, status int, err error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		slog.Error("store lookup found no rows", "error", err)
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	case errors.As(err, &pgErr):
		slog.Error("database error", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "request could not be completed"})
	default:
		writeJSON(w, status, map[string]string{"error": err.Error()})
	}
}

func ceremonyFailed(w http.ResponseWriter, err error, message string) {
	if errors.Is(err, auth.ErrTooManyCeremonies) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Too many sign-in attempts in progress. Try again shortly."})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": message})
}

// clientIP returns the address appended by the trusted proxy, since leftmost X-Forwarded-For entries are client-controlled.
// shortcut: assumes exactly one trusted proxy (Traefik) in front; revisit if another proxy layer is added.
func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		return strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:])
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func main() {
	slog.SetDefault(logging.New(os.Getenv("APP_ENV"), os.Stdout))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/payup?sslmode=disable"
	}

	s, err := store.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer s.Close()

	if err := migrate.Run(ctx, s.Pool, "migrations"); err != nil {
		return fmt.Errorf("apply database migrations: %w", err)
	}

	// shortcut: in-memory, resets on restart and not shared across instances; move to Postgres if scaling out.
	loginLimiter := auth.NewLimiter(5, 15*time.Minute)
	signupLimiter := auth.NewLimiter(10, time.Hour)
	magicEmailLimiter := auth.NewLimiter(5, 15*time.Minute)
	magicIPLimiter := auth.NewLimiter(20, 15*time.Minute)

	// signupBlocked counts every account-creation attempt per IP and reports whether the IP is over its limit.
	signupBlocked := func(w http.ResponseWriter, r *http.Request) bool {
		key := "ip:" + clientIP(r)
		if signupLimiter.Blocked(key) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": tooManyAttempts})
			return true
		}
		signupLimiter.Fail(key)
		return false
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(requestLogger(slog.Default()))
	r.Use(middleware.Recoverer)
	allowedOrigins := strings.Fields(os.Getenv("ALLOWED_ORIGINS"))
	if len(allowedOrigins) == 0 {
		allowedOrigins = []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	}
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Pool.Ping(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
	})
	r.Get("/api/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		spec, err := os.ReadFile("openapi.yaml")
		if err != nil {
			slog.Error("could not load API specification", "error", err)
			http.Error(w, "API specification is unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		_, _ = w.Write(spec)
	})
	r.Get("/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>PayUp API Reference</title><style>body{margin:0}</style></head><body><div id="app"></div><script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.88.0" integrity="sha384-EqxZbpc6fWzLoOtNJjm24j61zNQ6Rx5036TDFn84mI+ScgpUOYBghjuYMGddOviy" crossorigin="anonymous"></script><script>Scalar.createApiReference("#app", { url: "/api/openapi.yaml" })</script></body></html>`)
	})

	r.Post("/api/v1/auth/magic-links", func(w http.ResponseWriter, r *http.Request) {
		var request magicLinkRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		email, err := auth.NormalizeEmail(request.Email)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		emailKey, ipKey := "email:"+email, "ip:"+clientIP(r)
		if magicEmailLimiter.Blocked(emailKey) || magicIPLimiter.Blocked(ipKey) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": tooManyAttempts})
			return
		}
		magicEmailLimiter.Fail(emailKey)
		magicIPLimiter.Fail(ipKey)
		token, tokenHash, err := auth.NewToken()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create sign-in link"})
			return
		}
		_, err = s.RequestMagicLink(r.Context(), email, tokenHash, time.Now().Add(15*time.Minute))
		if err != nil {
			slog.Error("could not save sign-in link", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create sign-in link"})
			return
		}
		baseURL := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
		if baseURL == "" {
			baseURL = "http://localhost:5173"
		}
		returnTo := request.ReturnTo
		if !strings.HasPrefix(returnTo, "/") || strings.HasPrefix(returnTo, "//") || strings.ContainsAny(returnTo, "\r\n\\") {
			returnTo = "/"
		}
		linkQuery := url.Values{"token": []string{token}, "next": []string{returnTo}}
		link := baseURL + "/login?" + linkQuery.Encode()
		if os.Getenv("APP_ENV") == "development" {
			writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "developmentLink": link})
			return
		}
		if err := auth.SendMagicLink(email, link); err != nil {
			slog.Error("could not send sign-in link", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "sign-in email is temporarily unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
	})
	r.Post("/api/v1/auth/verify", func(w http.ResponseWriter, r *http.Request) {
		var request verifyMagicLinkRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Token == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid or expired sign-in link"})
			return
		}
		session, sessionHash, err := auth.NewToken()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
			return
		}
		_, credentialsReset, err := s.ConsumeMagicLink(r.Context(), auth.HashToken(request.Token), sessionHash, time.Now().Add(sessionLifetime))
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired sign-in link"})
			return
		}
		setSessionCookie(w, session, int(sessionLifetime.Seconds()))
		writeJSON(w, http.StatusOK, map[string]any{"status": "authenticated", "credentialsReset": credentialsReset})
	})
	r.Post("/api/v1/auth/signup", func(w http.ResponseWriter, r *http.Request) {
		if signupBlocked(w, r) {
			return
		}
		var request signupRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		name, email, err := validateSignup(request)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := auth.ValidatePassword(request.Password); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		passwordHash, err := auth.HashPassword(request.Password)
		session, sessionHash, tokenErr := auth.NewToken()
		if err != nil || tokenErr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create account"})
			return
		}
		account, err := s.CreateAccountWithPassword(r.Context(), id("account"), name, email, passwordHash, sessionHash, time.Now().Add(sessionLifetime))
		if errors.Is(err, store.ErrEmailTaken) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "An account with this email already exists. Sign in instead."})
			return
		}
		if err != nil {
			slog.Error("could not create account", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create account"})
			return
		}
		setSessionCookie(w, session, int(sessionLifetime.Seconds()))
		writeJSON(w, http.StatusCreated, account)
	})
	wa, err := auth.NewWebAuthn()
	if err != nil {
		slog.Error("invalid WebAuthn configuration", "error", err)
		os.Exit(1)
	}
	ceremonies := auth.NewCeremonies()
	startSession := func(w http.ResponseWriter, r *http.Request, accountID string) bool {
		session, sessionHash, err := auth.NewToken()
		if err == nil {
			err = s.CreateSession(r.Context(), accountID, sessionHash, time.Now().Add(sessionLifetime))
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
			return false
		}
		setSessionCookie(w, session, int(sessionLifetime.Seconds()))
		return true
	}
	passkeyName := func() string { return "Passkey added " + time.Now().Format("2 Jan 2006") }

	r.Post("/api/v1/auth/passkeys/signup/begin", func(w http.ResponseWriter, r *http.Request) {
		if signupBlocked(w, r) {
			return
		}
		var request signupRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		name, email, err := validateSignup(request)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if _, _, err := s.AccountWithPasswordHash(r.Context(), email); err == nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "An account with this email already exists. Sign in instead."})
			return
		}
		accountID := id("account")
		user := auth.PasskeyUser{ID: accountID, Name: name, Email: email}
		options, data, err := wa.BeginRegistration(user, webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not start passkey signup"})
			return
		}
		ceremony, err := ceremonies.Put(auth.Ceremony{Session: *data, AccountID: accountID, Name: name, Email: email})
		if err != nil {
			ceremonyFailed(w, err, "could not start passkey signup")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ceremonyId": ceremony, "options": options})
	})
	r.Post("/api/v1/auth/passkeys/signup/finish", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		ceremony, ok := ceremonies.Take(r.URL.Query().Get("ceremony"))
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "passkey request expired, try again"})
			return
		}
		user := auth.PasskeyUser{ID: ceremony.AccountID, Name: ceremony.Name, Email: ceremony.Email}
		credential, err := wa.FinishRegistration(user, ceremony.Session, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not verify passkey"})
			return
		}
		session, sessionHash, err := auth.NewToken()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create account"})
			return
		}
		account, err := s.CreateAccountWithPasskey(r.Context(), ceremony.AccountID, ceremony.Name, ceremony.Email, passkeyName(), *credential, sessionHash, time.Now().Add(sessionLifetime))
		if errors.Is(err, store.ErrEmailTaken) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "An account with this email already exists. Sign in instead."})
			return
		}
		if err != nil {
			slog.Error("could not create account", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create account"})
			return
		}
		setSessionCookie(w, session, int(sessionLifetime.Seconds()))
		writeJSON(w, http.StatusCreated, account)
	})
	r.Post("/api/v1/auth/passkeys/login/begin", func(w http.ResponseWriter, r *http.Request) {
		options, data, err := wa.BeginDiscoverableLogin()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not start passkey sign-in"})
			return
		}
		ceremony, err := ceremonies.Put(auth.Ceremony{Session: *data})
		if err != nil {
			ceremonyFailed(w, err, "could not start passkey sign-in")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ceremonyId": ceremony, "options": options})
	})
	r.Post("/api/v1/auth/passkeys/login/finish", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		ceremony, ok := ceremonies.Take(r.URL.Query().Get("ceremony"))
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "passkey request expired, try again"})
			return
		}
		user, credential, err := wa.FinishPasskeyLogin(func(_, userHandle []byte) (webauthn.User, error) {
			account, err := s.GetAccount(r.Context(), string(userHandle))
			if err != nil {
				return nil, err
			}
			credentials, err := s.PasskeyCredentials(r.Context(), account.ID)
			return auth.PasskeyUser{ID: account.ID, Name: account.Name, Email: account.Email, Credentials: credentials}, err
		}, ceremony.Session, r)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Passkey sign-in failed."})
			return
		}
		if err := s.TouchPasskey(r.Context(), *credential); err != nil {
			slog.Error("could not update passkey", "error", err)
		}
		if !startSession(w, r, string(user.WebAuthnID())) {
			return
		}
		account, err := s.GetAccount(r.Context(), string(user.WebAuthnID()))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load account"})
			return
		}
		writeJSON(w, http.StatusOK, account)
	})
	r.Post("/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var request loginRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		email, err := auth.NormalizeEmail(request.Email)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": invalidLogin})
			return
		}
		emailKey, ipKey := "email:"+email, "ip:"+clientIP(r)
		if loginLimiter.Blocked(emailKey, ipKey) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": tooManyAttempts})
			return
		}
		account, hash, err := s.AccountWithPasswordHash(r.Context(), email)
		ok, rehash := false, false
		if err == nil && hash != "" {
			ok, rehash = auth.VerifyPassword(request.Password, hash)
		} else {
			auth.DummyVerify(request.Password)
		}
		if !ok {
			loginLimiter.Fail(emailKey, ipKey)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": invalidLogin})
			return
		}
		loginLimiter.Reset(emailKey)
		if rehash {
			if newHash, err := auth.HashPassword(request.Password); err == nil {
				if err := s.SetPassword(r.Context(), account.ID, newHash, ""); err != nil {
					slog.Error("could not upgrade password hash", "error", err)
				}
			}
		}
		if !startSession(w, r, account.ID) {
			return
		}
		writeJSON(w, http.StatusOK, account)
	})
	r.Post("/api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(auth.SessionCookie); err == nil {
			if err := s.RevokeSession(r.Context(), auth.HashToken(cookie.Value)); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not end session"})
				return
			}
		}
		setSessionCookie(w, "", -1)
		writeJSON(w, http.StatusOK, map[string]string{"status": "signed_out"})
	})

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireSession(s))
		r.Get("/api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
			account, ok := auth.CurrentAccount(r.Context())
			if !ok {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
				return
			}
			writeJSON(w, http.StatusOK, account)
		})
		r.Get("/api/v1/auth/passkeys", func(w http.ResponseWriter, r *http.Request) {
			account, _ := auth.CurrentAccount(r.Context())
			passkeys, err := s.ListPasskeys(r.Context(), account.ID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load passkeys"})
				return
			}
			writeJSON(w, http.StatusOK, passkeys)
		})
		r.Post("/api/v1/auth/passkeys/register/begin", func(w http.ResponseWriter, r *http.Request) {
			account, _ := auth.CurrentAccount(r.Context())
			credentials, err := s.PasskeyCredentials(r.Context(), account.ID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not start passkey registration"})
				return
			}
			exclusions := make([]protocol.CredentialDescriptor, 0, len(credentials))
			for i := range credentials {
				exclusions = append(exclusions, credentials[i].Descriptor())
			}
			user := auth.PasskeyUser{ID: account.ID, Name: account.Name, Email: account.Email, Credentials: credentials}
			options, data, err := wa.BeginRegistration(user, webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired), webauthn.WithExclusions(exclusions))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not start passkey registration"})
				return
			}
			ceremony, err := ceremonies.Put(auth.Ceremony{Session: *data, AccountID: account.ID})
			if err != nil {
				ceremonyFailed(w, err, "could not start passkey registration")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ceremonyId": ceremony, "options": options})
		})
		r.Post("/api/v1/auth/passkeys/register/finish", func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			account, _ := auth.CurrentAccount(r.Context())
			ceremony, ok := ceremonies.Take(r.URL.Query().Get("ceremony"))
			if !ok || ceremony.AccountID != account.ID {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "passkey request expired, try again"})
				return
			}
			credentials, err := s.PasskeyCredentials(r.Context(), account.ID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save passkey"})
				return
			}
			user := auth.PasskeyUser{ID: account.ID, Name: account.Name, Email: account.Email, Credentials: credentials}
			credential, err := wa.FinishRegistration(user, ceremony.Session, r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not verify passkey"})
				return
			}
			if err := s.AddPasskey(r.Context(), account.ID, passkeyName(), *credential); err != nil {
				slog.Error("could not save passkey", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save passkey"})
				return
			}
			writeJSON(w, http.StatusCreated, map[string]string{"status": "passkey_added"})
		})
		r.Delete("/api/v1/auth/passkeys/{passkeyID}", func(w http.ResponseWriter, r *http.Request) {
			account, _ := auth.CurrentAccount(r.Context())
			deleted, err := s.DeletePasskey(r.Context(), account.ID, chi.URLParam(r, "passkeyID"))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not remove passkey"})
				return
			}
			if !deleted {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "passkey not found"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		})
		r.Put("/api/v1/auth/password", func(w http.ResponseWriter, r *http.Request) {
			var request setPasswordRequest
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			account, _ := auth.CurrentAccount(r.Context())
			if err := auth.ValidatePassword(request.NewPassword); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			current, err := s.PasswordHash(r.Context(), account.ID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not change password"})
				return
			}
			if current != "" {
				emailKey, ipKey := "email:"+account.Email, "ip:"+clientIP(r)
				if loginLimiter.Blocked(emailKey, ipKey) {
					writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": tooManyAttempts})
					return
				}
				if ok, _ := auth.VerifyPassword(request.CurrentPassword, current); !ok {
					loginLimiter.Fail(emailKey, ipKey)
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Current password is incorrect."})
					return
				}
				loginLimiter.Reset(emailKey)
			}
			newHash, err := auth.HashPassword(request.NewPassword)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not change password"})
				return
			}
			cookie, _ := r.Cookie(auth.SessionCookie)
			if err := s.SetPassword(r.Context(), account.ID, newHash, auth.HashToken(cookie.Value)); err != nil {
				slog.Error("could not change password", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not change password"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "password_set"})
		})
		r.Post("/api/v1/invites/{token}/accept", func(w http.ResponseWriter, r *http.Request) {
			account, _ := auth.CurrentAccount(r.Context())
			group, err := s.AcceptInvite(r.Context(), auth.HashToken(chi.URLParam(r, "token")), account, id("member"))
			if err != nil {
				storeFailure(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, group)
		})
		r.Get("/api/v1/groups", func(w http.ResponseWriter, r *http.Request) {
			account, _ := auth.CurrentAccount(r.Context())
			groups, err := s.ListGroups(r.Context(), account.ID)
			if err != nil {
				slog.Error("could not load groups", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load groups"})
				return
			}
			writeJSON(w, http.StatusOK, groups)
		})
		r.Post("/api/v1/groups", func(w http.ResponseWriter, r *http.Request) {
			var request createGroupRequest
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			groupID := id("group")
			account, _ := auth.CurrentAccount(r.Context())
			group, err := s.CreateGroup(r.Context(), groupID, request.Name, request.Currency, id("member"), account.ID, account.Name, request.MemberNames)
			if err != nil {
				storeFailure(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusCreated, group)
		})
	})

	// shortcut: in-memory per-process caps; OCR and the VLM are CPU-heavy, so scans are limited globally and per account.
	scanSlots := make(chan struct{}, 2)
	scanLimiter := auth.NewLimiter(20, time.Hour)
	receiptScanner := &receipt.Extractor{OllamaURL: os.Getenv("OLLAMA_URL"), Model: os.Getenv("OLLAMA_MODEL")}
	r.Route("/api/v1/groups/{groupID}", func(r chi.Router) {
		r.Use(auth.RequireSession(s))
		r.Use(requireGroupMember(s))
		r.Patch("/currency", func(w http.ResponseWriter, r *http.Request) {
			var request updateGroupCurrencyRequest
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			account, _ := auth.CurrentAccount(r.Context())
			memberID, err := s.MemberIDForAccountGroup(r.Context(), chi.URLParam(r, "groupID"), account.ID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group member not found"})
				return
			}
			code, err := s.UpdateGroupCurrency(r.Context(), chi.URLParam(r, "groupID"), memberID, request.Currency)
			if err != nil {
				switch {
				case errors.Is(err, store.ErrInvalidCurrency), errors.Is(err, store.ErrCurrencyScaleMismatch):
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				case errors.Is(err, store.ErrNotGroupOwner):
					writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
				case errors.Is(err, store.ErrGroupNotFound):
					writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
				default:
					slog.Error("could not update group currency", "error", err, "group_id", chi.URLParam(r, "groupID"))
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not update group currency"})
				}
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"currency": code})
		})
		r.Delete("/", func(w http.ResponseWriter, r *http.Request) {
			account, _ := auth.CurrentAccount(r.Context())
			memberID, err := s.MemberIDForAccountGroup(r.Context(), chi.URLParam(r, "groupID"), account.ID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group member not found"})
				return
			}
			err = s.DeleteGroup(r.Context(), chi.URLParam(r, "groupID"), memberID)
			if err != nil {
				switch {
				case errors.Is(err, store.ErrNotGroupOwner):
					writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
				case errors.Is(err, store.ErrGroupNotFound):
					writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
				default:
					slog.Error("could not delete group", "error", err, "group_id", chi.URLParam(r, "groupID"))
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete group"})
				}
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		})
		r.Post("/expenses", func(w http.ResponseWriter, r *http.Request) {
			groupID := chi.URLParam(r, "groupID")
			var request createExpenseRequest
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			if request.ExpenseDate == "" {
				request.ExpenseDate = time.Now().Format(time.DateOnly)
			}
			if request.SplitMethod == "" {
				request.SplitMethod = "equal"
			}
			account, _ := auth.CurrentAccount(r.Context())
			memberID, err := s.MemberIDForAccountGroup(r.Context(), groupID, account.ID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group member not found"})
				return
			}
			expense, err := s.CreateExpense(
				r.Context(), id("expense"), groupID, request.Description, request.ExpenseDate,
				memberID, request.AmountMinor, request.Payers, request.ParticipantIDs,
				request.SplitMethod, request.ExactShares, request.Percentages, request.Items,
			)
			if err != nil {
				storeFailure(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusCreated, expense)
		})
		r.Put("/expenses/{expenseID}", func(w http.ResponseWriter, r *http.Request) {
			groupID := chi.URLParam(r, "groupID")
			expenseID := chi.URLParam(r, "expenseID")
			var request createExpenseRequest
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			if request.SplitMethod == "" {
				request.SplitMethod = "equal"
			}
			account, _ := auth.CurrentAccount(r.Context())
			memberID, err := s.MemberIDForAccountGroup(r.Context(), groupID, account.ID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group member not found"})
				return
			}
			expense, err := s.UpdateExpense(
				r.Context(), expenseID, groupID, memberID, request.Version, request.Description,
				request.ExpenseDate, request.AmountMinor, request.Payers, request.ParticipantIDs,
				request.SplitMethod, request.ExactShares, request.Percentages, request.Items,
			)
			if err != nil {
				storeFailure(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, http.StatusOK, expense)
		})
		r.Get("/expenses", func(w http.ResponseWriter, r *http.Request) {
			expenses, err := s.ListExpenses(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				slog.Error("could not load expenses", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load expenses"})
				return
			}
			writeJSON(w, http.StatusOK, expenses)
		})
		r.Get("/balances", func(w http.ResponseWriter, r *http.Request) {
			balances, err := s.Balances(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				slog.Error("could not load balances", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load balances"})
				return
			}
			writeJSON(w, http.StatusOK, balances)
		})
		r.Get("/reimbursements", func(w http.ResponseWriter, r *http.Request) {
			balances, err := s.Balances(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				slog.Error("could not load balances", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load balances"})
				return
			}
			plan := domain.ReimbursementPlan(balances)
			writeJSON(w, http.StatusOK, plan)
		})
		r.Post("/settlements", func(w http.ResponseWriter, r *http.Request) {
			var request createSettlementRequest
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			account, _ := auth.CurrentAccount(r.Context())
			memberID, err := s.MemberIDForAccountGroup(r.Context(), chi.URLParam(r, "groupID"), account.ID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group member not found"})
				return
			}
			err = s.CreateSettlement(
				r.Context(), id("settlement"), chi.URLParam(r, "groupID"), memberID,
				request.FromMemberID, request.ToMemberID, request.MinorUnits,
			)
			if err != nil {
				storeFailure(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]string{"status": "recorded"})
		})
		r.Post("/invites", func(w http.ResponseWriter, r *http.Request) {
			var request createInviteRequest
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			email := ""
			if strings.TrimSpace(request.Email) != "" {
				var err error
				email, err = auth.NormalizeEmail(request.Email)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
					return
				}
			}
			account, _ := auth.CurrentAccount(r.Context())
			memberID, err := s.MemberIDForAccountGroup(r.Context(), chi.URLParam(r, "groupID"), account.ID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group member not found"})
				return
			}
			token, tokenHash, err := auth.NewToken()
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create invitation"})
				return
			}
			if err := s.CreateInvite(r.Context(), chi.URLParam(r, "groupID"), memberID, tokenHash, email, request.PlaceholderMember, time.Now().Add(7*24*time.Hour)); err != nil {
				storeFailure(w, http.StatusBadRequest, err)
				return
			}
			baseURL := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
			if baseURL == "" {
				baseURL = "http://localhost:5173"
			}
			writeJSON(w, http.StatusCreated, map[string]string{"inviteUrl": baseURL + "/invite/" + url.PathEscape(token)})
		})
		r.Post("/receipt-drafts", func(w http.ResponseWriter, r *http.Request) {
			scanner, _ := auth.CurrentAccount(r.Context())
			if scanLimiter.Blocked(scanner.ID) {
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Too many receipt scans. Try again later."})
				return
			}
			scanLimiter.Fail(scanner.ID)
			select {
			case scanSlots <- struct{}{}:
				defer func() { <-scanSlots }()
			default:
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "The receipt scanner is busy. Try again in a minute."})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 8<<20+1)
			file, header, err := r.FormFile("receipt")
			if err != nil {
				var sizeError *http.MaxBytesError
				if errors.As(err, &sizeError) {
					writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "receipt image must be 8 MB or smaller"})
					return
				}
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "choose a receipt image to upload"})
				return
			}
			defer file.Close()
			imageData, err := io.ReadAll(io.LimitReader(file, 8<<20+1))
			if err != nil || len(imageData) > 8<<20 {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "receipt image must be 8 MB or smaller"})
				return
			}
			groupID := chi.URLParam(r, "groupID")
			currencyCode, err := s.CurrencyForGroup(r.Context(), groupID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group not found"})
				return
			}
			// Covers the VLM attempt (up to 2 minutes) plus the Tesseract fallback.
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
			defer cancel()
			result, err := receiptScanner.Extract(ctx, imageData, currencyCode)
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			account, _ := auth.CurrentAccount(r.Context())
			memberID, err := s.MemberIDForAccountGroup(r.Context(), groupID, account.ID)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group member not found"})
				return
			}
			items := make([]store.ReceiptItemSuggestion, len(result.Items))
			for i, item := range result.Items {
				items[i] = store.ReceiptItemSuggestion{Description: item.Description, AmountMinor: item.AmountMinor}
			}
			draft := store.ReceiptDraft{
				ID: id("receipt"), FileName: filepath.Base(header.Filename), OCRText: result.Text,
				Engine: result.Engine, DetectedCurrency: result.DetectedCurrency,
				SuggestedDescription: result.SuggestedDescription, SuggestedAmountMinor: result.SuggestedAmountMinor,
				Items: items, Status: "review",
			}
			if err := s.SaveReceiptDraft(r.Context(), draft, groupID, memberID); err != nil {
				slog.Error("could not save receipt draft", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save receipt draft"})
				return
			}
			writeJSON(w, http.StatusCreated, draft)
		})
		r.Get("/receipt-drafts", func(w http.ResponseWriter, r *http.Request) {
			drafts, err := s.ListReceiptDrafts(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load receipt drafts"})
				return
			}
			writeJSON(w, http.StatusOK, drafts)
		})
		r.Delete("/receipt-drafts/{draftID}", func(w http.ResponseWriter, r *http.Request) {
			filePath, err := s.DeleteReceiptDraft(r.Context(), chi.URLParam(r, "groupID"), chi.URLParam(r, "draftID"))
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "receipt draft not found"})
				return
			}
			if err != nil {
				slog.Error("could not delete receipt draft", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete receipt draft"})
				return
			}
			if filePath != "" {
				if err := os.Remove(filePath); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Error("could not remove receipt image", "path", filePath, "error", err)
				}
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		})
		r.Post("/receipt-drafts/{draftID}/used", func(w http.ResponseWriter, r *http.Request) {
			if err := s.MarkReceiptDraftUsed(r.Context(), chi.URLParam(r, "groupID"), chi.URLParam(r, "draftID")); err != nil {
				storeFailure(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "used"})
		})
		r.Get("/settlements", func(w http.ResponseWriter, r *http.Request) {
			settlements, err := s.ListSettlements(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				slog.Error("could not load settlements", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load settlements"})
				return
			}
			writeJSON(w, http.StatusOK, settlements)
		})
	})

	addr := ":" + os.Getenv("PORT")
	if os.Getenv("PORT") == "" {
		addr = ":8080"
	}
	slog.Info("PayUp API listening", "address", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		return fmt.Errorf("serve API: %w", err)
	}
	return nil
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(wrapped, r)

			status := wrapped.Status()
			if status == 0 {
				status = http.StatusOK
			}
			attrs := []any{
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"bytes", wrapped.BytesWritten(),
				"duration_ms", float64(time.Since(started).Microseconds()) / 1000,
			}
			switch {
			case status >= http.StatusInternalServerError:
				logger.Error("http request", attrs...)
			case status >= http.StatusBadRequest:
				logger.Warn("http request", attrs...)
			default:
				logger.Info("http request", attrs...)
			}
		})
	}
}

func requireGroupMember(s *store.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			account, ok := auth.CurrentAccount(r.Context())
			if !ok {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
				return
			}
			member, err := s.IsGroupMember(r.Context(), chi.URLParam(r, "groupID"), account.ID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not verify group access"})
				return
			}
			if !member {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "group not found"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
