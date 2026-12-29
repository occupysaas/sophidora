-- Confluence's API names a label by a number. It comes from the name, so that
-- there still is no list of all labels that an import would lock. 52 bits stay
-- exact in every program that reads numbers as JavaScript does.
ALTER TABLE page_labels ADD id bigint NOT NULL GENERATED ALWAYS AS (('x' || left(md5(name), 13))::bit(52)::bigint) STORED;
CREATE INDEX page_labels_id ON page_labels (id, page_id);

-- What programs remember about a page. The value stays exactly as it was sent.
CREATE TABLE page_properties (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    page_id    bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    key        text NOT NULL CHECK (key <> '' AND char_length(key) <= 255),
    value      json NOT NULL,
    version    integer NOT NULL DEFAULT 1,
    message    text NOT NULL DEFAULT '',
    author_id  uuid NOT NULL REFERENCES users,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (page_id, key)
);
CREATE INDEX page_properties_author_id ON page_properties (author_id);
