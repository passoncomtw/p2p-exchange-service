-- ============================================================
-- 011_system_settings.sql
-- 後台系統設定（交易規則與風控參數）。
--
-- 1. system_settings：固定主鍵 id = 1 的單列表，各設定為具型別欄位並以 CHECK 限制範圍；
--    updated_by 為最後修改的管理員（初始值為 NULL）。
-- 2. system_setting_changes：每次修改寫一筆（操作人、修改前後的完整設定），應用層只新增不修改。
-- 3. orders.cancelled_by_user_id：使用者取消訂單時，與取消的條件式 UPDATE 同一語句寫入取消人；
--    付款逾時不寫。每日取消上限以此欄位計數。
--
-- 金額欄位為 TWD（提幣手續費與自動通過門檻為 USDT），小數最多 4 位。
--
-- 回復方式：
--   DROP INDEX IF EXISTS idx_orders_cancelled_by_user;
--   ALTER TABLE orders DROP COLUMN IF EXISTS cancelled_by_user_id;
--   DROP TABLE IF EXISTS system_setting_changes;
--   DROP TABLE IF EXISTS system_settings;
-- ============================================================

CREATE TABLE system_settings (
    id                              SMALLINT       PRIMARY KEY DEFAULT 1,
    payment_time_limit_minutes      INTEGER        NOT NULL,
    release_timeout_minutes         INTEGER        NOT NULL,
    order_min_fiat                  NUMERIC(20, 4) NOT NULL,
    order_max_fiat                  NUMERIC(20, 4) NOT NULL,
    max_active_orders               INTEGER        NOT NULL,
    max_daily_cancellations         INTEGER        NOT NULL,
    withdraw_fee                    NUMERIC(20, 4) NOT NULL,
    withdraw_auto_approve_threshold NUMERIC(20, 4) NOT NULL,
    card_deposit_min_fiat           NUMERIC(20, 4) NOT NULL,
    card_deposit_max_fiat           NUMERIC(20, 4) NOT NULL,
    updated_by                      BIGINT         REFERENCES backend_users(id),
    updated_at                      TIMESTAMPTZ    NOT NULL DEFAULT NOW(),

    CONSTRAINT system_settings_single_row CHECK (id = 1),
    CONSTRAINT system_settings_payment_time_limit CHECK (payment_time_limit_minutes BETWEEN 5 AND 60),
    CONSTRAINT system_settings_release_timeout CHECK (release_timeout_minutes BETWEEN 5 AND 60),
    CONSTRAINT system_settings_order_range CHECK (
        order_min_fiat >= 1 AND order_max_fiat >= order_min_fiat AND order_max_fiat <= 100000000
    ),
    CONSTRAINT system_settings_max_active_orders CHECK (max_active_orders BETWEEN 1 AND 100),
    CONSTRAINT system_settings_max_daily_cancellations CHECK (max_daily_cancellations BETWEEN 1 AND 100),
    CONSTRAINT system_settings_withdraw_fee CHECK (withdraw_fee >= 0),
    CONSTRAINT system_settings_withdraw_auto_approve CHECK (withdraw_auto_approve_threshold >= 0),
    CONSTRAINT system_settings_card_deposit_range CHECK (
        card_deposit_min_fiat >= 1 AND card_deposit_max_fiat >= card_deposit_min_fiat AND card_deposit_max_fiat <= 100000000
    )
);

INSERT INTO system_settings (
    id, payment_time_limit_minutes, release_timeout_minutes, order_min_fiat, order_max_fiat,
    max_active_orders, max_daily_cancellations, withdraw_fee, withdraw_auto_approve_threshold,
    card_deposit_min_fiat, card_deposit_max_fiat
) VALUES (1, 15, 15, 500, 500000, 1, 3, 1, 100, 100, 50000);

CREATE TABLE system_setting_changes (
    id          BIGSERIAL   PRIMARY KEY,
    operator_id BIGINT      NOT NULL REFERENCES backend_users(id),
    old_values  JSONB       NOT NULL,
    new_values  JSONB       NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_system_setting_changes_created ON system_setting_changes (created_at DESC);

ALTER TABLE orders ADD COLUMN cancelled_by_user_id BIGINT REFERENCES app_users(id);

CREATE INDEX idx_orders_cancelled_by_user
    ON orders (cancelled_by_user_id, cancelled_at)
    WHERE cancelled_by_user_id IS NOT NULL;
