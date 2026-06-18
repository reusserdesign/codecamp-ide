-- Two unrelated camp-ops features sharing one migration:
--
-- 1. app_settings: a tiny key/value table for instructor-toggled runtime flags.
--    First use is `signup_paused` ("true"/"false") — when on, no new account
--    can be created (email register or first-time SSO), so strangers hitting
--    the app get a 404 instead of a signup form. Existing accounts still log in.
--
-- 2. pens.featured: marks a camper's project for the public /showcase gallery.
--    Defaults false; instructors star work from the Campers admin tab.
CREATE TABLE app_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE pens ADD COLUMN featured BOOLEAN NOT NULL DEFAULT false;

-- Showcase reads "the featured ones, newest first" — index the hot path.
CREATE INDEX pens_featured_idx ON pens (updated_at DESC) WHERE featured;
