-- Upgrades a database created by the first version of migrations.sql.
-- A new database does not need this file. Run it once.
BEGIN;

ALTER TABLE users
    ALTER COLUMN created_at TYPE TIMESTAMPTZ;

ALTER TABLE otp_codes
    ALTER COLUMN created_at TYPE TIMESTAMPTZ,
    ALTER COLUMN expires_at TYPE TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS attempts INT NOT NULL DEFAULT 0;

-- Old expiry times were stored without a time zone and cannot be trusted.
UPDATE otp_codes SET used = TRUE WHERE used = FALSE;

-- Rewrite Iranian mobiles to +989xxxxxxxxx, the form the service now looks up.
-- If one person registered under two forms of a number, this fails on the
-- unique constraint and nothing is changed: resolve the duplicate, then rerun.
UPDATE users
SET phone = '+98' || right(phone, 10)
WHERE phone ~ '^(0098|98|0)?9[0-9]{9}$';

COMMIT;
