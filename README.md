# PayUp

Mobile-first shared-expense app for groups, trips, and households.

## Run locally

```bash
docker compose up --build
```

Open `http://localhost:8081`.

## Development

```bash
cd backend
go test ./...
go run ./cmd/server
```

```bash
cd frontend
bun install
bun run dev
```
