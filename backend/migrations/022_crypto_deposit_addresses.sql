-- ============================================================
-- 022_crypto_deposit_addresses.sql
-- 鏈上 USDT 充值：每位使用者的專屬充值地址（issue #25）。
--
-- 地址由帳戶層擴充公鑰（xpub）以非硬化路徑 xpub/0/{derivation_index} 派生，服務端不存任何私鑰。
-- derivation_index 取自 crypto_deposit_address_index_seq；派生無效的索引直接略過，序號可能不連續。
-- xpub_fingerprint 為 hex(SHA-256(chain code || 壓縮公鑰))，用於啟動時確認設定的 xpub 與既有地址一致。
-- user_id 外鍵不串聯刪除：已配發地址的使用者不可被刪除，避免地址與使用者對應遺失。
--
-- 回復方式：
--   DROP TABLE IF EXISTS crypto_deposit_addresses;
--   DROP SEQUENCE IF EXISTS crypto_deposit_address_index_seq;
-- ============================================================

CREATE SEQUENCE crypto_deposit_address_index_seq
    AS INTEGER
    MINVALUE 0
    MAXVALUE 2147483647
    START WITH 0
    NO CYCLE;

CREATE TABLE crypto_deposit_addresses (
    id               BIGSERIAL    PRIMARY KEY,
    user_id          BIGINT       NOT NULL REFERENCES app_users(id),
    chain            VARCHAR(16)  NOT NULL,
    address          VARCHAR(64)  NOT NULL UNIQUE,
    derivation_index INTEGER      NOT NULL UNIQUE CHECK (derivation_index BETWEEN 0 AND 2147483647),
    xpub_fingerprint CHAR(64)     NOT NULL CHECK (xpub_fingerprint ~ '^[0-9a-f]{64}$'),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, chain)
);
