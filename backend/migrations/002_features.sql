CREATE TABLE IF NOT EXISTS accounts (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS accounts_email_ci_idx ON accounts (LOWER(email));
ALTER TABLE members ADD COLUMN IF NOT EXISTS account_id TEXT REFERENCES accounts(id);
CREATE INDEX IF NOT EXISTS members_account_id_idx ON members(account_id);

ALTER TABLE expenses ADD COLUMN IF NOT EXISTS split_method TEXT NOT NULL DEFAULT 'equal';
ALTER TABLE expenses ADD COLUMN IF NOT EXISTS split_data JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE expenses ADD COLUMN IF NOT EXISTS version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE expenses ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE settlements ADD COLUMN IF NOT EXISTS created_by TEXT REFERENCES members(id);

CREATE TABLE IF NOT EXISTS magic_link_tokens (
    token_hash TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS magic_link_tokens_expiry_idx ON magic_link_tokens(expires_at);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS sessions_account_idx ON sessions(account_id, expires_at);

CREATE TABLE IF NOT EXISTS group_invites (
    token_hash TEXT PRIMARY KEY,
    group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    created_by TEXT NOT NULL REFERENCES members(id),
    placeholder_member_id TEXT REFERENCES members(id),
    invited_email TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    claimed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE group_invites ADD COLUMN IF NOT EXISTS invited_email TEXT;

CREATE TABLE IF NOT EXISTS receipt_drafts (
    id TEXT PRIMARY KEY,
    group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    uploaded_by TEXT NOT NULL REFERENCES members(id),
    file_name TEXT NOT NULL,
    file_path TEXT NOT NULL DEFAULT '',
    ocr_text TEXT NOT NULL,
    items JSONB NOT NULL DEFAULT '[]'::jsonb,
    suggested_description TEXT NOT NULL DEFAULT '',
    suggested_amount_minor BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'review',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE receipt_drafts ADD COLUMN IF NOT EXISTS file_path TEXT NOT NULL DEFAULT '';
ALTER TABLE receipt_drafts ALTER COLUMN file_path SET DEFAULT '';
ALTER TABLE receipt_drafts ADD COLUMN IF NOT EXISTS suggested_description TEXT NOT NULL DEFAULT '';
ALTER TABLE receipt_drafts ADD COLUMN IF NOT EXISTS suggested_amount_minor BIGINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS receipt_drafts_group_created_idx ON receipt_drafts(group_id, created_at DESC);
