-- agent_state.failures is the one streak of an agent's own failures (starts, wakes, turns, handoffs) that stalls it at one threshold of
-- three; it takes the longest of the three streaks it replaces, kept one short of the threshold for an agent not stalled now, so the
-- move to the lower threshold stalls no one by itself.
ALTER TABLE agent_state ADD COLUMN failures INTEGER NOT NULL DEFAULT 0;
UPDATE agent_state SET failures = MAX(failed_attempts, throttle_count, wake_failures);
UPDATE agent_state SET failures = 2 WHERE failures > 2 AND state <> 'STALLED';
ALTER TABLE agent_state DROP COLUMN failed_attempts;
ALTER TABLE agent_state DROP COLUMN throttle_count;
ALTER TABLE agent_state DROP COLUMN wake_failures;
