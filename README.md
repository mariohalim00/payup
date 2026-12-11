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
