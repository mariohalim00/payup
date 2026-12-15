# PayUp

Mobile-first shared-expense app for groups, trips, and households.

## Run locally

```bash
docker compose up --build
```

Open `http://localhost:8081`.

## Development

With PostgreSQL available at `localhost:5432`, install the pinned tools and run each task in its own terminal:

```bash
mise install
mise run migrate
mise run backend
```

```bash
mise run frontend
```

The backend runs with Air hot reload. The frontend is available at `http://localhost:5173` and the API at `http://localhost:8080`. Run `mise run test` for the frontend build and backend tests.

The mise tasks use `postgres:postgres@localhost:5432/payup`; Docker Compose publishes its separate PostgreSQL service on `localhost:5433` by default.

## Receipt scanning

Receipts in any language are read by a small self-hosted vision-language model served by [Ollama](https://ollama.com). Docker Compose starts the `ollama` service and pulls the model once into the `ollama-models` volume (about 3.2 GB for the default; first start waits for the download). The service is not published to the host. A CPU-only host takes tens of seconds per receipt and needs roughly 6 GB of free RAM for `qwen2.5vl:3b`.

| Variable | Default | Purpose |
| --- | --- | --- |
| `OLLAMA_URL` | `http://host.docker.internal:11434` (compose) | Ollama base URL for the backend. Empty skips the model and uses Tesseract only. |
| `OLLAMA_MODEL` | `qwen3.5:2b` (compose) | Vision model tag to pull and use. |

If Ollama is unreachable, times out (2 minutes), or returns unusable output, the backend falls back to Tesseract OCR (English, Japanese, Simplified and Traditional Chinese data are bundled in the backend image) and marks the draft as a basic scan. All suggestions stay editable before an expense is recorded.

## Sign-in and email verification

Accounts can sign in with a passkey, a password (15-128 characters, argon2id), or an emailed one-time link. Passkeys need `APP_BASE_URL` to match the address users open in the browser: its hostname is the WebAuthn relying party ID and its origin is the only allowed origin (default `http://localhost:5173`).

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_BASE_URL` | `http://localhost:8081` (compose) | Public frontend URL used in sign-in links and as the passkey relying party. |
| `ALLOWED_ORIGINS` | localhost origins (compose) | Browser origins allowed to call the API with cookies. |

- Password and passkey sign-ups create **unverified** accounts. Using an emailed link verifies the email. If the account was unverified, that also removes its password and passkeys and signs out every earlier session, so someone who signed up with an email they do not own cannot keep access.
- Email-bound invitations can only be accepted by an account with the matching, verified email.
- Login is limited to 5 failed attempts per email and per client IP in 15 minutes (in memory; resets on restart and is not shared across instances). Passkey ceremonies are also held in memory for 5 minutes.
- Locked out? An operator can issue a one-time sign-in link (15 minutes) for an account:

```sh
docker compose exec backend /app/admin reset-password user@example.com
```

It uses `DATABASE_URL` and `APP_BASE_URL` and prints the link.
