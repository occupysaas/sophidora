-- What can be found: each page, and each file by its name. The server splits the
-- texts into words, because PostgreSQL knows few languages.
CREATE TABLE search_entries (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    page_id       bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    attachment_id bigint UNIQUE REFERENCES attachments ON DELETE CASCADE,
    body          text NOT NULL DEFAULT '',
    words         tsvector NOT NULL
);
CREATE UNIQUE INDEX search_entries_page_id ON search_entries (page_id) WHERE attachment_id IS NULL;
CREATE INDEX search_entries_file_page_id ON search_entries (page_id) WHERE attachment_id IS NOT NULL;
CREATE INDEX search_entries_words ON search_entries USING gin (words);

-- What changed since it was last read. Triggers fill this, so that no way to
-- change a page can forget it.
CREATE TABLE search_waiting (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    page_id       bigint REFERENCES pages ON DELETE CASCADE,
    attachment_id bigint REFERENCES attachments ON DELETE CASCADE,
    CHECK (num_nonnulls(page_id, attachment_id) = 1)
);
CREATE INDEX search_waiting_page_id ON search_waiting (page_id);
CREATE INDEX search_waiting_attachment_id ON search_waiting (attachment_id);

CREATE FUNCTION page_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO search_waiting (page_id) VALUES (NEW.id);
    RETURN NULL;
END $$;
CREATE FUNCTION attachment_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO search_waiting (attachment_id) VALUES (NEW.id);
    RETURN NULL;
END $$;
CREATE TRIGGER page_changed AFTER INSERT OR UPDATE OF version, title ON pages FOR EACH ROW EXECUTE FUNCTION page_changed();
CREATE TRIGGER attachment_changed AFTER INSERT OR UPDATE OF title ON attachments FOR EACH ROW EXECUTE FUNCTION attachment_changed();
INSERT INTO search_waiting (page_id) SELECT id FROM pages ORDER BY modified_at DESC;
INSERT INTO search_waiting (attachment_id) SELECT id FROM attachments;
