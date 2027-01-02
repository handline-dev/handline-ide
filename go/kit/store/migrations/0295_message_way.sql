-- The way of a message to its agent's session is kept on its request (data/db/sending.go): the state while it is queued, the write it is
-- in, what heads its next write, and the notices that went with it.
ALTER TABLE board_requests ADD COLUMN sending TEXT CHECK (sending IN ('held', 'sent', 'unsure'));
ALTER TABLE board_requests ADD COLUMN send_op TEXT;
ALTER TABLE board_requests ADD COLUMN send_note TEXT;
ALTER TABLE board_requests ADD COLUMN send_notices TEXT;
-- The prompt of a start still under way is with its session.
UPDATE board_requests SET sending = 'sent', send_op = 'wake:' || id, typed_at = COALESCE(typed_at, delivered_at)
 WHERE state = 'queued' AND landed_at IS NULL AND delivered_at IS NOT NULL AND id IN (SELECT request FROM wake_launches);
-- A message typed and not seen to arrive is looked for again; one handed over and never typed waits again.
UPDATE board_requests SET sending = 'sent', send_op = 'request:' || id
 WHERE state = 'queued' AND sending IS NULL AND typed_at IS NOT NULL AND landed_at IS NULL AND target GLOB 'a[0-9]*';
UPDATE board_requests SET delivered_at = NULL
 WHERE state = 'queued' AND typed_at IS NULL AND landed_at IS NULL AND delivered_at IS NOT NULL AND target GLOB 'a[0-9]*';
DELETE FROM cursors WHERE name LIKE 'send:%' OR name LIKE 'restart-arrived:%' OR name = 'send_seq';
DELETE FROM operations WHERE kind = 'send';
DELETE FROM meta WHERE name LIKE 'founder_message_lost:%';
ALTER TABLE wake_launches DROP COLUMN shown_before;
ALTER TABLE wake_launches DROP COLUMN notices;
