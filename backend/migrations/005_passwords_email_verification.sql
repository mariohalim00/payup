ALTER TABLE accounts ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ;
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS password_hash TEXT;

-- Accounts that already proved their email through a magic link are verified.
UPDATE accounts SET email_verified_at = (
    SELECT MIN(consumed_at) FROM magic_link_tokens WHERE account_id = accounts.id
)
WHERE email_verified_at IS NULL
  AND EXISTS (SELECT 1 FROM magic_link_tokens WHERE account_id = accounts.id AND consumed_at IS NOT NULL);
