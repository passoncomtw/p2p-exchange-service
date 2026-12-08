#!/usr/bin/env bash
# 完整串接冒煙測試：後台取消訂單（Playwright）→ 驗證 App 顯示（Maestro）
# 使用方式：./smoke/run.sh
# 需先設定 e2e/.env

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
E2E_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

source "$E2E_DIR/.env"

RUN_ID="smoke-$(date +%Y%m%d%H%M%S)"
echo "Run ID: $RUN_ID"
export E2E_RUN_ID="$RUN_ID"

echo "=== Step 1: Playwright (後台取消訂單) ==="
cd "$E2E_DIR/web"
npx playwright test tests/smoke/ --reporter=junit

echo "=== Step 2: Maestro (App 驗證取消狀態) ==="
cd "$E2E_DIR/mobile"
maestro test flows/smoke/verify-cancelled.yaml \
  --env APP_USERNAME="$E2E_APP_USERNAME" \
  --env APP_PASSWORD="$E2E_APP_PASSWORD" \
  --env RUN_ID="$RUN_ID"

echo "=== Smoke test passed: $RUN_ID ==="
