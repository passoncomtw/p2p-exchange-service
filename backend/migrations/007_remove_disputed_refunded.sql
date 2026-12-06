-- ============================================================
-- 007_remove_disputed_refunded.sql
-- 移除 orders.status CHECK 約束中的 'disputed' 和 'refunded'
-- 申訴流程暫不規劃，未來依需求重新設計
-- ============================================================

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;

ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (status IN (
    'matched', 'paid', 'releasing', 'completed',
    'cancelled', 'timeout'
)) NOT VALID;

ALTER TABLE orders VALIDATE CONSTRAINT orders_status_check;
