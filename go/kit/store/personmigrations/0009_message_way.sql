-- The way of a message to its agent's session, as the board keeps it on its own requests (migrations/0295).
ALTER TABLE requests ADD COLUMN sending TEXT CHECK (sending IN ('held', 'sent', 'unsure'));
ALTER TABLE requests ADD COLUMN send_op TEXT;
ALTER TABLE requests ADD COLUMN send_note TEXT;
ALTER TABLE requests ADD COLUMN send_notices TEXT;
UPDATE requests SET sending = 'sent', send_op = 'request:' || id
 WHERE state = 'queued' AND typed_at IS NOT NULL AND landed_at IS NULL AND target GLOB 'a[0-9]*';
UPDATE requests SET delivered_at = NULL
 WHERE state = 'queued' AND typed_at IS NULL AND landed_at IS NULL AND delivered_at IS NOT NULL AND target GLOB 'a[0-9]*';
