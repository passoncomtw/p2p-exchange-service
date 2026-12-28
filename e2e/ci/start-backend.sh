#!/usr/bin/env bash
# 在 CI runner 上啟動拋棄式後端：建立 NATS stream、套用 migration、以隨機密鑰啟動服務
# 需要：DATABASE_URL（空的資料庫）、已啟動的 Redis 6379 與 NATS 4222
# 用法：e2e/ci/start-backend.sh <log 檔路徑>
set -euo pipefail

LOG_FILE=$(realpath -m "$1")
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SERVICE_DIR="$ROOT/backend/cmd/v1-p2p-exchange-service"
BIN_DIR=$(mktemp -d)
HEALTH_URL=http://127.0.0.1:8888/healthz

add_stream() {
  docker run --rm --network host natsio/nats-box:0.14.5 \
    nats --server nats://127.0.0.1:4222 stream add "$1" --subjects "$2" --storage memory --retention limits --defaults >/dev/null
}
add_stream P2P_NOTIFY 'notify.>'
add_stream P2P_ORDERS 'order.>'
add_stream P2P_PUSH 'notification.>'

cd "$ROOT/backend"
go build -o "$BIN_DIR/" ./cmd/migrate ./cmd/v1-p2p-exchange-service
"$BIN_DIR/migrate"
# 預設管理員首次登入須改密碼，測試直接使用預設帳號
psql "$DATABASE_URL" -qc "UPDATE backend_users SET must_change_password = false WHERE username = 'admin001'"

export DATABASE_DSN="$DATABASE_URL" REDIS_ADDR=127.0.0.1:6379 NATS_URL=nats://127.0.0.1:4222
for name in APP_JWT_ACCESS_SECRET BACKEND_JWT_ACCESS_SECRET MERCHANT_JWT_ACCESS_SECRET \
  MERCHANT_TOTP_ENCRYPTION_KEY KYC_ENCRYPTION_KEY; do
  export "$name=$(openssl rand -base64 32)"
done
# 服務啟動時必填；預設使用綠界文件公開的測試特店，可由外部環境變數改用其他測試特店
export ECPAY_HASH_KEY="${ECPAY_HASH_KEY:-5294y06JbISpM5x9}" ECPAY_HASH_IV="${ECPAY_HASH_IV:-v77hoKGq4kWxNNIS}"

mkdir -p "$(dirname "$LOG_FILE")"
cd "$SERVICE_DIR"
nohup "$BIN_DIR/v1-p2p-exchange-service" -f internal/constants/config.yaml >"$LOG_FILE" 2>&1 &

for _ in $(seq 60); do
  if curl -sf "$HEALTH_URL" >/dev/null; then
    echo "後端已啟動：$HEALTH_URL"
    exit 0
  fi
  sleep 1
done
echo "後端未在 60 秒內啟動" >&2
tail -50 "$LOG_FILE" >&2
exit 1
