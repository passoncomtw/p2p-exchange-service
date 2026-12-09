-- ============================================================
-- 009_backend_admin_access.sql
-- 後台管理員角色權限、帳號狀態、首次改密碼與登入紀錄。
--
-- 1. 角色改為 super / cs / finance：既有 'admin' 轉為 'super'；
--    移除預設值，新增帳號必須明確指定角色。
--    若存在其他角色值，CHECK 約束會讓 migration 失敗並停止，不自動修資料。
-- 2. 新增 name、status、token_version、must_change_password 欄位。
--    token_version 於變更角色、停用、改密碼、重設密碼時遞增，用來撤銷既有 token。
-- 3. 只有仍使用 002 種子密碼雜湊的 admin001 標記為須改密碼；
--    已自行改過密碼的環境不受影響。
-- 4. 新增 backend_login_logs 記錄登入成功與失敗。
-- ============================================================

UPDATE backend_users SET role = 'super' WHERE role = 'admin';

ALTER TABLE backend_users ALTER COLUMN role DROP DEFAULT;

ALTER TABLE backend_users
    ADD CONSTRAINT backend_users_role_check CHECK (role IN ('super', 'cs', 'finance'));

ALTER TABLE backend_users
    ADD COLUMN name                 VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN status               VARCHAR(20)  NOT NULL DEFAULT 'active',
    ADD COLUMN token_version        BIGINT       NOT NULL DEFAULT 0,
    ADD COLUMN must_change_password BOOLEAN      NOT NULL DEFAULT FALSE;

ALTER TABLE backend_users
    ADD CONSTRAINT backend_users_status_check CHECK (status IN ('active', 'disabled'));

UPDATE backend_users
SET must_change_password = TRUE
WHERE username = 'admin001'
  AND password_hash = '$2a$10$.Zx8F47CI7bDYThzHy4NeuOUz.WLLZ/lFoxkpNRe7uVxJht5cSJM6';

CREATE TABLE backend_login_logs (
    id              BIGSERIAL    PRIMARY KEY,
    backend_user_id BIGINT       REFERENCES backend_users(id),
    username        VARCHAR(50)  NOT NULL,
    success         BOOLEAN      NOT NULL,
    reason          VARCHAR(30)  NOT NULL DEFAULT '',
    ip              VARCHAR(64)  NOT NULL DEFAULT '',
    forwarded_for   VARCHAR(255) NOT NULL DEFAULT '',
    user_agent      VARCHAR(255) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_backend_login_logs_user_created
    ON backend_login_logs (backend_user_id, created_at DESC);
