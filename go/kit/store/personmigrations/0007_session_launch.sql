ALTER TABLE session_starts ADD COLUMN launch TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX session_starts_launch ON session_starts(launch) WHERE launch != '';
