-- A phone's notices are its own to set: a level (everything, needs me, nothing, or a custom set of kinds), a period to hold them for a
-- batch, quiet days and quiet hours, all in the phone's own time zone. notice_told_until is the time up to which the phone has been told.
-- The old switch for what waits becomes a level: off is nothing, on is needs me.
ALTER TABLE devices ADD COLUMN notice_level TEXT NOT NULL DEFAULT 'needs_me';
ALTER TABLE devices ADD COLUMN notice_kinds TEXT NOT NULL DEFAULT 'allow,decide,review,by_hand,done';
ALTER TABLE devices ADD COLUMN notice_every INTEGER NOT NULL DEFAULT 0;
ALTER TABLE devices ADD COLUMN notice_quiet_days TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN notice_quiet_on INTEGER NOT NULL DEFAULT 0;
ALTER TABLE devices ADD COLUMN notice_quiet_from TEXT NOT NULL DEFAULT '22:00';
ALTER TABLE devices ADD COLUMN notice_quiet_to TEXT NOT NULL DEFAULT '08:00';
ALTER TABLE devices ADD COLUMN notice_tz TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN notice_told_until INTEGER NOT NULL DEFAULT 0;
UPDATE devices SET notice_level = 'nothing' WHERE notice_waiting = 0;
ALTER TABLE devices DROP COLUMN notice_waiting;
