-- ============================================================
-- 023_crypto_deposit_scan.sql
-- 鏈上 USDT 充值：專屬地址掃描、充值訂單編號、持久掃描游標與無法入帳紀錄（issue #25）。
--
-- crypto_deposits
--   order_no：充值訂單編號，"CD" + 建立日期（UTC，YYYYMMDD）+ 12 位亂數，唯一；既有列依 created_at 回填。
--             欄位預設值以相同格式產生，未帶此欄位的 INSERT 仍可寫入。
--   deposit_address：收款的專屬地址；空字串代表轉入熱錢包並以 memo 對應使用者（含所有既有列）。
--   冪等鍵由 UNIQUE(tx_hash) 改為 UNIQUE(tx_hash, deposit_address)：同一筆鏈上交易轉入多個專屬地址時各自入帳一次。
-- crypto_deposit_addresses
--   scan_cursor_ms：該地址的掃描游標（區塊時間毫秒，NULL 代表尚未掃描，起點為配發時間）。
--   last_scanned_at：最後一次掃描該地址的時間，掃描批次以此由舊到新輪替。
-- crypto_deposit_scan_cursors：熱錢包 memo 掃描的游標（name 為游標名稱）。
-- crypto_deposit_anomalies：鏈上確定已發生、但無法自動入帳的轉入（例如熱錢包轉入無有效 memo、金額超出可存範圍），
--   留待人工處理；amount_raw 為事件金額的最小單位整數字串。
--
-- 回復方式（須先確認同一 tx_hash 只有一列）：
--   DROP TABLE IF EXISTS crypto_deposit_anomalies;
--   DROP TABLE IF EXISTS crypto_deposit_scan_cursors;
--   DROP INDEX IF EXISTS idx_crypto_deposit_addresses_scan_order;
--   ALTER TABLE crypto_deposit_addresses DROP COLUMN IF EXISTS scan_cursor_ms, DROP COLUMN IF EXISTS last_scanned_at;
--   ALTER TABLE crypto_deposits DROP CONSTRAINT IF EXISTS crypto_deposits_tx_hash_deposit_address_key,
--       ADD CONSTRAINT crypto_deposits_tx_hash_key UNIQUE (tx_hash);
--   ALTER TABLE crypto_deposits DROP COLUMN IF EXISTS order_no, DROP COLUMN IF EXISTS deposit_address;
-- ============================================================

ALTER TABLE crypto_deposits
    ADD COLUMN order_no        VARCHAR(30),
    ADD COLUMN deposit_address VARCHAR(64) NOT NULL DEFAULT '';

UPDATE crypto_deposits
SET order_no = 'CD' || to_char(created_at AT TIME ZONE 'UTC', 'YYYYMMDD')
               || lpad(floor(random() * 1000000000000)::bigint::text, 12, '0');

-- 亂數重複時重新產生，直到所有既有列的編號皆不同。
DO $$
BEGIN
    LOOP
        UPDATE crypto_deposits d
        SET order_no = 'CD' || to_char(d.created_at AT TIME ZONE 'UTC', 'YYYYMMDD')
                       || lpad(floor(random() * 1000000000000)::bigint::text, 12, '0')
        WHERE d.id IN (
            SELECT id FROM (
                SELECT id, ROW_NUMBER() OVER (PARTITION BY order_no ORDER BY id) AS rn
                FROM crypto_deposits
            ) ranked
            WHERE ranked.rn > 1
        );
        EXIT WHEN NOT FOUND;
    END LOOP;
END $$;

ALTER TABLE crypto_deposits
    ALTER COLUMN order_no SET DEFAULT (
        'CD' || to_char(NOW() AT TIME ZONE 'UTC', 'YYYYMMDD')
        || lpad(floor(random() * 1000000000000)::bigint::text, 12, '0')
    ),
    ALTER COLUMN order_no SET NOT NULL,
    ADD CONSTRAINT crypto_deposits_order_no_key UNIQUE (order_no),
    DROP CONSTRAINT crypto_deposits_tx_hash_key,
    ADD CONSTRAINT crypto_deposits_tx_hash_deposit_address_key UNIQUE (tx_hash, deposit_address);

ALTER TABLE crypto_deposit_addresses
    ADD COLUMN scan_cursor_ms  BIGINT CHECK (scan_cursor_ms >= 0),
    ADD COLUMN last_scanned_at TIMESTAMPTZ;

CREATE INDEX idx_crypto_deposit_addresses_scan_order
    ON crypto_deposit_addresses (last_scanned_at ASC NULLS FIRST, id);

CREATE TABLE crypto_deposit_scan_cursors (
    name            VARCHAR(64)  PRIMARY KEY,
    cursor_ms       BIGINT       NOT NULL CHECK (cursor_ms >= 0),
    last_scanned_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE crypto_deposit_anomalies (
    id         BIGSERIAL     PRIMARY KEY,
    tx_hash    VARCHAR(100)  NOT NULL,
    to_address VARCHAR(64)   NOT NULL,
    reason     VARCHAR(32)   NOT NULL,
    amount_raw VARCHAR(80)   NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    UNIQUE (tx_hash, to_address, reason)
);
