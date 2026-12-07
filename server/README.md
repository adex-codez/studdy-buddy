# Go Backend

Go backend starter using Gin, PostgreSQL, sqlc, Air, and Goose.

## Prerequisites

- Go 1.25 or newer
- PostgreSQL 16 or newer, running locally

## Setup

1. Copy the environment template:

   PowerShell:

   ```powershell
   Copy-Item .env.example .env
   ```

   macOS/Linux:

   ```sh
   cp .env.example .env
   ```

2. Start PostgreSQL and create the database and user expected by `.env.example`:

   ```sql
   CREATE USER app WITH PASSWORD 'app';
   CREATE DATABASE app OWNER app;
   ```

   Run these statements as a PostgreSQL administrator, or update `DATABASE_URL` in `.env` to use an existing database.

3. Download and verify Go dependencies:

   ```sh
   go mod tidy
   go test ./...
   ```

4. Run backend tasks through the PowerShell task dispatcher:

   PowerShell:

   ```powershell
   .\task.ps1 dev
   ```

   macOS/Linux:

   ```sh
   ./scripts/run.sh
   ```

The API listens on `http://localhost:8080` by default. The process handles `SIGINT` and `SIGTERM` and drains active HTTP requests before exiting. Startup and shutdown use a 10-second timeout by default.

## Server structure

Feature code is grouped by feature, with separate handler, service, and repository packages:

```text
cmd/server                 application composition and process lifecycle
internal/auth/handler     HTTP transport for sign-up, sign-in, session, OAuth
internal/auth/service     auth use cases: sign-up, sign-in, sessions, identity linking
internal/auth/repository  auth persistence interface and PostgreSQL adapter
internal/auth/oauth       Google and Apple OIDC clients, PKCE, Apple client secret
internal/auth/storefake   in-memory store used by service and handler tests
internal/book             book and section domain types
internal/book/handler     HTTP transport for uploading and reading books
internal/book/service     book use cases: idempotent upload, listing, reading
internal/book/repository  book persistence interface and PostgreSQL adapter
internal/book/parse       PDF and EPUB section extraction
internal/book/storefake   in-memory store used by service and handler tests
internal/health/handler   HTTP transport and response mapping for health checks
internal/health/service   health check behavior
internal/health/repository persistence interface and PostgreSQL adapter for health checks
internal/service          shared application errors
internal/database      database connection setup and generated SQL code
internal/logging       structured logger construction from environment
internal/requestid     per-request correlation ID carried in context
internal/router        route registration and middleware setup
```

Within a feature, dependencies flow from handler to service to repository. The composition point wires concrete adapters together, which keeps HTTP code independent of PostgreSQL and makes each layer replaceable in tests. Shared application errors live in `internal/service`.

## Auth

Auth uses server-side sessions, not JWT app tokens. Sign-up and sign-in create a
session row and set an opaque `HttpOnly` cookie. The cookie holds 32 random
bytes as base64url; only its SHA-256 digest is stored in `sessions.token_hash`.
Sessions last `SESSION_TTL` (default 30 days) and are deleted on sign-out.

Endpoints under `/api/auth`:

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/signup` | Create an account with email and password. |
| `POST` | `/login` | Sign in with email and password. |
| `POST` | `/logout` | Delete the current session and clear the cookie. |
| `GET` | `/session` | Return the signed-in user, or `401 unauthorized`. |
| `GET` | `/providers` | Report which social providers are configured. |
| `GET` | `/oauth/:provider/start` | Begin Google or Apple sign-in. |
| `GET`/`POST` | `/oauth/:provider/callback` | Finish sign-in; Apple uses `form_post`. |

Passwords use Argon2id in PHC format. Social sign-in uses OpenID Connect with
authorization code + PKCE + nonce + a state cookie, and the ID token is
verified against the provider's keys. Apple's client secret is an ES256 JWT
signed with the configured `.p8` key. A social identity is keyed by
`(provider, subject)`. It auto-links to an existing account only when that
account's email is already verified, so a password sign-up cannot be claimed by
pre-registering an address.

### Configuration

Copy `.env.example` to `.env` and set:

| Variable | Purpose |
| --- | --- |
| `WEB_APP_URL` | Public web origin; OAuth errors redirect here. |
| `PUBLIC_API_URL` | Browser-facing origin that serves `/api`; OAuth redirect URLs derive from it. |
| `SESSION_TTL` | Session lifetime, for example `720h`. |
| `SESSION_COOKIE_SECURE` | Set `true` behind HTTPS. Required for Apple. |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | Google OAuth client. Leave empty to disable. |
| `APPLE_CLIENT_ID`, `APPLE_TEAM_ID`, `APPLE_KEY_ID`, `APPLE_PRIVATE_KEY` | Apple Services ID and signing key. Leave empty to disable. |

`PUBLIC_API_URL` defaults to `WEB_APP_URL`. In development the Vite server
proxies `/api` to this server, so the browser-facing origin is
`http://localhost:3000`, not `8080`. Register this callback URL with each
provider:

```text
http://localhost:3000/api/auth/oauth/google/callback
http://localhost:3000/api/auth/oauth/apple/callback
```

Apple sign-in requires HTTPS because its `form_post` callback needs
`SameSite=None`, which browsers reject on plain HTTP. Use a tunnel or a local
TLS proxy to test Apple locally.

### Migration

The auth schema is in `db/migrations/00001_create_auth.sql` and creates `users`,
`sessions`, and `oauth_accounts`. Apply it before starting the API:

```powershell
.\task.ps1 migrate-up
```

## Books

A signed-in user uploads a PDF or EPUB. The server extracts the book's
sections, stores the book, its original file, and its sections, and leaves the
book in `pending_review`. Every route requires a session; `POST` also requires
a same-origin request.

Endpoints under `/api/books`:

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/` | Upload a book as multipart field `file`. Returns `201` with `{book, sections}`, or `200` with the existing book when this user already uploaded the same file. |
| `GET` | `/` | List the user's books, newest first, as `{books}`. |
| `GET` | `/:id` | Return one of the user's books as `{book, sections}`, or `404 book_not_found`. |

Sections carry their position, depth, title, PDF page range, a short
whitespace-collapsed `snippet`, and the `characters` count of their text. The
full text is not returned yet.

Limits and errors:

- The request body is capped at 50 MiB; a larger one returns `413 book_too_large`.
- Only PDF and EPUB are accepted; anything else returns `415 unsupported_book_format`.
- A PDF or EPUB that cannot be read returns `422 book_unreadable`.
- An upload may take up to 2 minutes; the server's 15-second timeouts are extended for that request.
- Re-uploading is idempotent: books are keyed by the SHA-256 of the file per user, so a retry or a concurrent duplicate returns the same book.

The schema is in `db/migrations/00002_create_books.sql` and creates `books`,
`book_files`, and `book_sections`.

## Health check

```sh
curl http://localhost:8080/health
```

Expected response:

```json
{"success":true,"data":{"status":"ok"}}
```

`/health` checks that the process is running. `/ready` checks PostgreSQL and returns HTTP `503` if the application cannot reach it.

If a `ServerConfig` is constructed without timeout values, the server falls back to a 10-second shutdown timeout. The application entrypoint also restores the 10-second startup timeout before connecting to PostgreSQL.

## Logging

The server writes one structured line per event to stdout. Three environment variables control the output:

| Variable | Values | Default | Purpose |
| --- | --- | --- | --- |
| `LOG_LEVEL` | `debug`, `info`, `warn`, `error` | `info` | Minimum severity to emit. |
| `LOG_FORMAT` | `json`, `text` | `json` | Use `json` for a log collector and `text` for a terminal. |
| `APP_ENV` | any string | `development` | Recorded on every line as `env`. |

Every line also carries `service` and `version`. If `LOG_LEVEL` or `LOG_FORMAT` is invalid, the server exits and reports the error in a JSON line.

Each request logs one line with `request_id`, `method`, `path`, `client_ip`, `status`, and `duration_ms`. The status sets the level: 5xx logs at error, 4xx at warn, and everything else at info. The response echoes the ID in `X-Request-Id`, and a client can supply its own ID in that header. Successful `/health` and `/ready` probes are not logged. A failing probe is.

A 5xx response logs its cause once as `request failed` with the request ID. A panic logs `panic recovered` with the request fields and a stack trace.

## Tasks

On PowerShell, use `task.ps1` for common development commands:

```powershell
.\task.ps1 build
.\task.ps1 run
.\task.ps1 dev
.\task.ps1 tidy
.\task.ps1 generate
.\task.ps1 migrate-new -Name create_users
.\task.ps1 migrate-up
.\task.ps1 migrate-down
.\task.ps1 migrate-status
```

## Linting

Lint configuration lives in `.golangci.yml`. `.\task.ps1 lint` runs golangci-lint over the module, and `make lint` does the same where GNU Make is available. `.\task.ps1 lint-fix` applies the fixes golangci-lint can make safely. CI runs the same check on every push to `main` and every pull request.

## Migrations for future schema changes

Auth and books require the migrations in `db/migrations`; health checks do not. Add new
Goose files there before running these commands.

PowerShell:

```powershell
   .\task.ps1 migrate-up
   .\task.ps1 migrate-down
   .\task.ps1 migrate-status
```

macOS/Linux:

```sh
./scripts/migrate-up.sh
./scripts/migrate-down.sh
```

```sh
go run ./cmd/migrate up
go run ./cmd/migrate down
```

Migration files belong in `db/migrations` and are executed by Goose. The
directory contains `00001_create_auth.sql` and `00002_create_books.sql`; add
new files for later schema changes.

## sqlc

Application SQL queries belong in `db/queries`, and generated code is written to
`internal/database/generated`. Each feature has its own query file, such as
`db/queries/auth.sql` and `db/queries/books.sql`; the feature's repository
adapter calls the generated methods and maps the rows to domain types.

```sh
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.28.0 generate
```

Run generation after changing a query or the schema, and commit the regenerated
files. The `Makefile` provides equivalent commands where GNU Make is available:
`make run`, `make migrate-up`, `make migrate-down`, and `make sqlc`;
`.\task.ps1 generate` runs sqlc on PowerShell.

## API error codes

`internal/response/codes.go` is the only list of machine-readable error codes. `internal/response/failures.go` maps each code to its HTTP status and default message, and `From` maps service errors to codes. `go test ./...` fails when a code has no failure entry or a failure has no code.

`web/src/lib/api-codes.ts` is generated from `codes.go` by `server/cmd/apicodes`. Run `task.ps1 generate` to refresh it, and `go test ./...` fails when it is stale.
