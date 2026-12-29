CREATE TABLE groups (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 200)
);
CREATE UNIQUE INDEX groups_name ON groups (lower(name));

CREATE TABLE group_members (
    group_id bigint NOT NULL REFERENCES groups ON DELETE CASCADE,
    user_id  uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_members_user_id ON group_members (user_id);

-- What a person, a group or, without either, everyone who is signed in may do
-- in a space. Whoever may do anything there may also see it.
CREATE TABLE space_permissions (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    user_id  uuid REFERENCES users ON DELETE CASCADE,
    group_id bigint REFERENCES groups ON DELETE CASCADE,
    allows   text[] NOT NULL CHECK ('view' = ANY (allows) AND allows <@ ARRAY['view', 'create', 'edit', 'delete', 'comment', 'administer']),
    CHECK (user_id IS NULL OR group_id IS NULL),
    UNIQUE NULLS NOT DISTINCT (space_id, user_id, group_id)
);
CREATE INDEX space_permissions_user_id ON space_permissions (user_id);
CREATE INDEX space_permissions_group_id ON space_permissions (group_id);

-- Spaces from before stay open to everyone.
INSERT INTO space_permissions (space_id, allows) SELECT id, '{view,create,edit,delete,comment}' FROM spaces;

-- The one rule for access. Everything that reads or changes something in a space
-- must use it: WHERE space_id IN (SELECT spaces_allowing($1, 'view')). The owner
-- of a space and administrators of the site may do everything.
CREATE FUNCTION spaces_allowing(viewer uuid, wanted text) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT s.id FROM spaces s JOIN users u ON u.id = viewer AND u.active
    WHERE u.administrator OR s.owner_id = viewer OR s.id IN (
        SELECT p.space_id FROM space_permissions p
        WHERE (wanted = ANY (p.allows) OR 'administer' = ANY (p.allows))
        AND (p.user_id = viewer OR p.user_id IS NULL AND p.group_id IS NULL
            OR p.group_id IN (SELECT m.group_id FROM group_members m WHERE m.user_id = viewer)))
$$;
