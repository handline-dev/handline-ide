-- additive
-- task_change_commits.release_notes: the commit's Release-note trailers as the finish read them, one "<kind>: <sentence>" a line.
ALTER TABLE task_change_commits ADD COLUMN release_notes TEXT NOT NULL DEFAULT '';
