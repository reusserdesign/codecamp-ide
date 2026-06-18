-- Lessons move from hardcoded Go + on-disk repo into the DB so pods need only
-- a database (no mounted lesson repo). Content is pre-rendered at seed time:
-- the html/css/js stored here is the final form a camper sees, with all
-- transforms (step truncation, deliberate bugs, self-ref stripping) applied.
CREATE TABLE lessons (
    slug       TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    day        INT  NOT NULL DEFAULT 1,
    position   INT  NOT NULL DEFAULT 0,   -- ordering within a day
    html       TEXT NOT NULL DEFAULT '',
    css        TEXT NOT NULL DEFAULT '',
    js         TEXT NOT NULL DEFAULT '',
    asset_base TEXT NOT NULL DEFAULT '',  -- public prefix, e.g. /api/assets/2026/final/
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX lessons_day_position_idx ON lessons (day, position);

-- Binary lesson assets (images, etc.). Served publicly to the sandboxed preview
-- iframe, keyed by the same module/path the on-disk repo used.
CREATE TABLE lesson_assets (
    module       TEXT  NOT NULL,
    path         TEXT  NOT NULL,          -- repo-relative, e.g. final/assets/space-cat.png
    content_type TEXT  NOT NULL DEFAULT 'application/octet-stream',
    bytes        BYTEA NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (module, path)
);
