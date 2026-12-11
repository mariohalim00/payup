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
| `OLLAMA_URL` | `http://ollama:11434` (compose) | Ollama base URL for the backend. Empty skips the model and uses Tesseract only. |
| `OLLAMA_MODEL` | `qwen2.5vl:3b` | Vision model tag to pull and use. |

If Ollama is unreachable, times out (2 minutes), or returns unusable output, the backend falls back to Tesseract OCR (English, Japanese, Simplified and Traditional Chinese data are bundled in the backend image) and marks the draft as a basic scan. All suggestions stay editable before an expense is recorded.
