-- ============================================================
-- 029_withdraw_network_fee.sql
-- 鏈上提幣另收網路費（v1.0.0 B5）。
--
-- system_settings 新增：
--   withdraw_network_fee  鏈上網路費（USDT，固定金額）；預設 0
--
-- crypto_withdrawals 新增：
--   network_fee  建立時取自系統設定並保存在單上的網路費（USDT）；既有列為 0，行為不變。
--
-- 網路費從輸入數量內扣：鎖定仍為 amount；鏈上送出 amount - fee - network_fee。
-- crypto_withdrawals_fee_check 改為 fee >= 0 AND network_fee >= 0 AND fee + network_fee < amount。
--
-- wallet_ledgers.type 新增（其餘沿用 025 清單）：
--   network_fee_deduct  提幣完成時自鎖定扣除網路費 -network_fee，balance_after 為鎖定額度；網路費為 0 時不寫
--
-- 回復方式（舊版程式不會讀寫新欄位，但完成扣除只扣 amount - fee）：
--   回退前先把 withdraw_network_fee 歸 0，並確認沒有 network_fee > 0 且狀態為 pending_review、approved、sending 的提幣。
--   已有 network_fee_deduct 流水時不得還原舊 CHECK，也不得刪除該流水（帳本只新增不修改）；此時只能往前修正。
--   確認沒有 network_fee_deduct 流水後：
--   ALTER TABLE wallet_ledgers DROP CONSTRAINT IF EXISTS wallet_ledgers_type_check;
--   ALTER TABLE wallet_ledgers ADD CONSTRAINT wallet_ledgers_type_check CHECK (type IN (
--       'deposit', 'withdraw', 'freeze', 'unfreeze', 'transfer_in', 'transfer_out', 'fee_deduct',
--       'crypto_deposit', 'crypto_withdraw', 'fiat_deposit', 'fiat_withdraw',
--       'fiat_dep_lock', 'fiat_dep_credit', 'fiat_dep_release'));
--   ALTER TABLE crypto_withdrawals DROP CONSTRAINT IF EXISTS crypto_withdrawals_fee_check;
--   ALTER TABLE crypto_withdrawals ADD CONSTRAINT crypto_withdrawals_fee_check CHECK (fee >= 0 AND fee < amount);
--   ALTER TABLE crypto_withdrawals DROP COLUMN IF EXISTS network_fee;
--   ALTER TABLE system_settings DROP CONSTRAINT IF EXISTS system_settings_withdraw_network_fee;
--   ALTER TABLE system_settings DROP COLUMN IF EXISTS withdraw_network_fee;
-- ============================================================

ALTER TABLE system_settings
    ADD COLUMN withdraw_network_fee NUMERIC(20, 4) NOT NULL DEFAULT 0;

ALTER TABLE system_settings
    ADD CONSTRAINT system_settings_withdraw_network_fee CHECK (withdraw_network_fee >= 0);

ALTER TABLE crypto_withdrawals
    ADD COLUMN network_fee NUMERIC(38, 18) NOT NULL DEFAULT 0;

ALTER TABLE crypto_withdrawals DROP CONSTRAINT IF EXISTS crypto_withdrawals_fee_check;

ALTER TABLE crypto_withdrawals
    ADD CONSTRAINT crypto_withdrawals_fee_check CHECK (fee >= 0 AND network_fee >= 0 AND fee + network_fee < amount);

ALTER TABLE wallet_ledgers DROP CONSTRAINT IF EXISTS wallet_ledgers_type_check;

ALTER TABLE wallet_ledgers
    ADD CONSTRAINT wallet_ledgers_type_check CHECK (type IN (
        'deposit', 'withdraw',
        'freeze', 'unfreeze',
        'transfer_in', 'transfer_out',
        'fee_deduct',
        'crypto_deposit', 'crypto_withdraw',
        'fiat_deposit', 'fiat_withdraw',
        'fiat_dep_lock', 'fiat_dep_credit', 'fiat_dep_release',
        'network_fee_deduct'
    ));
