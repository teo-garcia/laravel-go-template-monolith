#!/usr/bin/env bash

set -euo pipefail

image=${1:?container image is required}
network=lgo-smoke

# Invoked by the EXIT trap.
# shellcheck disable=SC2329
cleanup() {
  docker rm --force lgo-smoke-app lgo-smoke-db lgo-smoke-redis 2>/dev/null || true
  docker network rm "$network" 2>/dev/null || true
}

trap cleanup EXIT

docker network create "$network"
docker run --detach --name lgo-smoke-db \
  --network "$network" \
  --env POSTGRES_USER=postgres \
  --env POSTGRES_PASSWORD=postgres \
  --env POSTGRES_DB=laravel_go_monolith \
  postgres:18-alpine
docker run --detach --name lgo-smoke-redis --network "$network" redis:alpine

database_ready=false
for _ in $(seq 1 60); do
  if docker logs lgo-smoke-db 2>&1 | grep --quiet "PostgreSQL init process complete" &&
    docker exec lgo-smoke-db pg_isready -U postgres -d laravel_go_monolith >/dev/null; then
    database_ready=true
    break
  fi
  sleep 1
done

if [[ $database_ready != true ]]; then
  docker logs lgo-smoke-db
  exit 1
fi

database_url="postgres://postgres:postgres@lgo-smoke-db:5432/laravel_go_monolith?sslmode=disable"

# Migrations are an explicit, forward-only step; the server never runs them.
docker run --rm \
  --network "$network" \
  --env APP_ENV=production \
  --env "DATABASE_URL=$database_url" \
  "$image" /app/api migrate --force

docker run --detach --name lgo-smoke-app \
  --network "$network" \
  --publish 127.0.0.1:43118:8000 \
  --env APP_ENV=production \
  --env APP_URL=http://127.0.0.1:43118 \
  --env "DATABASE_URL=$database_url" \
  --env REDIS_URL=redis://lgo-smoke-redis:6379 \
  --env CACHE_STORE=redis \
  --env OTEL_SDK_DISABLED=true \
  "$image"

for _ in $(seq 1 30); do
  if curl --fail --silent http://127.0.0.1:43118/health/ready >/dev/null; then
    exit 0
  fi
  sleep 1
done

docker logs lgo-smoke-app
exit 1
