-- Lessons get an editable, named group (instructors can rename groups and split
-- a day into several). A group is just (group_label, group_pos) carried on each
-- lesson; lessons sort by (group_pos, position). Backfill from the old `day`.
ALTER TABLE lessons ADD COLUMN group_label TEXT NOT NULL DEFAULT '';
ALTER TABLE lessons ADD COLUMN group_pos   INT  NOT NULL DEFAULT 0;

UPDATE lessons
   SET group_pos = day,
       group_label = CASE day
         WHEN 1 THEN 'Day 1 — HTML & CSS'
         WHEN 2 THEN 'Day 2 — JavaScript'
         ELSE 'Day ' || day END
 WHERE group_label = '';
