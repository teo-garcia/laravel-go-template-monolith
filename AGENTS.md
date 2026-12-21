# Laravel Go monolith

Started from
[`laravel-go-template-monolith`](https://github.com/teo-garcia/laravel-go-template-monolith).
Setup, commands, and settings are in the README.

The tasks module is the worked example: `handlers/tasks` and `models/task.go`,
with routes in `routes/`. Copy its shape for a new
module, and delete it once the project has its own.

## Done means

- `make check` passes. It needs no database.

## API contract

Clients, and the types generated from `/openapi.json`, depend on these:

- Success and error envelopes. A `422` has `error: "ValidationError"` and
  `errors`, a map from each field to an array of messages.
- camelCase fields, string ids, unknown fields rejected, errors without SQL or
  stack traces.
- Every new endpoint is documented exactly: required and nullable fields, enums,
  and the error responses it can return.

CI runs the shared suite against the production build, including PostgreSQL and
Redis outages. It exercises `/api/v1/tasks`, so remove the "Shared backend
conformance" step when you delete the tasks module.

## Data

- Add migrations to the list in `database/migrations/migrations.go`. They only go
  forward, so a mistake is fixed by a new migration. They run as their own step
  (`make db-deploy`), never at application startup.

## Gotchas

- This is Laravel **Go** (`go.laravel.com`), a beta framework, not PHP Laravel.
  Read its source in the module cache (`go list -m -f '{{.Dir}}' go.laravel.com`)
  instead of assuming PHP behavior.
- `handlers/docs/openapi.json` is written by hand. A route is not finished until
  it is described there.
- `.golangci.yml` is generated and ignored by git. Change lint rules in
  `golangci.overrides.yml`, then run `make lint-sync`.
- Redis is optional at runtime. Code that uses it must keep the request working
  when it is down.
