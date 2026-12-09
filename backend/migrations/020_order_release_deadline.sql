-- ============================================================
-- 020_order_release_deadline.sql
-- 放行期限與營運催辦（issue #43）。
--
-- 1. orders.release_deadline：放行期限，訂單由 matched 轉為 paid 時寫入（付款時間 + 當下系統設定的放行逾時分鐘數），
--    修改系統設定只影響之後轉為 paid 的訂單。放行逾時 = status = 'paid' 且 release_deadline < NOW()，
--    不是訂單狀態，不影響放行。尚未付款的訂單為 NULL。
-- 2. orders.reminded_at：最近一次營運催辦放行的時間；未催辦為 NULL。
-- 3. order_reminders：營運催辦紀錄，應用層只新增。admin_id 為操作的後台帳號。
--
-- 回填（同一交易內）：status = 'paid' 且 paid_at 非空的訂單，release_deadline = paid_at + 目前系統設定的放行逾時分鐘數。
-- 系統設定列不存在且有待回填的訂單時整檔中止。
--
-- 回復方式：
--   DROP TABLE IF EXISTS order_reminders;
--   DROP INDEX IF EXISTS idx_orders_paid_release_deadline;
--   ALTER TABLE orders DROP COLUMN IF EXISTS reminded_at;
--   ALTER TABLE orders DROP COLUMN IF EXISTS release_deadline;
-- ============================================================

ALTER TABLE orders
    ADD COLUMN release_deadline TIMESTAMPTZ,
    ADD COLUMN reminded_at      TIMESTAMPTZ;

CREATE TABLE order_reminders (
    id         BIGSERIAL   PRIMARY KEY,
    order_id   BIGINT      NOT NULL REFERENCES orders(id),
    admin_id   BIGINT      NOT NULL REFERENCES backend_users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_order_reminders_order_id ON order_reminders (order_id, created_at, id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM system_settings WHERE id = 1)
       AND EXISTS (SELECT 1 FROM orders WHERE status = 'paid' AND paid_at IS NOT NULL) THEN
        RAISE EXCEPTION '020: system_settings row missing; cannot backfill release_deadline';
    END IF;
END
$$;

UPDATE orders o
   SET release_deadline = o.paid_at + make_interval(mins => s.release_timeout_minutes)
  FROM system_settings s
 WHERE s.id = 1
   AND o.status = 'paid'
   AND o.paid_at IS NOT NULL;

CREATE INDEX idx_orders_paid_release_deadline ON orders (release_deadline) WHERE status = 'paid';
