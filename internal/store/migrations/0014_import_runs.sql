-- Checks of exports and imports that an administrator started on the site. One
-- waits or runs at a time. A server that has the file takes it.
CREATE TABLE import_runs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    file        text NOT NULL,
    -- A check only reads. An import has an owner for the spaces, and how many
    -- versions of each page to bring. 0 is all.
    importing   boolean NOT NULL,
    owner_id    uuid REFERENCES users ON DELETE SET NULL,
    versions    integer NOT NULL DEFAULT 0,
    starter_id  uuid REFERENCES users ON DELETE SET NULL,
    state       text NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'running', 'done', 'failed', 'stopped')),
    -- Someone asked to stop it.
    stopping    boolean NOT NULL DEFAULT false,
    pages_done  integer NOT NULL DEFAULT 0,
    pages       integer NOT NULL DEFAULT 0,
    report      text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    -- When the server that runs it last said so.
    alive_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX import_runs_one ON import_runs ((true)) WHERE state IN ('waiting', 'running');
CREATE INDEX import_runs_owner_id ON import_runs (owner_id);
CREATE INDEX import_runs_starter_id ON import_runs (starter_id);
