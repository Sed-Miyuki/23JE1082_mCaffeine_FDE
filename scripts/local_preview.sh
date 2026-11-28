#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PG_DATA="/tmp/pep_pgdata"
PG_PORT="5433"
STORAGE_PORT="9090"
APP_PORT="8080"

if [ ! -d "$PG_DATA/base" ]; then
  echo "Initializing temporary local PostgreSQL cluster in $PG_DATA..."
  initdb -D "$PG_DATA" -U postgres --auth=trust --encoding=UTF8 >/dev/null
  echo "unix_socket_directories = '/tmp'" >> "$PG_DATA/postgresql.conf"
  echo "port = $PG_PORT" >> "$PG_DATA/postgresql.conf"
fi

if ! pg_ctl -D "$PG_DATA" status >/dev/null 2>&1; then
  echo "Starting local PostgreSQL on 127.0.0.1:$PG_PORT..."
  pg_ctl -D "$PG_DATA" -l /tmp/pep_postgres.log start
fi

export DATABASE_URL="postgresql://postgres@127.0.0.1:${PG_PORT}/postgres?sslmode=disable"
export AUTH_SECRET="local-dev-secret-change-in-production-32b"
export APP_ENV="development"
export COOKIE_SECURE="false"
export AUTO_MIGRATE="true"
export PORT="$APP_PORT"
export SUPABASE_URL="http://127.0.0.1:${STORAGE_PORT}"
export SUPABASE_SERVICE_KEY="local-dev-key"
export SUPABASE_BUCKET="po-pdfs"

echo "Running migrations & seeding test users..."
cd "$ROOT_DIR"
go run ./cmd/migrate up
go run ./cmd/seed

echo "Starting local mock Supabase Storage on :$STORAGE_PORT..."
MOCK_STORAGE_PORT="$STORAGE_PORT" go run ./cmd/mockstorage >/tmp/pep_mockstorage.log 2>&1 &
MOCK_PID=$!

cleanup() {
  echo "Stopping local preview services..."
  kill "$MOCK_PID" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

echo "Starting PEP Brands PO Portal on http://localhost:${APP_PORT} ..."
exec go run ./cmd/server
