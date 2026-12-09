-- ============================================================
-- 013_merchant_wallets.sql
-- 商家業務（issue #37 第二階段）：為既有商家補建 USDT 錢包。
--
-- 之後開通的商家在開通交易內即建立 USDT 錢包；本檔只回填 012 之後、本版之前已開通的商家。
-- 餘額為零、不寫帳本；已有錢包者不變（ON CONFLICT DO NOTHING），重複執行結果相同。
--
-- 回復方式：不需回復（空錢包不影響任何既有資料）；若要移除，需人工確認該錢包餘額為零且無帳本後再刪除。
-- ============================================================

INSERT INTO wallets (user_id, currency, available_balance, frozen_balance)
SELECT m.app_user_id, 'USDT', 0, 0
FROM merchants m
ON CONFLICT (user_id, currency) DO NOTHING;
