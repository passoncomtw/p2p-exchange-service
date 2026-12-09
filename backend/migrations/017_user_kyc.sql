-- ============================================================
-- 017_user_kyc.sql
-- App 使用者實名認證（issue #35）。
--
-- 1. user_kyc：每位使用者一列（沒有列代表未送出）。
--    - status：pending（審核中）、approved（已通過）、rejected（已駁回）。
--      只能 未送出|rejected -> pending -> approved|rejected；approved 本版不可撤銷。
--    - 姓名、身分證字號、正反面照片皆以 AES-256-GCM 加密後存 BYTEA（nonce || 密文），
--      附加資料綁定使用者 ID 與欄位名稱；資料庫不存任何明文。照片格式只存 MIME 類型。
--    - 審核欄位：pending 時皆為 NULL；approved 有審核時間與審核人；rejected 另有駁回原因。
--    - 商家專屬帳號（merchants.app_user_id）不使用本表，開通即視為通過。
-- 2. user_kyc_review_logs：每次通過或駁回一筆（審核人、時間、原因），與審核同一交易寫入；應用層只新增。
-- 3. user_kyc_access_logs：後台每次查看實名詳情或照片一筆（管理員、對象、資源、時間），
--    在回傳資料前寫入；應用層只新增。
--
-- 回復方式：
--   DROP TABLE IF EXISTS user_kyc_access_logs;
--   DROP TABLE IF EXISTS user_kyc_review_logs;
--   DROP TABLE IF EXISTS user_kyc;
-- ============================================================

CREATE TABLE user_kyc (
    user_id          BIGINT       PRIMARY KEY REFERENCES app_users(id),
    status           VARCHAR(10)  NOT NULL,
    name_enc         BYTEA        NOT NULL,
    id_number_enc    BYTEA        NOT NULL,
    front_photo_enc  BYTEA        NOT NULL,
    front_photo_mime VARCHAR(20)  NOT NULL,
    back_photo_enc   BYTEA        NOT NULL,
    back_photo_mime  VARCHAR(20)  NOT NULL,
    submitted_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    reviewed_at      TIMESTAMPTZ,
    reviewed_by      BIGINT       REFERENCES backend_users(id),
    reject_reason    VARCHAR(100),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT user_kyc_status_check CHECK (status IN ('pending', 'approved', 'rejected')),
    CONSTRAINT user_kyc_photo_mime_check CHECK (
        front_photo_mime IN ('image/jpeg', 'image/png') AND back_photo_mime IN ('image/jpeg', 'image/png')
    ),
    CONSTRAINT user_kyc_review_consistent CHECK (
        (status = 'pending' AND reviewed_at IS NULL AND reviewed_by IS NULL AND reject_reason IS NULL)
        OR (status = 'approved' AND reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL AND reject_reason IS NULL)
        OR (status = 'rejected' AND reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL AND btrim(reject_reason) <> '')
    )
);

CREATE INDEX idx_user_kyc_status_submitted ON user_kyc (status, submitted_at DESC);

CREATE TABLE user_kyc_review_logs (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES app_users(id),
    action      VARCHAR(10)  NOT NULL CHECK (action IN ('approve', 'reject')),
    reason      VARCHAR(100) NOT NULL DEFAULT '',
    operator_id BIGINT       NOT NULL REFERENCES backend_users(id),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT user_kyc_review_logs_reject_reason CHECK (action <> 'reject' OR btrim(reason) <> '')
);

CREATE INDEX idx_user_kyc_review_logs_user_created ON user_kyc_review_logs (user_id, created_at DESC);

CREATE TABLE user_kyc_access_logs (
    id          BIGSERIAL   PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES app_users(id),
    resource    VARCHAR(20) NOT NULL CHECK (resource IN ('detail', 'photo_front', 'photo_back')),
    operator_id BIGINT      NOT NULL REFERENCES backend_users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_kyc_access_logs_user_created ON user_kyc_access_logs (user_id, created_at DESC);
