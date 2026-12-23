# Addis Eats API — CodeOps Module 4 (Days 51–71)

## 1. What this is

A Go HTTP API for a small Addis Ababa food-ordering service. Customers browse dishes and place orders; restaurants manage their own dishes and move orders through preparation; couriers pick up and deliver assigned orders. The API demonstrates the Module 4 backend topics using a single coherent project.

This submission keeps the supplied Day 51–60 project snapshots under `course_snapshots/Go-Programming-Corrected/`. The integrated implementation is at the repository root. The supplied `go.zip` contained screenshots only; those originals are retained under `evidence/screenshots/`.

## 2. Requirements and scope

- Go 1.23 or newer.
- No third-party Go modules are required.
- Python 3 is used only by the optional load script.
- `curl` and Bash are used by the API smoke and shutdown scripts.

In scope: versioned REST routes, demo authentication, role checks, ownership scoping, validation, consistent response envelopes, middleware, in-memory stores, bounded background jobs, scheduled maintenance hooks, image upload validation, complaint classification fallback, structured logs, and graceful shutdown.

Out of scope by design: payment processing; production user registration and password management; a real external AI provider; durable PostgreSQL persistence; a distributed job queue; multi-instance WebSocket fan-out; a durable transactional outbox; and production malware scanning. Reasons are recorded in `docs/decisions/` and `docs/findings.md`.

## 3. Quick start

From this directory:

```bash
cp .env.example .env
# Set JWT_SECRET to a random value of at least 32 characters.
export JWT_SECRET='replace-this-with-a-random-secret-at-least-32-chars'
export ADDR=':8080'
go run ./cmd/api
```

The server refuses to start if `JWT_SECRET` is missing or shorter than 32 characters. It listens on `http://localhost:8080` by default.

Demo accounts (local development only):

| Role | Phone | Password |
|---|---|---|
| Customer | `+251911111111` | `customer123` |
| Restaurant (`r1`) | `+251922222222` | `restaurant123` |
| Courier | `+251933333333` | `courier123` |

Do not deploy these credentials. They are intentionally simple fixtures for coursework demonstrations.

## 4. Configuration

| Variable | Required | Default | Purpose |
|---|---:|---|---|
| `JWT_SECRET` | Yes | — | HMAC signing secret, minimum 32 characters |
| `ADDR` | No | `:8080` | HTTP listen address |
| `APP_ENV` | No | `development` | Reserved environment label |
| `UPLOAD_DIR` | No | `./uploads` | Local image storage directory |
| `CORS_ORIGINS` | No | empty | Comma-separated allowed origins |
| `WORKERS` | No | `8` | Background worker count |
| `QUEUE_SIZE` | No | `100` | Bounded job queue capacity |
| `AI_ENABLED` | No | `false` | Explicitly records whether an AI provider is configured; no external provider is bundled |

The same variables are listed in `.env.example`. The application does not load `.env` automatically; export the variables in your shell or configure them in your process manager. On Windows PowerShell, use `$env:JWT_SECRET = 'replace-this-with-a-random-secret-at-least-32-characters'`, then run `go run ./cmd/api`.

## 5. API overview

All application responses use `{ "data": ... }` on success or `{ "error": { "code", "message", "fields?" } }` on failure. List endpoints include pagination metadata. Order money is represented as integer santim; the server computes all totals.

| Method | Path | Access | Purpose |
|---|---|---|---|
| GET | `/v1/healthcheck` | Public | Readiness |
| POST | `/v1/auth/login` | Public | Issue access and refresh tokens |
| POST | `/v1/auth/refresh` | Public | Issue a new access token |
| GET | `/v1/dishes` | Public | Filtered, paginated catalogue |
| GET | `/v1/dishes/{id}` | Public | Read one available dish |
| POST | `/v1/dishes` | Restaurant | Create a dish for own restaurant |
| PATCH | `/v1/dishes/{id}` | Restaurant | Update own dish |
| POST | `/v1/dishes/{id}/image` | Restaurant | Upload a JPEG, PNG or WebP image |
| POST | `/v1/orders` | Customer | Place an order |
| GET | `/v1/orders` | Authenticated | List orders scoped by role |
| GET | `/v1/orders/{id}` | Authenticated | Read an order if visible to caller |
| PATCH | `/v1/orders/{id}` | Authenticated | Request a legal status transition |
| GET | `/v1/orders/{id}/stream` | Authenticated | One-shot Server-Sent Event snapshot |
| POST | `/v1/complaints` | Customer | Submit a complaint for background classification |

The Day 71 design names a WebSocket stream. This implementation deliberately uses a one-shot SSE snapshot because the supplied project has no WebSocket dependency or connection hub. It is not represented as a full live WebSocket implementation; see `docs/findings.md`.

## 6. Architecture

- `cmd/api`: HTTP transport, middleware, policy checks, composition root and shutdown.
- `internal/order`: order states, transitions, and store contract.
- `internal/menu`: dish model and store contract.
- `internal/auth`: signed token issue and verification.
- `internal/jobs`: bounded worker pool, retries, panic isolation and scheduler.

`main` constructs the stores, services, worker pool and scheduler once. Domain packages do not import the HTTP layer. In-memory implementations are intentionally behind interfaces or small store boundaries so Module 5 can replace them with PostgreSQL without changing handler contracts.

## 7. Verification and tests

```bash
make verify
```

This runs formatting checks, `go vet`, race-enabled tests and the static audit. With the server running in another terminal:

```bash
make api-test
make load
```

The load script sends 200 health requests with 20 concurrent workers. A 429 is acceptable when the limiter is reached; any 5xx is a failure. Run the shutdown probe separately because it starts and terminates its own server:

```bash
make shutdown
```

The scripts are smoke checks, not a substitute for the Day 70 Postman/Newman suite or a production load test.

## 8. Decisions and known limitations

See `docs/decisions/` for the decisions captured from the supplied Day 51–71 materials. Important limits:

- All stores are in-memory; restart loses orders, complaints and menu changes.
- Demo users and plaintext demo passwords are fixtures, not production identity management.
- Refresh tokens are signed stateless tokens; rotation and revocation are not implemented.
- Rate limiting is per process and in-memory.
- The scheduler registers the five Day 68 sweeps. Rate-limiter and orphan-file cleanup execute; refresh-token, stream-ticket and outbox sweeps log that their durable stores are not present in this in-memory build.
- The outbox is not durable. Queue overflow is reported to the caller; important work must move to a transactional outbox in Module 5.
- Image uploads validate MIME signatures and size, but ClamAV scanning and image resizing are not implemented.
- The stream endpoint returns a one-shot SSE snapshot, not a WebSocket subscription. The hub is not distributed across instances.
- Complaint classification is a local keyword fallback, not an external AI integration. No provider key is required.
- The scheduler is process-local. Side-effecting scheduled jobs need database claiming/locking before running multiple instances.

## 9. Demo walkthrough

1. Run `make verify` and show the result first.
2. Start the API with a strong `JWT_SECRET`.
3. Log in as the customer and browse `/v1/dishes`.
4. Create an order with `POST /v1/orders`; show that the server calculates subtotal, delivery, service fee and total.
5. Read the order as its owner, then show that a different customer receives a concealed 404.
6. Log in as the restaurant and move the order from pending to accepted, then preparing; the courier moves it to on_the_way and delivered.
7. Log in as the courier and move it to picked up and delivered.
8. Submit a complaint and explain the bounded background classification fallback.
9. Show structured request logs, queue depth, the audit output and graceful shutdown.

For exact request examples see `requests.http`; the OpenAPI document is `docs/openapi.json`.
