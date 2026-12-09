-- ============================================================
-- 018_order_payments.sql
-- 購買訂單的綠界付款（issue #41）。
--
-- 1. orders.payment_channel：訂單的付款管道，建單時決定、之後不變。
--    manual（買方自行標記已付款，既有訂單皆為此值）、ecpay（只能由綠界付款確認轉為已付款）。
-- 2. order_payments：訂單的綠界付款嘗試，每次選擇付款方式建立一筆。
--    - method：atm（ATM 虛擬帳號）、credit（信用卡）。
--    - merchant_trade_no：送綠界的交易號（全表唯一）；amount 為新台幣整數元。
--    - status：pending（等待付款）、paid（已確認付款）、void（已改用其他付款方式或訂單已由其他嘗試付款）。
--      同一訂單最多一筆 pending。
--    - gateway_trade_no：綠界交易編號，確認付款時寫入（唯一）。
--    - bank_code、virtual_account、expire_at：ATM 取號結果。
-- 3. payment_anomalies：需人工處理的付款紀錄，應用層只新增。
--    - type：late_payment（訂單已不在待付款或該付款嘗試已非有效時收到付款）、
--      amount_mismatch（綠界確認的付款金額與應付金額不符）。
--    - order_id：訂單付款時為訂單 ID；法幣入金為 NULL。amount 為綠界確認的金額。
--    - 同一交易號、類型與綠界交易編號只記一筆。
--
-- 回復方式：
--   DROP TABLE IF EXISTS payment_anomalies;
--   DROP TABLE IF EXISTS order_payments;
--   ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_payment_channel_check;
--   ALTER TABLE orders DROP COLUMN IF EXISTS payment_channel;
-- ============================================================

ALTER TABLE orders
    ADD COLUMN payment_channel VARCHAR(10) NOT NULL DEFAULT 'manual';

ALTER TABLE orders
    ADD CONSTRAINT orders_payment_channel_check CHECK (payment_channel IN ('manual', 'ecpay'));

CREATE TABLE order_payments (
    id                BIGSERIAL    PRIMARY KEY,
    order_id          BIGINT       NOT NULL REFERENCES orders(id),
    method            VARCHAR(10)  NOT NULL,
    merchant_trade_no VARCHAR(20)  NOT NULL,
    amount            BIGINT       NOT NULL,
    status            VARCHAR(10)  NOT NULL DEFAULT 'pending',
    gateway_trade_no  VARCHAR(20),
    bank_code         VARCHAR(3),
    virtual_account   VARCHAR(16),
    expire_at         TIMESTAMPTZ,
    paid_at           TIMESTAMPTZ,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT order_payments_merchant_trade_no_key UNIQUE (merchant_trade_no),
    CONSTRAINT order_payments_gateway_trade_no_key UNIQUE (gateway_trade_no),
    CONSTRAINT order_payments_method_check CHECK (method IN ('atm', 'credit')),
    CONSTRAINT order_payments_status_check CHECK (status IN ('pending', 'paid', 'void')),
    CONSTRAINT order_payments_amount_check CHECK (amount > 0),
    CONSTRAINT order_payments_paid_consistent CHECK (
        status <> 'paid' OR (gateway_trade_no IS NOT NULL AND paid_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uq_order_payments_one_pending ON order_payments (order_id) WHERE status = 'pending';
CREATE INDEX idx_order_payments_order_id ON order_payments (order_id, id DESC);

CREATE TABLE payment_anomalies (
    id                BIGSERIAL    PRIMARY KEY,
    order_id          BIGINT       REFERENCES orders(id),
    merchant_trade_no VARCHAR(20)  NOT NULL,
    gateway_trade_no  VARCHAR(20)  NOT NULL,
    type              VARCHAR(20)  NOT NULL,
    amount            BIGINT       NOT NULL,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT payment_anomalies_type_check CHECK (type IN ('late_payment', 'amount_mismatch')),
    CONSTRAINT payment_anomalies_dedup UNIQUE (merchant_trade_no, type, gateway_trade_no)
);

CREATE INDEX idx_payment_anomalies_created_at ON payment_anomalies (created_at DESC, id DESC);
