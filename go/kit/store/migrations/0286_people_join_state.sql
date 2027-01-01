-- additive
-- people.join_state: where a person is on the way into the team and out of it (data/team/peoplestate.go holds the steps). It replaces what
-- invite_expires_at said by being NULL, 0 or a time, which is now only the time. join_reason says why a link failed or the account server
-- did not take a removal; retry_at is when a removal is asked of the account server again. A removed person is removing until the account
-- server has taken it. Everyone here before it: a row with no link yet is failed, an open invite is invited (the daemon expires it once it has read who accepted), a removed person is removing, and the rest have joined.
ALTER TABLE people ADD COLUMN join_state TEXT NOT NULL DEFAULT 'joined'
	CHECK (join_state IN ('making_link', 'failed', 'invited', 'accepted', 'joined', 'expired', 'removing', 'removed'));
ALTER TABLE people ADD COLUMN join_reason TEXT;
ALTER TABLE people ADD COLUMN retry_at INTEGER;
UPDATE people SET join_state = CASE
	WHEN removed_at IS NOT NULL THEN 'removing'
	WHEN invite_expires_at = 0 THEN 'failed'
	WHEN invite_expires_at IS NULL THEN 'joined'
	ELSE 'invited' END;
UPDATE people SET join_reason = 'the invite link was not made' WHERE join_state = 'failed';
UPDATE people SET invite_expires_at = NULL WHERE join_state IN ('failed', 'joined', 'removing');
