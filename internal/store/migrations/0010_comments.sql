-- Comments on pages. Those with a marker are about a text, which has a mark with it
-- in the page's document. A reply has the comment that it answers, and the first one
-- of the thread. Only a first one has a resolution. Only the newest text is kept.
CREATE TABLE comments (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    page_id     bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    parent_id   bigint REFERENCES comments ON DELETE CASCADE,
    root_id     bigint REFERENCES comments ON DELETE CASCADE,
    inline      boolean NOT NULL,
    author_id   uuid NOT NULL REFERENCES users,
    created_at  timestamptz NOT NULL DEFAULT now(),
    modified_at timestamptz NOT NULL DEFAULT now(),
    version     integer NOT NULL DEFAULT 1,
    message     text NOT NULL DEFAULT '',
    document    jsonb NOT NULL,
    marker      text,
    selection   text NOT NULL DEFAULT '',
    -- Whether the newest version of the page still has the text.
    anchored    boolean NOT NULL DEFAULT true,
    resolution  text NOT NULL DEFAULT 'open' CHECK (resolution IN ('open', 'resolved', 'reopened')),
    resolver_id uuid REFERENCES users,
    resolved_at timestamptz,
    CHECK ((parent_id IS NULL) = (root_id IS NULL)),
    CHECK ((marker IS NOT NULL) = (inline AND root_id IS NULL)),
    UNIQUE (page_id, marker)
);
CREATE INDEX comments_page_id ON comments (page_id, inline, created_at, id) WHERE root_id IS NULL;
CREATE INDEX comments_root_id ON comments (root_id, id);
CREATE INDEX comments_parent_id ON comments (parent_id);
CREATE INDEX comments_author_id ON comments (author_id);
CREATE INDEX comments_resolver_id ON comments (resolver_id);
