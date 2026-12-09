-- ============================================================
-- 016_exchange_rates.sql
-- USDT／新台幣匯率同步（issue #36）。
--
-- 1. system_settings.rate_source：使用中的匯率來源，只能是程式寫死網址所對應的列舉值，
--    預設 binance_fiat_price。修改經由後台系統設定（寫入 system_setting_changes）。
-- 2. exchange_rate_syncs：每次同步每個來源各新增一筆（成功或失敗），應用層只新增不修改；
--    多個服務實例重複同步只會多出紀錄。fetched_at 一律為資料庫時間。
--    rate 為 1 USDT 可換多少 TWD（小數 8 位）；raw_rate 為端點原始值（binance_currency 為 TWD/USD）。
--    成功列 rate 必須在 10 至 100 之間且沒有錯誤摘要；失敗列沒有匯率、必須有錯誤摘要（最多 200 字）。
--
-- 回復方式：
--   DROP TABLE IF EXISTS exchange_rate_syncs;
--   ALTER TABLE system_settings DROP CONSTRAINT IF EXISTS system_settings_rate_source;
--   ALTER TABLE system_settings DROP COLUMN IF EXISTS rate_source;
-- ============================================================

ALTER TABLE system_settings
    ADD COLUMN rate_source VARCHAR(30) NOT NULL DEFAULT 'binance_fiat_price';

ALTER TABLE system_settings
    ADD CONSTRAINT system_settings_rate_source CHECK (rate_source IN ('binance_currency', 'binance_fiat_price'));

CREATE TABLE exchange_rate_syncs (
    id            BIGSERIAL       PRIMARY KEY,
    source        VARCHAR(30)     NOT NULL,
    success       BOOLEAN         NOT NULL,
    rate          NUMERIC(20, 8),
    raw_rate      NUMERIC(38, 18),
    error_message VARCHAR(200),
    fetched_at    TIMESTAMPTZ     NOT NULL DEFAULT NOW(),

    CONSTRAINT exchange_rate_syncs_source CHECK (source IN ('binance_currency', 'binance_fiat_price')),
    CONSTRAINT exchange_rate_syncs_result CHECK (
        (success
            AND rate IS NOT NULL AND rate BETWEEN 10 AND 100
            AND raw_rate IS NOT NULL AND raw_rate > 0
            AND error_message IS NULL)
        OR
        (NOT success
            AND rate IS NULL AND raw_rate IS NULL
            AND error_message IS NOT NULL AND error_message <> '')
    )
);

CREATE INDEX idx_exchange_rate_syncs_source_fetched
    ON exchange_rate_syncs (source, fetched_at DESC, id DESC);

CREATE INDEX idx_exchange_rate_syncs_success_fetched
    ON exchange_rate_syncs (source, fetched_at DESC, id DESC)
    WHERE success;
