-- When a page went to the trash or the archive, who did that, and what it was
-- before. Pages that went together have the same time.
ALTER TABLE pages ADD removed_at timestamptz, ADD removed_by uuid REFERENCES users ON DELETE SET NULL,
    ADD removed_from text NOT NULL DEFAULT 'current' CHECK (removed_from IN ('current', 'archived'));
UPDATE pages SET removed_at = modified_at WHERE status IN ('archived', 'trashed');
ALTER TABLE pages ADD CHECK (status NOT IN ('archived', 'trashed') OR removed_at IS NOT NULL);
CREATE INDEX pages_removed ON pages (space_id, status, removed_at DESC, id DESC) WHERE status IN ('archived', 'trashed');
CREATE INDEX pages_removed_by ON pages (removed_by) WHERE removed_by IS NOT NULL;
