#!/bin/bash
set -a
source "$HOME/Projects/basic-services/.env"
set +a

cd "$(dirname "$0")/../backend"

DATABASE_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/p2p_exchange?sslmode=disable" \
  REDIS_ADDR="localhost:6379" \
  REDIS_PASSWORD="${REDIS_PASSWORD}" \
  NATS_URL="nats://localhost:4222" \
  NATS_USER="${NATS_USER}" \
  NATS_PASSWORD="${NATS_PASSWORD}" \
  go run ./cmd/v1-p2p-exchange-service/main.go
