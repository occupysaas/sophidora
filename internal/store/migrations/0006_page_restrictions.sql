-- edit: only the people and groups in page_restrictions may change the page.
-- view: only they may see it and what is below it. Nobody in the list then means
-- nobody, so that a page doesn't open when a group is deleted.
ALTER TABLE pages ADD restriction text NOT NULL DEFAULT 'none' CHECK (restriction IN ('none', 'edit', 'view'));
CREATE INDEX pages_hidden ON pages (id) WHERE restriction = 'view';

CREATE TABLE page_restrictions (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    page_id  bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    user_id  uuid REFERENCES users ON DELETE CASCADE,
    group_id bigint REFERENCES groups ON DELETE CASCADE,
    can_edit boolean NOT NULL,
    CHECK ((user_id IS NULL) <> (group_id IS NULL)),
    UNIQUE NULLS NOT DISTINCT (page_id, user_id, group_id)
);
CREATE INDEX page_restrictions_user_id ON page_restrictions (user_id);
CREATE INDEX page_restrictions_group_id ON page_restrictions (group_id);

-- Whether a restricted page lets someone in. Its owner and whoever administers
-- the space always may.
CREATE FUNCTION page_admits(viewer uuid, page pages, editing boolean) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT page.owner_id = viewer OR EXISTS (
        SELECT FROM page_restrictions r WHERE r.page_id = page.id AND (r.can_edit OR NOT editing)
        AND (r.user_id = viewer OR r.group_id IN (SELECT m.group_id FROM group_members m WHERE m.user_id = viewer)))
    OR page.space_id IN (SELECT spaces_allowing(viewer, 'administer'))
$$;

-- The pages that restrictions hide from someone. Everything that reads pages must
-- leave them out, besides asking spaces_allowing: AND id NOT IN (SELECT hidden_pages($1)).
CREATE FUNCTION hidden_pages(viewer uuid) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    WITH RECURSIVE hidden AS (
        SELECT p.id, p.space_id FROM pages p WHERE p.restriction = 'view' AND NOT page_admits(viewer, p, false)
        UNION SELECT c.id, c.space_id FROM pages c JOIN hidden h ON c.space_id = h.space_id AND c.parent_id = h.id)
    SELECT id FROM hidden
$$;
