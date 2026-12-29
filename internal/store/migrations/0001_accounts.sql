-- People who can sign in. Addresses are kept in lower case, so that one person
-- can't have two accounts that differ only in that.
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    email         text NOT NULL UNIQUE CHECK (email COLLATE "C" = lower(email)),
    name          text NOT NULL CHECK (name <> ''),
    password_hash text NOT NULL DEFAULT '', -- empty for someone who only uses single sign-on
    administrator boolean NOT NULL DEFAULT false,
    active        boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Sessions and tokens are stored as SHA-256 hashes, so a copy of the database
-- can't be used to sign in. issuer is set after single sign-on.
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    issuer     text
);
CREATE INDEX sessions_user_id ON sessions (user_id);
CREATE INDEX sessions_expires_at ON sessions (expires_at);

CREATE TABLE api_tokens (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    name         text NOT NULL,
    token_hash   bytea NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);
CREATE INDEX api_tokens_user_id ON api_tokens (user_id);

-- One identity at the sign-in provider for each account.
CREATE TABLE oidc_links (
    issuer  text NOT NULL,
    subject text NOT NULL,
    user_id uuid NOT NULL UNIQUE REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (issuer, subject)
);
CREATE TABLE oidc_attempts (
    cookie_hash bytea PRIMARY KEY,
    expires_at  timestamptz NOT NULL
);
CREATE INDEX oidc_attempts_expires_at ON oidc_attempts (expires_at);

-- Wrong passwords, counted by a hash of the account, network or browser.
CREATE TABLE sign_in_attempts (
    key      bytea PRIMARY KEY,
    failures integer NOT NULL,
    since    timestamptz NOT NULL
);
CREATE INDEX sign_in_attempts_since ON sign_in_attempts (since);

-- Browsers in which someone signed in with the right password. A stranger's
-- wrong guesses don't count for them.
CREATE TABLE known_browsers (
    user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    hash    bytea NOT NULL,
    used    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (hash, user_id)
);
CREATE INDEX known_browsers_user ON known_browsers (user_id, used DESC);
