#!/bin/sh
set -eu

: "${DATABASE_URL:?DATABASE_URL must be set}"

echo "Applying Ledger database migrations..."
/usr/local/bin/goose -dir /app/migrations postgres "$DATABASE_URL" up

echo "Starting Ledger..."
exec /app/ledger
