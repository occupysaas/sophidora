-- Single-use OAuth 2.0 authorization attempts against Gidora, bound to the
-- initiating user and browser.
CREATE TABLE gidora_oauth_states (
    state_hash   bytea PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    verifier_enc bytea NOT NULL,
    return_to    text NOT NULL,
    expires_at   timestamptz NOT NULL
);
CREATE INDEX gidora_oauth_states_expires_at ON gidora_oauth_states (expires_at);

-- Per-user OAuth 2.0 tokens for Gidora, encrypted at rest with AES-256-GCM.
CREATE TABLE gidora_tokens (
    user_id     uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    access_enc  bytea NOT NULL,
    refresh_enc bytea NOT NULL,
    expires_at  timestamptz NOT NULL,
    -- One request renews the tokens, without a lock. Until then the others wait.
    renewing_until timestamptz,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
