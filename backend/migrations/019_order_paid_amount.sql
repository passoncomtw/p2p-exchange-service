-- ============================================================
-- 019_order_paid_amount.sql
-- 訂單實付金額與放行數量（issue #42）。
--
-- 1. orders.paid_amount：綠界查詢確認的實付金額（新台幣元），只在訂單由 matched 轉為 paid 時寫入一次；
--    manual 訂單與尚未付款的訂單為 NULL。有值時必須大於 0。
-- 2. orders.released_amount：放行時實際轉給買方的加密貨幣數量，只在訂單由 paid 轉為 completed 時寫入；
--    有值時必須大於 0 且不大於 crypto_amount。
--    讀取端規則：completed 且 released_amount 為 NULL 的訂單一律視為放行 crypto_amount
--    （本檔套用前已完成的訂單，以及舊版程式在套用後放行的訂單）。
--
-- 回填（同一交易內）：
--   - completed 訂單：released_amount = crypto_amount。
--   - ecpay 且為 paid、releasing、completed 的訂單：paid_amount = 已確認付款（status = 'paid'）的付款嘗試金額。
--     同一訂單有多於一筆已確認付款的付款嘗試時整檔中止。
--
-- 不加「completed 必有 released_amount」的約束：舊版程式在套用後的資料庫上仍須能放行。
--
-- 回復方式：
--   ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_released_amount_check;
--   ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_paid_amount_check;
--   ALTER TABLE orders DROP COLUMN IF EXISTS released_amount;
--   ALTER TABLE orders DROP COLUMN IF EXISTS paid_amount;
-- ============================================================

ALTER TABLE orders
    ADD COLUMN paid_amount     NUMERIC(38, 18),
    ADD COLUMN released_amount NUMERIC(38, 18);

DO $$
BEGIN
    IF EXISTS (
        SELECT order_id FROM order_payments WHERE status = 'paid' GROUP BY order_id HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION '019: an order has more than one confirmed payment; resolve manually before applying';
    END IF;
END
$$;

UPDATE orders SET released_amount = crypto_amount WHERE status = 'completed';

UPDATE orders o
   SET paid_amount = p.amount
  FROM order_payments p
 WHERE p.order_id = o.id
   AND p.status = 'paid'
   AND o.payment_channel = 'ecpay'
   AND o.status IN ('paid', 'releasing', 'completed');

ALTER TABLE orders
    ADD CONSTRAINT orders_paid_amount_check CHECK (paid_amount IS NULL OR paid_amount > 0);

ALTER TABLE orders
    ADD CONSTRAINT orders_released_amount_check CHECK (
        released_amount IS NULL OR (released_amount > 0 AND released_amount <= crypto_amount)
    );
