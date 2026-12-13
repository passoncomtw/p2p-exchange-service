ALTER TABLE fiat_deposits DROP CONSTRAINT IF EXISTS fiat_deposits_status_check;

ALTER TABLE fiat_deposits
    ADD CONSTRAINT fiat_deposits_status_check
    CHECK (status IN ('pending', 'paid', 'failed', 'expired', 'cancelled'));
