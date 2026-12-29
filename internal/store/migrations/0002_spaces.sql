-- The API only makes keys of letters and digits. Imported ones can have other
-- characters, because a personal space has a username as its key.
CREATE TABLE spaces (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key         text NOT NULL CHECK (char_length(key) BETWEEN 1 AND 255 AND key !~ '[/[:cntrl:]]'),
    name        text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL DEFAULT '',
    type        text NOT NULL DEFAULT 'global' CHECK (type IN ('global', 'personal')),
    status      text NOT NULL DEFAULT 'current' CHECK (status IN ('current', 'archived')),
    author_id   uuid NOT NULL REFERENCES users,
    owner_id    uuid NOT NULL REFERENCES users,
    created_at  timestamptz NOT NULL DEFAULT now()
);
-- Addresses find a space in capitals or not, so two can't differ only in that.
CREATE UNIQUE INDEX spaces_key ON spaces (lower(key));
CREATE INDEX spaces_name ON spaces (lower(name), id);
CREATE INDEX spaces_author_id ON spaces (author_id);
CREATE INDEX spaces_owner_id ON spaces (owner_id);
