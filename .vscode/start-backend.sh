#!/bin/bash
set -a
source "$HOME/Projects/basic-services/.env"
# 載入後端環境設定（ECPay 測試密鑰、Tron 設定等）
ENV_FILE="$(dirname "$0")/../backend/cmd/v1-p2p-exchange-service/.env"
[ -f "$ENV_FILE" ] && source "$ENV_FILE"
set +a

cd "$(dirname "$0")/../backend/cmd/v1-p2p-exchange-service"

DATABASE_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/p2p_exchange?sslmode=disable" \
  REDIS_ADDR="localhost:6379" \
  REDIS_PASSWORD="${REDIS_PASSWORD}" \
  NATS_URL="nats://localhost:4222" \
  NATS_USER="${NATS_USER}" \
  NATS_PASSWORD="${NATS_PASSWORD}" \
  MERCHANT_JWT_ACCESS_SECRET="dev-merchant-secret-key-local-only-32chars" \
  MERCHANT_TOTP_ENCRYPTION_KEY="V7f1S8OJBws7cc51eTTX4RrJuXGFgm0KVQL79sCLRsI=" \
  ECPAY_PUBLIC_BASE_URL="${ECPAY_PUBLIC_BASE_URL:-http://localhost:8888}" \
  ECPAY_ALLOW_SIMULATED_PAID="${ECPAY_ALLOW_SIMULATED_PAID:-true}" \
  go run .
