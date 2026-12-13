#!/bin/bash
set -a
source "$HOME/Projects/basic-services/.env"
# 載入後端環境設定（ECPay 測試密鑰、Tron 設定等）
ENV_FILE="$(dirname "$0")/../backend/cmd/v1-p2p-exchange-service/.env"
[ -f "$ENV_FILE" ] && source "$ENV_FILE"
set +a

export DATABASE_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/p2p_exchange?sslmode=disable"
export REDIS_ADDR="localhost:6379"
export NATS_URL="nats://localhost:4222"
export MERCHANT_JWT_ACCESS_SECRET="dev-merchant-secret-key-local-only-32chars"
export MERCHANT_TOTP_ENCRYPTION_KEY="V7f1S8OJBws7cc51eTTX4RrJuXGFgm0KVQL79sCLRsI="
export KYC_ENCRYPTION_KEY="3OQBMEXur/tV2XxT8fQ2eTsvHVyFTUbAaONhfSkhSeE="
export ECPAY_PUBLIC_BASE_URL="${ECPAY_PUBLIC_BASE_URL:-http://localhost:8888}"
export ECPAY_ALLOW_SIMULATED_PAID="${ECPAY_ALLOW_SIMULATED_PAID:-true}"

cd "$(dirname "$0")/../backend/cmd/v1-p2p-exchange-service"
go run .
