-- The labels of pages. There is no list of all labels, so that an import, which
-- is one long transaction, never keeps others from using the same new label.
CREATE TABLE page_labels (
    page_id bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    name    text NOT NULL CHECK (name <> '' AND char_length(name) <= 255),
    PRIMARY KEY (page_id, name)
);
CREATE INDEX page_labels_name ON page_labels (name, page_id);
