-- ============================================================
-- 010_user_order_suspension.sql
-- 後台暫停與恢復 App 使用者下單（吃單與建立掛單）。
--
-- 1. app_users 新增目前的暫停狀態：暫停時間、原因（會顯示給使用者）、操作人。
--    三個欄位同時有值或同時為 NULL；原因去除前後空白後須為 1-100 字（由應用層驗證，資料庫只擋空字串）。
-- 2. 新增 user_order_suspension_logs：每次暫停與恢復各寫一筆，記錄操作人與時間。
--    應用層只新增紀錄，不更新也不刪除。
--
-- 回復方式：
--   DROP TABLE IF EXISTS user_order_suspension_logs;
--   ALTER TABLE app_users DROP CONSTRAINT IF EXISTS app_users_order_suspension_consistent,
--     DROP COLUMN IF EXISTS order_suspended_at, DROP COLUMN IF EXISTS order_suspend_reason,
--     DROP COLUMN IF EXISTS order_suspended_by;
-- ============================================================

ALTER TABLE app_users
    ADD COLUMN order_suspended_at   TIMESTAMPTZ,
    ADD COLUMN order_suspend_reason VARCHAR(100),
    ADD COLUMN order_suspended_by   BIGINT REFERENCES backend_users(id);

ALTER TABLE app_users
    ADD CONSTRAINT app_users_order_suspension_consistent CHECK (
        (order_suspended_at IS NULL AND order_suspend_reason IS NULL AND order_suspended_by IS NULL)
        OR (order_suspended_at IS NOT NULL AND order_suspend_reason <> '' AND order_suspended_by IS NOT NULL)
    );

CREATE TABLE user_order_suspension_logs (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES app_users(id),
    action      VARCHAR(10)  NOT NULL CHECK (action IN ('suspend', 'resume')),
    reason      VARCHAR(100) NOT NULL DEFAULT '',
    operator_id BIGINT       NOT NULL REFERENCES backend_users(id),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT user_order_suspension_logs_suspend_reason CHECK (action <> 'suspend' OR reason <> '')
);

CREATE INDEX idx_user_order_suspension_logs_user_created
    ON user_order_suspension_logs (user_id, created_at DESC);
