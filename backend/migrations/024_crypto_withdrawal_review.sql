-- ============================================================
-- 024_crypto_withdrawal_review.sql
-- 鏈上 USDT 提幣：審核狀態、提幣訂單編號、平台手續費與審核紀錄（issue #27）。
--
-- crypto_withdrawals.status：
--   pending_review — 已鎖定額度，等待後台審核（建立時金額超過自動通過門檻）
--   approved       — 已通過（自動或人工），等待出金程序認領
--   sending        — 已認領；簽章後先寫入 tx_hash 與 tx_expiration 再廣播，等待固化收據
--   broadcasting   — 僅既有資料：本次升級前已認領的提領，依固化收據完成或失敗
--   confirmed      — 固化收據成功，鎖定額度已扣除
--   failed         — 簽章前失敗、固化收據失敗，或交易確定過期未上鏈；鎖定額度全額退回可用
--   rejected       — 後台駁回；鎖定額度全額退回可用
-- 預設值為 pending_review。'pending' 不再是合法狀態。
--
-- 新增欄位：
--   order_no      提幣訂單編號，"CW" + 建立日期（UTC，YYYYMMDD）+ 12 位亂數，唯一；既有列依 created_at 回填。
--                 欄位預設值以相同格式產生。
--   fee           平台手續費（USDT），建立時取自系統設定並保存在單上；鏈上送出 amount - fee。既有列為 0。
--   approval_mode 通過方式：auto（門檻以下自動通過）、manual（後台人工通過）、legacy（升級前已進入出金流程的既有資料）。
--   reviewed_by   審核的後台帳號；reviewed_at 審核時間；reject_reason 駁回原因（顯示給使用者）。
--
-- 既有資料：
--   pending                         → pending_review（fee 0，須經後台審核才會出金）
--   broadcasting / confirmed / failed → approval_mode = legacy
--
-- 回復方式：
--   程式回退後，舊版程式會把 pending 視為待廣播。回退前須先人工處理 pending_review、approved 與 sending 的提幣，
--   不得以 UPDATE 將其自動轉回 pending：
--     pending_review、approved：人工決定駁回（解除鎖定）或待新版處理，舊版程式不可廣播；
--     sending：須依 tx_hash 查鏈上結果後人工完成扣除或解除鎖定。
--   處理完成後：
--   ALTER TABLE crypto_withdrawals
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_status_check,
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_approval_mode_check,
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_approved_mode_check,
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_broadcasting_legacy_check,
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_manual_reviewer_check,
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_rejected_check,
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_fee_check,
--       DROP CONSTRAINT IF EXISTS crypto_withdrawals_order_no_key,
--       DROP COLUMN IF EXISTS order_no, DROP COLUMN IF EXISTS fee, DROP COLUMN IF EXISTS approval_mode,
--       DROP COLUMN IF EXISTS reviewed_by, DROP COLUMN IF EXISTS reviewed_at, DROP COLUMN IF EXISTS reject_reason;
--   ALTER TABLE crypto_withdrawals ALTER COLUMN status SET DEFAULT 'pending',
--       ADD CONSTRAINT crypto_withdrawals_status_check CHECK (status IN ('pending', 'broadcasting', 'confirmed', 'failed'));
-- ============================================================

ALTER TABLE crypto_withdrawals
    DROP CONSTRAINT crypto_withdrawals_status_check;

ALTER TABLE crypto_withdrawals
    ADD COLUMN order_no      VARCHAR(30),
    ADD COLUMN fee           NUMERIC(38, 18) NOT NULL DEFAULT 0,
    ADD COLUMN approval_mode VARCHAR(10),
    ADD COLUMN reviewed_by   BIGINT REFERENCES backend_users(id),
    ADD COLUMN reviewed_at   TIMESTAMPTZ,
    ADD COLUMN reject_reason VARCHAR(100);

UPDATE crypto_withdrawals SET status = 'pending_review', updated_at = NOW() WHERE status = 'pending';

UPDATE crypto_withdrawals SET approval_mode = 'legacy' WHERE status IN ('broadcasting', 'confirmed', 'failed');

UPDATE crypto_withdrawals
SET order_no = 'CW' || to_char(created_at AT TIME ZONE 'UTC', 'YYYYMMDD')
               || lpad(floor(random() * 1000000000000)::bigint::text, 12, '0');

-- 亂數重複時重新產生，直到所有既有列的編號皆不同。
DO $$
BEGIN
    LOOP
        UPDATE crypto_withdrawals w
        SET order_no = 'CW' || to_char(w.created_at AT TIME ZONE 'UTC', 'YYYYMMDD')
                       || lpad(floor(random() * 1000000000000)::bigint::text, 12, '0')
        WHERE w.id IN (
            SELECT id FROM (
                SELECT id, ROW_NUMBER() OVER (PARTITION BY order_no ORDER BY id) AS rn
                FROM crypto_withdrawals
            ) ranked
            WHERE ranked.rn > 1
        );
        EXIT WHEN NOT FOUND;
    END LOOP;
END $$;

ALTER TABLE crypto_withdrawals
    ALTER COLUMN order_no SET DEFAULT (
        'CW' || to_char(NOW() AT TIME ZONE 'UTC', 'YYYYMMDD')
        || lpad(floor(random() * 1000000000000)::bigint::text, 12, '0')
    ),
    ALTER COLUMN order_no SET NOT NULL,
    ALTER COLUMN status SET DEFAULT 'pending_review',
    ADD CONSTRAINT crypto_withdrawals_order_no_key UNIQUE (order_no),
    ADD CONSTRAINT crypto_withdrawals_status_check CHECK (status IN (
        'pending_review', 'approved', 'sending', 'broadcasting', 'confirmed', 'failed', 'rejected'
    )),
    ADD CONSTRAINT crypto_withdrawals_approval_mode_check CHECK (
        approval_mode IS NULL OR approval_mode IN ('auto', 'manual', 'legacy')
    ),
    ADD CONSTRAINT crypto_withdrawals_approved_mode_check CHECK (
        status NOT IN ('approved', 'sending') OR COALESCE(approval_mode IN ('auto', 'manual'), FALSE)
    ),
    ADD CONSTRAINT crypto_withdrawals_broadcasting_legacy_check CHECK (
        status <> 'broadcasting' OR COALESCE(approval_mode = 'legacy', FALSE)
    ),
    ADD CONSTRAINT crypto_withdrawals_manual_reviewer_check CHECK (
        approval_mode IS DISTINCT FROM 'manual' OR (reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    ),
    ADD CONSTRAINT crypto_withdrawals_rejected_check CHECK (
        status <> 'rejected'
        OR (reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reject_reason IS NOT NULL AND btrim(reject_reason) <> '')
    ),
    ADD CONSTRAINT crypto_withdrawals_fee_check CHECK (fee >= 0 AND fee < amount);

CREATE INDEX idx_crypto_withdrawals_user_status ON crypto_withdrawals (user_id, status);
