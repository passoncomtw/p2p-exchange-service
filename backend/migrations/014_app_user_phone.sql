-- ============================================================
-- 014_app_user_phone.sql
-- App 手機號碼註冊與登入（issue #31）。
--
-- 1. app_users 新增：
--    - phone：正規化後的台灣手機號碼（09 開頭 10 碼），可為 NULL，唯一。
--      App 註冊時 username 由伺服器設為同一個正規化號碼；登入時輸入符合手機格式只比對 phone。
--      手機號碼未經簡訊驗證，不代表持有者已驗證。
--    - terms_agreed_at：註冊時同意服務條款的伺服器時間；既有帳號為 NULL。
-- 2. 回填：非商家帳號且 username 完全符合 ^09[0-9]{8}$ 者，phone = username。
--    其他既有帳號（含種子帳號）不變，仍以帳號名登入。
-- 3. 安全檢查：若有非商家帳號的 username 去除空白與連字號後近似手機號碼、
--    但本身不完全符合 ^09[0-9]{8}$（例如 912345678、+886912345678、0912-345-678），
--    本檔以 RAISE EXCEPTION 中止，整個 014 不套用（同一個 simple query 隱含交易），
--    須由營運先決定這些帳號的處置後再執行。
--
-- 回復方式：
--   ALTER TABLE app_users DROP CONSTRAINT IF EXISTS app_users_phone_key,
--                         DROP CONSTRAINT IF EXISTS app_users_phone_format,
--                         DROP COLUMN IF EXISTS phone,
--                         DROP COLUMN IF EXISTS terms_agreed_at;
--   （回復後以手機號碼註冊的帳號仍可用 username（即號碼）登入）
-- ============================================================

DO $$
DECLARE
    ambiguous_count BIGINT;
BEGIN
    SELECT COUNT(*) INTO ambiguous_count
    FROM app_users u
    WHERE NOT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = u.id)
      AND regexp_replace(u.username, '[\s-]', '', 'g') ~ '^(\+?886|0)?9[0-9]{8}$'
      AND u.username !~ '^09[0-9]{8}$';

    IF ambiguous_count > 0 THEN
        RAISE EXCEPTION '014_app_user_phone aborted: % non-merchant app_users have a phone-like username that is not in 09xxxxxxxx form; resolve them before applying', ambiguous_count;
    END IF;
END $$;

ALTER TABLE app_users
    ADD COLUMN phone           VARCHAR(10),
    ADD COLUMN terms_agreed_at TIMESTAMPTZ,
    ADD CONSTRAINT app_users_phone_format CHECK (phone ~ '^09[0-9]{8}$'),
    ADD CONSTRAINT app_users_phone_key UNIQUE (phone);

UPDATE app_users u
SET phone = u.username
WHERE u.username ~ '^09[0-9]{8}$'
  AND NOT EXISTS (SELECT 1 FROM merchants m WHERE m.app_user_id = u.id);
