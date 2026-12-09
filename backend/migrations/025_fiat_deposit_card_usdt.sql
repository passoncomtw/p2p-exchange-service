-- ============================================================
-- 025_fiat_deposit_card_usdt.sql
-- 綠界信用卡充值取得 USDT（issue #29）。
--
-- fiat_deposits（充值訂單；amount 仍為新台幣整數元）新增欄位，舊列一律可空：
--   exchange_rate   建立時固定的匯率（1 USDT 可換多少 TWD），取自 exchange_rate_syncs
--   rate_record_id  所用匯率紀錄（exchange_rate_syncs.id）
--   rate_source     所用匯率來源
--   locked_usdt     建立時鎖定的 USDT（L = amount ÷ exchange_rate，無條件捨去到 18 位）
--   credited_usdt   入帳的 USDT（實付換算，不超過 L）
--   paid_amount     綠界查詢確認的實付新台幣
--   expires_at      付款期限；逾期且向綠界確認未付款後轉為 expired 並移除鎖定
--   notified_at     最近一次收到付款未成功通知的時間（不結案）
--
-- status：
--   pending  待付款（鎖定 L）
--   paid     已入帳（鎖定移除 L、可用增加入帳數量）
--   failed   未完成：付款方式不是信用卡或實付換算為 0（鎖定已移除），或改版前未完成的舊單
--   expired  未完成：逾期且綠界確認未付款（鎖定已移除）
--
-- 每位使用者同時最多一筆 pending（uq_fiat_deposits_one_pending）。
--
-- 既有資料：改版前的 pending 沒有匯率與鎖定，轉為 failed（改版前未完成，可由 exchange_rate IS NULL 辨識），
-- 之後才到的付款走逾期付款異常，不入帳。
--
-- wallet_ledgers.type 新增充值流水（ref_order_no 為充值訂單的 merchant_trade_no）：
--   fiat_dep_lock     建立充值訂單，鎖定 +L，balance_after 為鎖定額度
--   fiat_dep_credit   付款成功入帳，可用 +入帳數量，balance_after 為可用額度
--   fiat_dep_release  移除該筆鎖定 -L（入帳、未完成或逾期），balance_after 為鎖定額度
--
-- payment_anomalies.type 新增（order_id 為空代表充值訂單）：
--   wrong_payment_type  綠界確認的付款方式不是信用卡
--   callback_missing    逾期後綠界查詢為已付款，但寬限時間內仍未收到付款通知（不入帳也不移除鎖定，交人工）
--
-- 鎖定的 USDT 沒有鏈上支撐：本版沿用手動入金的增發做法，平台虛擬餘額含未付款的鎖定。
--
-- 回復方式（舊版程式不會寫入新狀態與新流水類型；回退前須先人工處理 pending 的充值訂單，
-- 並確認沒有 expired 列與新類型流水、異常，否則下列 CHECK 會失敗）：
--   DROP INDEX IF EXISTS uq_fiat_deposits_one_pending;
--   DROP INDEX IF EXISTS idx_fiat_deposits_pending_expires;
--   ALTER TABLE fiat_deposits DROP CONSTRAINT IF EXISTS fiat_deposits_status_check;
--   ALTER TABLE fiat_deposits ADD CONSTRAINT fiat_deposits_status_check CHECK (status IN ('pending', 'paid', 'failed'));
--   ALTER TABLE fiat_deposits DROP COLUMN IF EXISTS exchange_rate, DROP COLUMN IF EXISTS rate_record_id,
--       DROP COLUMN IF EXISTS rate_source, DROP COLUMN IF EXISTS locked_usdt, DROP COLUMN IF EXISTS credited_usdt,
--       DROP COLUMN IF EXISTS paid_amount, DROP COLUMN IF EXISTS expires_at, DROP COLUMN IF EXISTS notified_at;
--   ALTER TABLE wallet_ledgers DROP CONSTRAINT IF EXISTS wallet_ledgers_type_check;
--   ALTER TABLE wallet_ledgers ADD CONSTRAINT wallet_ledgers_type_check CHECK (type IN (
--       'deposit', 'withdraw', 'freeze', 'unfreeze', 'transfer_in', 'transfer_out', 'fee_deduct',
--       'crypto_deposit', 'crypto_withdraw', 'fiat_deposit', 'fiat_withdraw'));
--   ALTER TABLE payment_anomalies DROP CONSTRAINT IF EXISTS payment_anomalies_type_check;
--   ALTER TABLE payment_anomalies ADD CONSTRAINT payment_anomalies_type_check CHECK (type IN ('late_payment', 'amount_mismatch'));
-- ============================================================

ALTER TABLE fiat_deposits
    ADD COLUMN exchange_rate  NUMERIC(20, 8),
    ADD COLUMN rate_record_id BIGINT REFERENCES exchange_rate_syncs(id),
    ADD COLUMN rate_source    VARCHAR(30),
    ADD COLUMN locked_usdt    NUMERIC(38, 18),
    ADD COLUMN credited_usdt  NUMERIC(38, 18),
    ADD COLUMN paid_amount    NUMERIC(38, 18),
    ADD COLUMN expires_at     TIMESTAMPTZ,
    ADD COLUMN notified_at    TIMESTAMPTZ;

UPDATE fiat_deposits SET status = 'failed', updated_at = NOW() WHERE status = 'pending';

ALTER TABLE fiat_deposits DROP CONSTRAINT IF EXISTS fiat_deposits_status_check;

ALTER TABLE fiat_deposits
    ADD CONSTRAINT fiat_deposits_status_check CHECK (status IN ('pending', 'paid', 'failed', 'expired'));

CREATE UNIQUE INDEX uq_fiat_deposits_one_pending ON fiat_deposits (user_id) WHERE status = 'pending';

CREATE INDEX idx_fiat_deposits_pending_expires ON fiat_deposits (expires_at) WHERE status = 'pending';

ALTER TABLE wallet_ledgers DROP CONSTRAINT IF EXISTS wallet_ledgers_type_check;

ALTER TABLE wallet_ledgers
    ADD CONSTRAINT wallet_ledgers_type_check CHECK (type IN (
        'deposit', 'withdraw',
        'freeze', 'unfreeze',
        'transfer_in', 'transfer_out',
        'fee_deduct',
        'crypto_deposit', 'crypto_withdraw',
        'fiat_deposit', 'fiat_withdraw',
        'fiat_dep_lock', 'fiat_dep_credit', 'fiat_dep_release'
    ));

ALTER TABLE payment_anomalies DROP CONSTRAINT IF EXISTS payment_anomalies_type_check;

ALTER TABLE payment_anomalies
    ADD CONSTRAINT payment_anomalies_type_check CHECK (type IN (
        'late_payment', 'amount_mismatch', 'wrong_payment_type', 'callback_missing'
    ));
