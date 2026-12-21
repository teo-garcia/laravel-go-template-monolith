<div align="center">

# Laravel Go Template Monolith

**API-only Laravel for Go monolith with PostgreSQL, Redis, explicit migrations, health checks, metrics, and traces**

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Laravel Go](https://img.shields.io/badge/Laravel%20Go-0.2%20beta-FF2D20)](https://pkg.go.dev/go.laravel.com)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-18-336791?logo=postgresql&logoColor=white)](https://postgresql.org)

Part of the [@teo-garcia/templates](https://github.com/teo-garcia/templates) ecosystem

</div>

---

> **Status: Incubating.** Built on Laravel for Go (`go.laravel.com`) v0.2.0,
> which is a **beta**. Expect framework API changes between releases. Renovate
> is disabled until the template is promoted to Active.

## Features

| Category          | Technologies                                                            |
| ----------------- | ----------------------------------------------------------------------- |
| **Framework**     | Laravel for Go v0.2.0 (beta), API-only (no sessions, cookies, CSRF)     |
| **Database**      | PostgreSQL 18 via Laravel's `db` package, forward-only migrations       |
| **Redis**         | Laravel cache store (`CACHE_STORE=redis`) backing the shared rate limit |
| **Observability** | Laravel structured logs, Prometheus `/metrics`, OpenTelemetry (OTLP)    |
| **Testing**       | `go test -race`, `laraveltest` in-process HTTP client                   |
| **Code Quality**  | `golangci-config-shared` (lint + format), `gotest-config-shared`        |
| **DevOps**        | Docker (multi-stage, non-root), Compose, GitHub Actions                 |

---

## Requirements

- Go 1.27.5+ (`go.mod` pins it; `GOTOOLCHAIN=auto` downloads it if needed)
- Docker and Docker Compose

---

## Quick Start

```bash
cp .env.example .env
docker compose up -d db redis
make db-migrate
make dev
```

The API listens on `http://127.0.0.1:8000`. Docs are at `/docs` and the
OpenAPI document at `/openapi.json` when `DOCS_ENABLED=true`.

Or run the whole stack in containers (Postgres, Redis, a one-shot `migrate`
service, then the API):

```bash
make docker-dev
```

### Migrations are an explicit step

The server never migrates on startup. Run migrations before starting a new
release:

```bash
./bin/api migrate            # local
./bin/api migrate --force    # required when APP_ENV=production
```

Laravel for Go migrations are **forward-only**: there is no down migration and
no rollback command. Fix a bad migration with a new migration.

---

## Make Targets

| Target              | Description                                                 |
| ------------------- | ----------------------------------------------------------- |
| `make help`         | List targets                                                |
| `make dev`          | Run `serve` with `.env` exported                            |
| `make build`        | Build the production binary into `bin/api`                  |
| `make start`        | Build and run `bin/api serve`                               |
| `make tools`        | Install the pinned golangci-lint into `bin/`                |
| `make lint-sync`    | Regenerate `.golangci.yml` from `golangci-config-shared`    |
| `make lint-check`   | Run linters (`make lint` is an alias)                       |
| `make format`       | Apply gofumpt + gci                                         |
| `make format-check` | Verify formatting                                           |
| `make test`         | Run tests with the race detector (no infrastructure needed) |
| `make coverage`     | Write text, lcov, and html coverage into `coverage/`        |
| `make check`        | Single CI gate: lint + format + test + coverage             |
| `make db-migrate`   | Apply pending migrations                                    |
| `make db-deploy`    | Apply pending migrations with `--force` (pre-deploy step)   |
| `make db-version`   | List migrations and their status                            |
| `make docker-dev`   | Start the Compose development stack                         |
| `make docker-build` | Build the production image                                  |
| `make clean`        | Remove build artifacts                                      |

Repository-specific lint rules live in `golangci.overrides.yml`; the generated
`.golangci.yml` is gitignored.

---

## Endpoints

| Path                   | Description                                                 |
| ---------------------- | ----------------------------------------------------------- |
| `GET /health`          | Readiness report (`database`, `redis`); `503` unless `ok`   |
| `GET /health/ready`    | Same as `/health`                                           |
| `GET /health/live`     | Liveness, no dependency checks                              |
| `GET /metrics`         | Prometheus metrics (`METRICS_ENABLED`)                      |
| `GET /docs`            | API docs UI (`DOCS_ENABLED`)                                |
| `GET /openapi.json`    | OpenAPI document (`DOCS_ENABLED`)                           |
| `/api/v1/tasks`        | List (`GET`) and create (`POST`) tasks                      |
| `/api/v1/tasks/{id}`   | Show, update, and delete a task                             |

API responses use the shared success and failure envelopes, and every API
response carries rate-limit headers.

Error rules:

- Invalid values (body fields, unknown fields, bad `page`, `pageSize`,
  `status`) return `422`; broken JSON returns `400`; a non-JSON body returns
  `415`. Bad input never returns `500`.
- Every `422` has `error: "ValidationError"` and `errors` mapping each JSON
  field (or query parameter, or `body`) to a list of messages. Task ids are strings.
- Unknown task ids and routes return `404`.
- Unexpected errors return a generic `500`; details go only to the logs.
- Readiness is `ok` (all up), `degraded` (some down) or `down` (all down).

Outages: if Redis is down, rate limiting is skipped (a warning is logged) and
the API keeps working. If the database is down, readiness answers `503` and
API calls fail with a `500` envelope within seconds. Dependency timeouts are
short (database connect 3 s, Redis 1 s) and both recover without a restart.

---

## Environment

See `.env.example` for every variable with safe local defaults.

| Variable                      | Required | Notes                                                                                                      |
| ----------------------------- | -------- | ---------------------------------------------------------------------------------------------------------- |
| `APP_ENV`                     | yes      | Laravel defaults to `production` when unset                                                                |
| `APP_URL`                     | yes*     | *Outside local/testing, requests whose Host differs are rejected with `400` (`/health*` probes are exempt) |
| `APP_DEBUG`                   | no       | Never `true` in production                                                                                 |
| `APP_KEY`                     | no       | Unused by this API-only template; must be valid if set                                                     |
| `DATABASE_URL`                | yes      | `postgres://…`                                                                                             |
| `REDIS_URL`                   | yes      | `redis://…`                                                                                                |
| `CACHE_STORE`                 | yes      | `redis`, so the rate limit is shared across instances                                                      |
| `SERVER_HOST`/`SERVER_PORT`   | no       | Default `127.0.0.1:8000`; containers use `0.0.0.0`                                                         |
| `SERVER_SHUTDOWN_TIMEOUT`     | no       | Seconds to drain requests on `SIGTERM` (default `20`)                                                      |
| `LOG_FORMAT`/`LOG_LEVEL`      | no       | Use `json` in production                                                                                   |
| `OTEL_SDK_DISABLED`, `OTEL_*` | no       | Standard OpenTelemetry variables                                                                           |
| `APP_VERSION`                 | no       | Reported in health and envelopes                                                                           |
| `THROTTLE_LIMIT`              | no       | API requests per client per minute (default `100`)                                                         |
| `TRUST_PROXY_HOPS`            | no       | Proxies in front of the app (default `0`). `0` rate-limits by socket peer and ignores `X-Forwarded-For`; `N` uses the Nth entry from the right (`1` behind nginx) |
| `METRICS_ENABLED`             | no       | Default `true`                                                                                             |
| `DOCS_ENABLED`                | no       | Default `true`; review per environment                                                                     |
| `CORS_ORIGINS`                | no       | Comma-separated origins; empty disables CORS                                                               |

The template settings are validated at startup; an invalid value stops the
process with every problem listed.

---

## Docker

```bash
make docker-build
docker run --rm -e APP_ENV=production -e DATABASE_URL=... laravel-go-template-monolith /app/api migrate --force
docker run -p 8000:8000 -e APP_ENV=production -e DATABASE_URL=... -e REDIS_URL=... -e APP_URL=https://api.example.com -e CACHE_STORE=redis laravel-go-template-monolith
```

The production image runs as a non-root user under `dumb-init`, listens on
`0.0.0.0:8000`, logs JSON, and health-checks `/health/live`.

---

## Differences from the Gin template

The public HTTP and operational contract is the same; the implementation
differs where Laravel for Go provides its own:

- **Migrations** are Laravel migrations in `database/migrations`, run by the
  app binary's `migrate` command, and are forward-only (no `db-rollback`).
- **OpenAPI** is hand-written (`handlers/docs/openapi.json`) because Laravel
  for Go has no generator; a test checks it against the registered routes.
- **Request IDs, tracing, and graceful shutdown** are Laravel-native rather
  than custom middleware.
- **One binary** carries every command (`serve`, `migrate`, …) instead of
  separate `cmd/` programs.
- No seeder and no tagged integration tests: database behavior is covered by
  the shared backend conformance suite in CI.

---

## License

MIT © teo-garcia
