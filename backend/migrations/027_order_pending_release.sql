-- ============================================================
-- 027_order_pending_release.sql
-- 訂單改為待放行的相容性 migration（v1.0.0 B1，見 openspec/project.md「v1.0.0 範圍決定」）。
-- 本檔只放寬欄位與調整索引，套用後舊版程式照常運作。
--
-- 1. orders.payment_method_id 可為 NULL：v1.0.0 下單不要求收款方式，訂單沒有收款帳戶時為 NULL。
--    外鍵（REFERENCES payment_methods(id)）不變；既有列不變。
-- 2. 放行期限索引改為涵蓋 matched 與 paid：v1.0.0 的新訂單建立時即寫入 release_deadline，
--    放行逾時改為 status IN ('matched', 'paid') AND release_deadline < NOW()。
--    新索引的條件包含 status = 'paid'，舊版程式的放行逾時查詢（status = 'paid'）仍可使用。
--
-- 回復方式（須先確認沒有 payment_method_id 為 NULL 的訂單，否則 SET NOT NULL 會失敗）：
--   CREATE INDEX idx_orders_paid_release_deadline ON orders (release_deadline) WHERE status = 'paid';
--   DROP INDEX IF EXISTS idx_orders_open_release_deadline;
--   ALTER TABLE orders ALTER COLUMN payment_method_id SET NOT NULL;
-- ============================================================

ALTER TABLE orders
    ALTER COLUMN payment_method_id DROP NOT NULL;

CREATE INDEX idx_orders_open_release_deadline ON orders (release_deadline) WHERE status IN ('matched', 'paid');

DROP INDEX IF EXISTS idx_orders_paid_release_deadline;
