-- place orders the pages with the same parent. There are wide gaps, so that a
-- move writes one row. version, title and modified_at repeat the latest version.
CREATE TABLE pages (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    space_id    bigint NOT NULL REFERENCES spaces,
    parent_id   bigint,
    status      text NOT NULL DEFAULT 'current' CHECK (status IN ('current', 'draft', 'archived', 'trashed')),
    title       text NOT NULL CHECK (char_length(title) <= 255 AND (title <> '' OR status = 'draft')),
    place       bigint NOT NULL,
    version     integer NOT NULL DEFAULT 1,
    author_id   uuid NOT NULL REFERENCES users,
    owner_id    uuid NOT NULL REFERENCES users,
    created_at  timestamptz NOT NULL DEFAULT now(),
    modified_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, id),
    CHECK (parent_id <> id),
    -- A parent is always in the same space.
    FOREIGN KEY (space_id, parent_id) REFERENCES pages (space_id, id) ON DELETE SET NULL (parent_id)
);
CREATE UNIQUE INDEX pages_title ON pages (space_id, title) WHERE status = 'current';
CREATE INDEX pages_tree ON pages (space_id, parent_id, place, id);
CREATE INDEX pages_created_at ON pages (created_at, id);
CREATE INDEX pages_modified_at ON pages (modified_at, id);
CREATE INDEX pages_author_id ON pages (author_id);
CREATE INDEX pages_owner_id ON pages (owner_id);

-- document is described in docs/superpowers/specs/2026-12-28-f3-page-format-study-design.md.
CREATE TABLE page_versions (
    page_id    bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    number     integer NOT NULL CHECK (number > 0),
    title      text NOT NULL,
    document   jsonb NOT NULL,
    author_id  uuid NOT NULL REFERENCES users,
    created_at timestamptz NOT NULL DEFAULT now(),
    message    text NOT NULL DEFAULT '',
    PRIMARY KEY (page_id, number)
);
CREATE INDEX page_versions_author_id ON page_versions (author_id);

ALTER TABLE spaces ADD homepage_id bigint;
ALTER TABLE spaces ADD FOREIGN KEY (id, homepage_id) REFERENCES pages (space_id, id);
-- Spaces from before get the home page that new ones start with.
INSERT INTO pages (space_id, title, place, author_id, owner_id, created_at, modified_at)
    SELECT id, name, 0, author_id, owner_id, created_at, created_at FROM spaces;
INSERT INTO page_versions (page_id, number, title, document, author_id, created_at)
    SELECT id, 1, title, '{"type": "doc"}', author_id, created_at FROM pages;
UPDATE spaces s SET homepage_id = p.id FROM pages p WHERE p.space_id = s.id;
