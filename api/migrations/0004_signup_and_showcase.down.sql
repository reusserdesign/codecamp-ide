DROP INDEX IF EXISTS pens_featured_idx;
ALTER TABLE pens DROP COLUMN IF EXISTS featured;
DROP TABLE IF EXISTS app_settings;
