CREATE TABLE IF NOT EXISTS passkeys (
    id BYTEA PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    -- webauthn.Credential as JSON: public key, sign count, transports, AAGUID, flags.
    credential JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS passkeys_account_idx ON passkeys(account_id);
