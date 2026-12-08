-- ============================================================
-- 012_merchants.sql
-- 商家身分、營運開通與商家登入（issue #37 第一階段）。
--
-- 1. merchants：營運開通的商家。每個商家對應一筆專屬 app_users 列（app_user_id，唯一且必填），
--    該列不連結任何既有帳號，password_hash 為不可用值，無法經 App 登入。
--    商家的密碼、狀態、token_version、須改密碼、二次驗證資料只存在本表。
--    - status：pending（待啟用）、active（正常）、suspended（停權）；
--      停權時 status_before_suspend 記錄停權前狀態（pending 或 active），復權時回到該狀態。
--    - login_email 以 lower(btrim()) 唯一，且寫入時即為正規化後的值；商戶名稱以 lower(btrim()) 唯一。
--    - totp_secret_enc 為加密後的二次驗證秘密（不存明文）；totp_last_step 為最後接受的時間步，用於拒絕重複使用。
--    - failed_attempts / locked_until：登入與二次驗證失敗計數與鎖定時間。
--    - token_version 於停權、復權、重設密碼、重設二次驗證、改密碼、完成綁定時遞增，用來撤銷既有 token。
-- 2. merchant_operation_logs：營運對商家的每次寫入操作各一筆，與操作同一交易寫入；應用層只新增。
--
-- 回復方式：
--   DROP TABLE IF EXISTS merchant_operation_logs;
--   DROP TABLE IF EXISTS merchants;
--   （開通時建立的 app_users 列以 username LIKE 'merchant_%' 且 password_hash = '!merchant' 辨識，需人工確認後處理）
-- ============================================================

CREATE TABLE merchants (
    id                    BIGSERIAL    PRIMARY KEY,
    app_user_id           BIGINT       NOT NULL UNIQUE REFERENCES app_users(id),
    name                  VARCHAR(100) NOT NULL,
    legal_entity          VARCHAR(100) NOT NULL,
    tax_id                VARCHAR(8)   NOT NULL,
    contact_name          VARCHAR(50)  NOT NULL,
    contact_phone         VARCHAR(30)  NOT NULL,
    login_email           VARCHAR(255) NOT NULL,
    password_hash         VARCHAR(255) NOT NULL,
    must_change_password  BOOLEAN      NOT NULL DEFAULT TRUE,
    status                VARCHAR(20)  NOT NULL DEFAULT 'pending',
    status_before_suspend VARCHAR(20),
    token_version         BIGINT       NOT NULL DEFAULT 0,
    totp_secret_enc       BYTEA,
    totp_confirmed        BOOLEAN      NOT NULL DEFAULT FALSE,
    totp_last_step        BIGINT,
    failed_attempts       INTEGER      NOT NULL DEFAULT 0,
    locked_until          TIMESTAMPTZ,
    created_by            BIGINT       NOT NULL REFERENCES backend_users(id),
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT merchants_status_check CHECK (status IN ('pending', 'active', 'suspended')),
    CONSTRAINT merchants_status_before_suspend_check CHECK (
        (status = 'suspended' AND status_before_suspend IN ('pending', 'active'))
        OR (status <> 'suspended' AND status_before_suspend IS NULL)
    ),
    -- 正常（含停權前為正常）的商家必須已改密碼並完成二次驗證綁定。
    CONSTRAINT merchants_active_requires_setup CHECK (
        COALESCE(status_before_suspend, status) <> 'active'
        OR (NOT must_change_password AND totp_confirmed)
    ),
    CONSTRAINT merchants_totp_confirmed_requires_secret CHECK (NOT totp_confirmed OR totp_secret_enc IS NOT NULL),
    CONSTRAINT merchants_tax_id_format CHECK (tax_id ~ '^[0-9]{8}$'),
    CONSTRAINT merchants_login_email_normalized CHECK (login_email = lower(btrim(login_email)) AND login_email <> ''),
    CONSTRAINT merchants_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT merchants_failed_attempts_non_negative CHECK (failed_attempts >= 0)
);

CREATE UNIQUE INDEX merchants_login_email_key ON merchants (lower(btrim(login_email)));
CREATE UNIQUE INDEX merchants_name_key ON merchants (lower(btrim(name)));
CREATE INDEX idx_merchants_status ON merchants (status, id DESC);

CREATE TABLE merchant_operation_logs (
    id            BIGSERIAL   PRIMARY KEY,
    merchant_id   BIGINT      NOT NULL REFERENCES merchants(id),
    action        VARCHAR(20) NOT NULL,
    status_before VARCHAR(20) NOT NULL DEFAULT '',
    status_after  VARCHAR(20) NOT NULL,
    operator_id   BIGINT      NOT NULL REFERENCES backend_users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT merchant_operation_logs_action_check
        CHECK (action IN ('create', 'suspend', 'resume', 'reset_password', 'reset_totp'))
);

CREATE INDEX idx_merchant_operation_logs_merchant_created
    ON merchant_operation_logs (merchant_id, created_at DESC);
