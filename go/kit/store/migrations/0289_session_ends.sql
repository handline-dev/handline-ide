-- A session has at most one end in progress. Each transition claims its observed revision before doing outside work.
CREATE TABLE session_ends (
	agent TEXT PRIMARY KEY,
	id TEXT NOT NULL,
	rev INTEGER NOT NULL DEFAULT 1,
	step TEXT NOT NULL CHECK (step IN ('waiting_turn', 'stopping_turn', 'saving_note', 'ending', 'starting')),
	step_at INTEGER NOT NULL,
	deadline INTEGER NOT NULL DEFAULT 0,
	why TEXT NOT NULL,
	asked_by TEXT NOT NULL,
	next TEXT NOT NULL CHECK (next IN ('nothing', 'wait', 'resume', 'fresh')),
	next_until INTEGER NOT NULL DEFAULT 0,
	record_gap TEXT,
	session_id TEXT NOT NULL DEFAULT '',
	terminal TEXT NOT NULL DEFAULT ''
);

-- Keep the newest unfinished handoff for each agent; the older records become history too.
INSERT INTO session_ends(agent, id, rev, step, step_at, deadline, why, asked_by, next, record_gap, session_id, terminal)
SELECT h.agent, h.id, 1,
	CASE WHEN h.step = 'requested' THEN 'saving_note' ELSE 'ending' END,
	h.updated, COALESCE(h.deadline, 0), COALESCE(NULLIF(h.trigger_kind, ''), 'idle'),
	CASE WHEN h.trigger_kind = 'forced' THEN COALESCE(NULLIF((SELECT value FROM meta WHERE name = 'move_by:' || h.agent), ''), 'daemon') ELSE 'daemon' END,
	CASE WHEN h.trigger_kind IN ('usage', 'usage_7d', 'paused') THEN 'wait' ELSE 'fresh' END,
	CASE WHEN h.step = 'requested' THEN NULL
		WHEN COALESCE((SELECT handoff FROM agent_state WHERE agent = h.agent), '') = '' THEN 'outcome not known after an update'
		WHEN instr(char(10) || (SELECT handoff FROM agent_state WHERE agent = h.agent), char(10) || '(could not read ') > 0 THEN 'could not read part of the record'
		ELSE '' END,
	COALESCE(h.session_id, ''), COALESCE((SELECT terminal FROM agent_state WHERE agent = h.agent), '')
FROM handoff h
WHERE h.state = 'in_flight' AND NOT EXISTS (
	SELECT 1 FROM handoff newer WHERE newer.agent = h.agent AND newer.state = 'in_flight'
	AND (newer.updated > h.updated OR (newer.updated = h.updated AND newer.id > h.id))
);

UPDATE handoff SET state = 'degraded', detail = 'went on as a session end' WHERE state = 'in_flight';
