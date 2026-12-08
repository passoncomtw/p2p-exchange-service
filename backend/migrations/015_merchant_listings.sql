-- ============================================================
-- 015_merchant_listings.sql
-- 商家掛單與營運掛單管理（issue #40）。
--
-- 1. listings_remaining_in_range：剩餘量必須在 0 與總量之間。以 NOT VALID 加入，
--    只檢查之後的寫入，不掃描、不修改既有資料。
-- 2. listing_operation_logs：營運對掛單的操作紀錄（目前只有強制下架），與操作同一交易寫入；應用層只新增。
-- 3. payment_methods.merchant_id：商家路由新增的收款方式記錄所屬商家（一般使用者為 NULL），
--    並以部分唯一索引限制每個商家最多一筆啟用中的收款方式。既有資料的 merchant_id 皆為 NULL，
--    不受索引限制，也不修改既有資料。
--
-- 回復方式：
--   DROP INDEX IF EXISTS payment_methods_merchant_active_key;
--   ALTER TABLE payment_methods DROP COLUMN IF EXISTS merchant_id;
--   DROP TABLE IF EXISTS listing_operation_logs;
--   ALTER TABLE listings DROP CONSTRAINT IF EXISTS listings_remaining_in_range;
-- ============================================================

ALTER TABLE listings
    ADD CONSTRAINT listings_remaining_in_range
    CHECK (remaining_amount >= 0 AND remaining_amount <= total_amount) NOT VALID;

CREATE TABLE listing_operation_logs (
    id            BIGSERIAL   PRIMARY KEY,
    listing_id    BIGINT      NOT NULL REFERENCES listings(id),
    action        VARCHAR(20) NOT NULL,
    status_before VARCHAR(20) NOT NULL,
    status_after  VARCHAR(20) NOT NULL,
    operator_id   BIGINT      NOT NULL REFERENCES backend_users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT listing_operation_logs_action_check CHECK (action IN ('force_cancel'))
);

CREATE INDEX idx_listing_operation_logs_listing_created
    ON listing_operation_logs (listing_id, created_at DESC);

ALTER TABLE payment_methods ADD COLUMN merchant_id BIGINT REFERENCES merchants(id);

CREATE UNIQUE INDEX payment_methods_merchant_active_key
    ON payment_methods (merchant_id)
    WHERE is_active AND merchant_id IS NOT NULL;
