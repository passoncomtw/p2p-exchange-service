-- ============================================================
-- 021_crypto_withdrawal_tx_expiration.sql
-- 鏈上 USDT 提領：記錄已簽章交易的到期時間（issue #25）。
--
-- crypto_withdrawals.tx_expiration：已簽章交易 raw_data 的 expiration，與 tx_hash 在廣播前一併寫入。
-- 確認流程以此判斷交易是否已不可能上鏈。未簽章的記錄為 NULL。
--
-- 回復方式：
--   ALTER TABLE crypto_withdrawals DROP COLUMN IF EXISTS tx_expiration;
-- ============================================================

ALTER TABLE crypto_withdrawals
    ADD COLUMN tx_expiration TIMESTAMPTZ;
