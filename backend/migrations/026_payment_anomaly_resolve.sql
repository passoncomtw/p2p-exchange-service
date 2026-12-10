-- ============================================================
-- 026_payment_anomaly_resolve.sql
-- 付款異常可由後台標記為已處理（只記錄處理結果，不動任何餘額、訂單或充值訂單）。
--
-- payment_anomalies 新增欄位：
--   status        pending（待處理，預設）或 resolved（已處理）；既有列一律為 pending
--   resolved_by   標記處理的後台管理員（backend_users.id）
--   resolved_at   標記處理的時間
--   resolve_note  處理說明（去除前後空白後 1-200 字，由應用層檢查字數）
--
-- 一致性（payment_anomalies_resolve_check）：
--   pending   resolved_by、resolved_at、resolve_note 皆為 NULL
--   resolved  三者皆不為 NULL，且 resolve_note 去除前後空白後不為空字串
--
-- 已處理不可改回待處理（應用層只做 pending -> resolved 的條件式 UPDATE）。
-- 去重條件 payment_anomalies_dedup 不變：同一筆付款即使已處理，也不會再新增異常。
--
-- 回復方式（舊版程式不會讀寫新欄位）：
--   DROP INDEX IF EXISTS idx_payment_anomalies_status_created_at;
--   ALTER TABLE payment_anomalies DROP CONSTRAINT IF EXISTS payment_anomalies_resolve_check;
--   ALTER TABLE payment_anomalies DROP CONSTRAINT IF EXISTS payment_anomalies_status_check;
--   ALTER TABLE payment_anomalies DROP COLUMN IF EXISTS resolve_note, DROP COLUMN IF EXISTS resolved_at,
--       DROP COLUMN IF EXISTS resolved_by, DROP COLUMN IF EXISTS status;
-- ============================================================

ALTER TABLE payment_anomalies
    ADD COLUMN status       VARCHAR(10)  NOT NULL DEFAULT 'pending',
    ADD COLUMN resolved_by  BIGINT       REFERENCES backend_users(id),
    ADD COLUMN resolved_at  TIMESTAMPTZ,
    ADD COLUMN resolve_note VARCHAR(200);

ALTER TABLE payment_anomalies
    ADD CONSTRAINT payment_anomalies_status_check CHECK (status IN ('pending', 'resolved'));

ALTER TABLE payment_anomalies
    ADD CONSTRAINT payment_anomalies_resolve_check CHECK (
        (status = 'pending' AND resolved_by IS NULL AND resolved_at IS NULL AND resolve_note IS NULL)
        OR (status = 'resolved' AND resolved_by IS NOT NULL AND resolved_at IS NOT NULL
            AND resolve_note IS NOT NULL AND btrim(resolve_note) <> '')
    );

CREATE INDEX idx_payment_anomalies_status_created_at ON payment_anomalies (status, created_at DESC, id DESC);
