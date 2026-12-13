-- ============================================================
-- 026_fund_collection.sql
-- 資金歸集：將使用者充值地址的 USDT 歸入熱錢包。
--
-- fund_collection_requests：每次歸集觸發（排程或後台手動）對應一列；
--   trigger_type 為 'scheduled' 或 'manual'；triggered_by 在手動觸發時記錄操作人。
-- fund_collection_logs：每個需歸集地址的單筆歸集記錄，可重試；
--   status 流程：pending → collecting → completed | failed | abnormal。
--   abnormal 表示已達最大重試次數（由 system_settings.collection_max_retries 控制）。
--   gas_tx_id 為補 TRX gas 的鏈上交易雜湊；collection_tx_id 為 USDT 轉出的鏈上交易雜湊。
-- system_settings：新增三個資金歸集參數欄位。
--
-- 回復方式：
--   ALTER TABLE system_settings
--       DROP COLUMN IF EXISTS collection_min_usdt,
--       DROP COLUMN IF EXISTS collection_gas_refill_trx,
--       DROP COLUMN IF EXISTS collection_max_retries;
--   DROP INDEX IF EXISTS idx_fund_collection_logs_request;
--   DROP INDEX IF EXISTS idx_fund_collection_logs_address_status;
--   DROP INDEX IF EXISTS idx_fund_collection_requests_created;
--   DROP TABLE IF EXISTS fund_collection_logs;
--   DROP TABLE IF EXISTS fund_collection_requests;
-- ============================================================

CREATE TABLE fund_collection_requests (
    id            BIGSERIAL   PRIMARY KEY,
    trigger_type  VARCHAR(16) NOT NULL CHECK (trigger_type IN ('scheduled', 'manual')),
    triggered_by  BIGINT      REFERENCES backend_users(id),
    status        VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    total_count   INTEGER     NOT NULL DEFAULT 0,
    completed_count INTEGER   NOT NULL DEFAULT 0,
    failed_count  INTEGER     NOT NULL DEFAULT 0,
    started_at    TIMESTAMPTZ,
    completed_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_fund_collection_requests_created ON fund_collection_requests (created_at DESC);

CREATE TABLE fund_collection_logs (
    id                 BIGSERIAL    PRIMARY KEY,
    request_id         BIGINT       NOT NULL REFERENCES fund_collection_requests(id),
    address_id         BIGINT       NOT NULL REFERENCES crypto_deposit_addresses(id),
    status             VARCHAR(16)  NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'collecting', 'completed', 'failed', 'abnormal')),
    usdt_balance       NUMERIC(38, 18),
    collection_amount  NUMERIC(38, 18),
    gas_tx_id          VARCHAR(64),
    collection_tx_id   VARCHAR(64),
    retry_count        INTEGER      NOT NULL DEFAULT 0,
    error_message      TEXT,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_fund_collection_logs_request ON fund_collection_logs (request_id);
CREATE INDEX idx_fund_collection_logs_address_status ON fund_collection_logs (address_id, status);

ALTER TABLE system_settings
    ADD COLUMN collection_min_usdt      NUMERIC(20, 4) NOT NULL DEFAULT 100,
    ADD COLUMN collection_gas_refill_trx NUMERIC(20, 4) NOT NULL DEFAULT 10,
    ADD COLUMN collection_max_retries   INTEGER        NOT NULL DEFAULT 3;

ALTER TABLE system_settings
    ADD CONSTRAINT system_settings_collection_min_usdt CHECK (collection_min_usdt > 0),
    ADD CONSTRAINT system_settings_collection_gas_refill CHECK (collection_gas_refill_trx > 0),
    ADD CONSTRAINT system_settings_collection_max_retries CHECK (collection_max_retries BETWEEN 1 AND 10);
