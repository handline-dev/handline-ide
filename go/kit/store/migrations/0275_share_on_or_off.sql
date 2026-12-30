-- Sharing with named people is gone: share is off or team. A machine that shared with named people shares with nobody, the narrower side;
-- its person turns Share on again. The daemon ends the approval of a machine that is off (keepShareAsks).
UPDATE nodes SET share = 'off' WHERE share = 'people';
ALTER TABLE nodes DROP COLUMN share_with;
