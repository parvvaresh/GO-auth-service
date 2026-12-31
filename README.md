# GO Auth Service

Minimal Go authentication service with OTP-based registration, login, JWT auth, and profile endpoints.

## Prerequisites

- Go 1.24+
- PostgreSQL

## Environment

Copy `.env.example` to `.env` and fill it in. `.env` is ignored by git.

- `PORT` (default `8080`)
- `DB_URL` (required, PostgreSQL connection string)
- `JWT_SECRET` (required, e.g. from `openssl rand -hex 32`)
- `POSTGRES_PASSWORD` (Docker Compose only, must match the password in `DB_URL`)

On Kubernetes, put `DB_URL` and `JWT_SECRET` in a `Secret` and load it with `envFrom`.

## Run

`DB_URL` in `.env` must point to `localhost` when the app runs outside Docker.

```bash
set -a; source .env; set +a
go run ./cmd
```

## Database

`migrations/migrations.sql` is the full schema for a new database; Docker Compose applies it on first start.
For a database created before the OTP limits were added, run `migrations/002_otp_limits.sql` once.

## Test

```bash
go test ./...
```

The repository tests need PostgreSQL and are skipped unless `TEST_DATABASE_URL` is set.
They work in a temporary schema and drop it afterwards.

## Docker

```bash
docker compose up --build
```

## Main Endpoints

- `POST /api/auth/send-otp`
- `POST /api/auth/register`
- `POST /api/auth/login`
- `GET /api/profile/me` (requires Bearer token)
- `PUT /api/profile/me` (requires Bearer token)

Phone numbers are stored as E.164: `09121234567` and `+989121234567` are the same user.

Errors are returned as `{"error": "..."}` with status `400` (invalid input or OTP), `401` (credentials or token),
`404` (no profile), `409` (phone or username taken), `429` (OTP limit: one per minute, five per hour) or `500`.
