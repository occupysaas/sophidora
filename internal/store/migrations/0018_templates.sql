-- Texts that new pages can start from: of one space, or of the whole server.
CREATE TABLE templates (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    space_id bigint REFERENCES spaces ON DELETE CASCADE,
    name     text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 200),
    version  integer NOT NULL DEFAULT 1,
    document jsonb NOT NULL
);
CREATE UNIQUE INDEX templates_name ON templates (space_id, lower(name)) NULLS NOT DISTINCT;
