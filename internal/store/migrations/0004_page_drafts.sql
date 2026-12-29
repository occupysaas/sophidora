-- What someone is writing and hasn't published: one for each person and page.
-- Only they see it. based_on is the version that they started from.
CREATE TABLE page_drafts (
    page_id  bigint NOT NULL REFERENCES pages ON DELETE CASCADE,
    user_id  uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    based_on integer NOT NULL CHECK (based_on > 0),
    title    text NOT NULL CHECK (char_length(title) <= 255),
    document jsonb NOT NULL,
    saved_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (page_id, user_id)
);
CREATE INDEX page_drafts_user_id ON page_drafts (user_id);
