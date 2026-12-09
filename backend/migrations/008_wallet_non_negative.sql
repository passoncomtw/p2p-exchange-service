-- ============================================================
-- 008_wallet_non_negative.sql
-- 錢包可用額度（available_balance）與鎖定額度（frozen_balance）不得為負。
--
-- 應用層已以條件式 UPDATE 與影響列數守住每一次扣減，這裡再以資料庫約束兜底：
-- 任何遺漏守衛的寫入都會讓整筆交易失敗，而不是寫出負餘額。
--
-- 先以 NOT VALID 加上約束（只檢查之後的寫入），再 VALIDATE 檢查既有資料；
-- 既有資料若有負值，VALIDATE 會失敗並讓 migration 停止，不自動修正資料。
-- 開頭先 DROP ... IF EXISTS，讓本檔在部分套用後可安全重跑。
--
-- 回復方式：ALTER TABLE wallets DROP CONSTRAINT IF EXISTS wallets_balances_non_negative;
-- ============================================================

ALTER TABLE wallets DROP CONSTRAINT IF EXISTS wallets_balances_non_negative;

ALTER TABLE wallets ADD CONSTRAINT wallets_balances_non_negative
    CHECK (available_balance >= 0 AND frozen_balance >= 0) NOT VALID;

ALTER TABLE wallets VALIDATE CONSTRAINT wallets_balances_non_negative;
