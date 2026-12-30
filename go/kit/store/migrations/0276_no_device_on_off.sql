-- A device has no On or Off: its Share alone says whose work it takes. One that was Off shares with nobody from here, so it does not
-- start taking the team's work by itself; the daemon ends its approval as a Share turned off does (keepShareAsks).
UPDATE nodes SET share = 'off' WHERE working = 0 AND share IS NOT NULL;
ALTER TABLE nodes DROP COLUMN working;
ALTER TABLE device_minutes DROP COLUMN working;
