-- Per-lesson code snippets: instructor-curated bits of HTML/CSS/JS that campers
-- browse and copy-paste into their own editor. Stored as TEXT and only ever
-- returned as data (JSON) + rendered read-only — never served as a same-origin
-- file, so there's no script-execution/XSS path (unlike binary lesson assets,
-- snippets are markup-by-design and must stay inert).
CREATE TABLE lesson_snippets (
    id          TEXT PRIMARY KEY,
    lesson_slug TEXT NOT NULL REFERENCES lessons(slug) ON DELETE CASCADE,
    folder      TEXT NOT NULL DEFAULT '',
    name        TEXT NOT NULL,
    language    TEXT NOT NULL,          -- html | css | js | txt (for highlighting)
    content     TEXT NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (lesson_slug, folder, name)
);

CREATE INDEX lesson_snippets_lesson_idx ON lesson_snippets (lesson_slug);
