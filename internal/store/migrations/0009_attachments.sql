-- The contents of files. Several versions can have the same one, because copied
-- pages have the files of the first. A file that nothing uses is deleted later:
-- also what is left of an upload that stopped.
CREATE TABLE stored_files (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    size         bigint NOT NULL DEFAULT 0,
    media_type   text NOT NULL DEFAULT '',
    unused_since timestamptz DEFAULT now(),
    -- The name in the bucket is there before the file is, so that nothing is
    -- left in the bucket that nobody knows of.
    object_key   text UNIQUE,
    in_bucket    boolean NOT NULL DEFAULT false,
    CHECK (object_key IS NOT NULL OR NOT in_bucket)
);
CREATE INDEX stored_files_unused_since ON stored_files (unused_since) WHERE unused_since IS NOT NULL;
CREATE INDEX stored_files_to_move ON stored_files (id) WHERE NOT in_bucket;

-- Each piece but the last has 512 KiB, so that a part can be read by itself.
CREATE TABLE stored_pieces (
    file_id bigint NOT NULL REFERENCES stored_files ON DELETE CASCADE,
    number  integer NOT NULL,
    data    bytea NOT NULL,
    PRIMARY KEY (file_id, number)
);
-- Most files are compressed already.
ALTER TABLE stored_pieces ALTER data SET STORAGE EXTERNAL;

-- Without a media type, no preview can be made.
CREATE TABLE stored_previews (
    file_id    bigint PRIMARY KEY REFERENCES stored_files ON DELETE CASCADE,
    media_type text,
    small      bytea,
    large      bytea
);
ALTER TABLE stored_previews ALTER small SET STORAGE EXTERNAL, ALTER large SET STORAGE EXTERNAL;

CREATE TABLE attachments (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    page_id    bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    title      text NOT NULL CHECK (title <> '' AND char_length(title) <= 255),
    status     text NOT NULL DEFAULT 'current' CHECK (status IN ('current', 'trashed')),
    version    integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    modified_at timestamptz NOT NULL DEFAULT now()
);
-- Pages name their files by title.
CREATE UNIQUE INDEX attachments_title ON attachments (page_id, title) WHERE status = 'current';
CREATE INDEX attachments_page_id ON attachments (page_id, id);

CREATE TABLE attachment_versions (
    attachment_id bigint NOT NULL REFERENCES attachments ON DELETE CASCADE,
    number        integer NOT NULL CHECK (number > 0),
    file_id       bigint NOT NULL REFERENCES stored_files,
    author_id     uuid NOT NULL REFERENCES users,
    created_at    timestamptz NOT NULL DEFAULT now(),
    comment       text NOT NULL DEFAULT '',
    PRIMARY KEY (attachment_id, number)
);
CREATE INDEX attachment_versions_file_id ON attachment_versions (file_id);
CREATE INDEX attachment_versions_author_id ON attachment_versions (author_id);
