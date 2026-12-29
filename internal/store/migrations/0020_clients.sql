-- Properties also belong to files. page_id is then the page that has the file.
ALTER TABLE page_properties ADD attachment_id bigint REFERENCES attachments ON DELETE CASCADE;
ALTER TABLE page_properties DROP CONSTRAINT page_properties_page_id_key_key;
CREATE UNIQUE INDEX page_properties_key ON page_properties (page_id, attachment_id, key) NULLS NOT DISTINCT;
CREATE INDEX page_properties_attachment_id ON page_properties (attachment_id) WHERE attachment_id IS NOT NULL;

-- A minor edit isn't told to the people who watch the page.
ALTER TABLE page_versions ADD minor boolean NOT NULL DEFAULT false;
