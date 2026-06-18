CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    username      TEXT NOT NULL DEFAULT '',
    password_hash TEXT,                          -- NULL: legacy email-only account
    role          TEXT NOT NULL DEFAULT 'student'
                  CHECK (role IN ('student','instructor')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Emails are stored normalized (lowercase); this index backs that up.
CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email));

CREATE TABLE pens (
    id          TEXT PRIMARY KEY,
    title       TEXT NOT NULL DEFAULT 'Untitled',
    html        TEXT NOT NULL DEFAULT '',
    css         TEXT NOT NULL DEFAULT '',
    js          TEXT NOT NULL DEFAULT '',
    asset_base  TEXT NOT NULL DEFAULT '',
    owner_id    TEXT REFERENCES users(id) ON DELETE CASCADE,
    lesson      TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One save slot per (owner, lesson) for user-scoped pens. Legacy
-- share-by-link pens have no owner/lesson and skip this constraint.
CREATE UNIQUE INDEX pens_owner_lesson_idx ON pens (owner_id, lesson)
    WHERE owner_id IS NOT NULL AND lesson <> '';

CREATE TABLE sessions (
    token       TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE lesson_locks (
    slug        TEXT PRIMARY KEY,
    locked_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
