-- ============================================================
-- 028_fiat_deposit_atm.sql
-- 充值訂單支援 ATM 虛擬帳號與付款頁開啟紀錄（v1.0.0 B4）。
--
-- fiat_deposits 新增欄位：
--   payment_method     付款方式：credit（信用卡）或 atm（ATM 虛擬帳號）；既有列一律為 credit
--   bank_code          ATM 取號結果的銀行代碼（3 位數字）；未取號時為 NULL
--   virtual_account    ATM 取號結果的虛擬帳號（1-16 位數字）；未取號時為 NULL，只寫入一次
--   payment_expire_at  ATM 繳費期限（綠界取號通知的 ExpireDate）；未取號時為 NULL
--   page_opened_at     付款頁第一次送出綠界表單的時間；NULL 代表付款頁從未開啟過，才可重新取得付款連結
--
-- 綠界對同一 MerchantTradeNo 第二次送出表單一律回「訂單編號重覆」，因此付款頁只能成功開啟一次（page_opened_at）。
-- 取號結果只寫入一次（條件 virtual_account IS NULL），並把付款期限 expires_at 延長到繳費期限之後。
--
-- 新欄位皆可空或有預設值，套用後舊版程式照常運作，部署前不需清查。
--
-- 回復方式（舊版程式不會讀寫新欄位；回退前須先人工處理 payment_method = 'atm' 的 pending 充值訂單）：
--   ALTER TABLE fiat_deposits DROP CONSTRAINT IF EXISTS fiat_deposits_payment_method_check;
--   ALTER TABLE fiat_deposits DROP COLUMN IF EXISTS page_opened_at, DROP COLUMN IF EXISTS payment_expire_at,
--       DROP COLUMN IF EXISTS virtual_account, DROP COLUMN IF EXISTS bank_code, DROP COLUMN IF EXISTS payment_method;
-- ============================================================

ALTER TABLE fiat_deposits
    ADD COLUMN payment_method    VARCHAR(10) NOT NULL DEFAULT 'credit',
    ADD COLUMN bank_code         VARCHAR(3),
    ADD COLUMN virtual_account   VARCHAR(16),
    ADD COLUMN payment_expire_at TIMESTAMPTZ,
    ADD COLUMN page_opened_at    TIMESTAMPTZ;

ALTER TABLE fiat_deposits
    ADD CONSTRAINT fiat_deposits_payment_method_check CHECK (payment_method IN ('credit', 'atm'));
