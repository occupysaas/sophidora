-- Where the links in the newest version of each page lead. A page names another by
-- its space and title, so this is what remembers it when the title changes.
CREATE TABLE page_links (
    page_id   bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    space_key text NOT NULL,
    title     text NOT NULL,
    -- Nothing if there was no such page. Then the one that has the title now counts.
    target_id bigint REFERENCES pages ON DELETE SET NULL,
    -- The version of the page that this was made from.
    version   integer NOT NULL,
    PRIMARY KEY (page_id, space_key, title)
);
CREATE INDEX page_links_target_id ON page_links (target_id);
CREATE INDEX page_links_open ON page_links (space_key, title) WHERE target_id IS NULL;

-- Whatever renames a page, links to its old title still lead to it.
CREATE FUNCTION page_renamed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE page_links SET target_id = OLD.id
        WHERE target_id IS NULL AND title = OLD.title AND space_key = (SELECT key FROM spaces WHERE id = OLD.space_id);
    RETURN NULL;
END $$;
CREATE TRIGGER page_renamed AFTER UPDATE OF title ON pages FOR EACH ROW
    WHEN (OLD.title <> NEW.title AND OLD.status = 'current') EXECUTE FUNCTION page_renamed();
-- For links in comments, drafts and old versions, which name earlier titles.
CREATE INDEX page_versions_title ON page_versions (title);
-- Their links aren't read yet.
INSERT INTO search_waiting (page_id) SELECT id FROM pages ORDER BY modified_at DESC;
