-- People who wrote something that was imported, and have no account here. Nobody
-- can sign in as one of them, and they have no address that could stand in the
-- way of a real account.
ALTER TABLE users ALTER email DROP NOT NULL, ADD CHECK (email IS NOT NULL OR NOT active);

-- Where imported things came from, so that a second run makes no duplicates and
-- a later step finds them again.
CREATE TABLE imported_people (
    source_key text NOT NULL,
    name       text NOT NULL, -- two sites can use the same key for two people
    email      text NOT NULL,
    user_id    uuid NOT NULL REFERENCES users,
    PRIMARY KEY (source_key, name)
);
CREATE INDEX imported_people_user_id ON imported_people (user_id);

CREATE TABLE imported_spaces (
    space_id    bigint PRIMARY KEY REFERENCES spaces ON DELETE CASCADE,
    source_id   text NOT NULL,
    source_key  text NOT NULL,
    imported_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (source_id, source_key)
);
CREATE TABLE imported_pages (
    page_id   bigint PRIMARY KEY REFERENCES pages ON DELETE CASCADE,
    space_id  bigint NOT NULL REFERENCES imported_spaces ON DELETE CASCADE,
    source_id text NOT NULL,
    UNIQUE (space_id, source_id)
);
