-- Who watches a page. Without a row it is whoever watches its space. Someone who
-- stopped has a row, so that writing on the page doesn't start it again.
CREATE TABLE page_watches (
    page_id  bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    user_id  uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    watching boolean NOT NULL,
    PRIMARY KEY (page_id, user_id)
);
CREATE INDEX page_watches_user_id ON page_watches (user_id);
CREATE TABLE space_watches (
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    user_id  uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (space_id, user_id)
);
CREATE INDEX space_watches_user_id ON space_watches (user_id);

ALTER TABLE users
    ADD email_notifications boolean NOT NULL DEFAULT true,
    -- What they last read the site in. Emails use it.
    ADD language text,
    -- Whoever has this can turn off the emails, and nothing else.
    ADD email_stop text NOT NULL UNIQUE DEFAULT replace(gen_random_uuid()::text || gen_random_uuid()::text, '-', '');

-- What someone was told. Whether they may see the page is asked again each time.
CREATE TABLE notifications (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    recipient_id   uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    page_id        bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    comment_id     bigint REFERENCES comments ON DELETE CASCADE,
    kind           text NOT NULL CHECK (kind IN ('created', 'edited', 'commented', 'mentioned')),
    actor_id       uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    created_at     timestamptz NOT NULL DEFAULT now(),
    read_at        timestamptz,
    -- When to send the email, if it still has to be sent.
    email_at       timestamptz,
    email_attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX notifications_recipient ON notifications (recipient_id, id);
CREATE INDEX notifications_unread ON notifications (recipient_id, page_id) WHERE read_at IS NULL;
CREATE INDEX notifications_email ON notifications (email_at) WHERE email_at IS NOT NULL;
CREATE INDEX notifications_page_id ON notifications (page_id);
CREATE INDEX notifications_comment_id ON notifications (comment_id);
CREATE INDEX notifications_actor_id ON notifications (actor_id);
CREATE INDEX notifications_created_at ON notifications (created_at);

-- The same rule as spaces_allowing and hidden_pages together, for one page. It is
-- for asking about many people. hidden_pages is for asking about many pages.
CREATE FUNCTION sees_page(viewer uuid, wanted bigint) RETURNS boolean
LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent_id FROM pages WHERE id = wanted
        UNION SELECT p.id, p.parent_id FROM pages p JOIN up ON p.id = up.parent_id)
    SELECT EXISTS (SELECT FROM pages p WHERE p.id = wanted AND p.space_id IN (SELECT spaces_allowing(viewer, 'view')))
        AND NOT EXISTS (SELECT FROM pages p WHERE p.id IN (SELECT id FROM up) AND p.restriction = 'view' AND NOT page_admits(viewer, p, false))
$$;
