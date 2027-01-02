-- A process that survived its terminal remains owned by the end until it is proved gone.
ALTER TABLE session_ends ADD COLUMN pid INTEGER NOT NULL DEFAULT 0;
ALTER TABLE session_ends ADD COLUMN pid_start INTEGER NOT NULL DEFAULT 0;
ALTER TABLE session_ends ADD COLUMN start TEXT NOT NULL DEFAULT '';
ALTER TABLE session_ends ADD COLUMN next_account TEXT NOT NULL DEFAULT '';
ALTER TABLE session_ends ADD COLUMN next_device TEXT NOT NULL DEFAULT '';
ALTER TABLE session_ends ADD COLUMN next_model TEXT NOT NULL DEFAULT '';
ALTER TABLE session_ends ADD COLUMN resume_session TEXT NOT NULL DEFAULT '';
ALTER TABLE session_ends ADD COLUMN began INTEGER NOT NULL DEFAULT 0;
ALTER TABLE session_ends ADD COLUMN cut_off TEXT NOT NULL DEFAULT '';
ALTER TABLE session_ends ADD COLUMN applied TEXT NOT NULL DEFAULT '';
ALTER TABLE session_ends ADD COLUMN launch_rev INTEGER NOT NULL DEFAULT 0;

-- A wake keeps the exact prompt a launch may take until that launch is settled.
CREATE TABLE wake_launches (
    agent TEXT PRIMARY KEY,
    id TEXT NOT NULL,
    request INTEGER NOT NULL DEFAULT 0,
    shown_before INTEGER NOT NULL DEFAULT 0,
    notices TEXT NOT NULL DEFAULT '[]',
    moved TEXT NOT NULL DEFAULT '',
    at INTEGER NOT NULL
);

-- Handoff deadlines originally encoded their start; retain it before reusing the deadline.
UPDATE session_ends SET began=CASE WHEN deadline != 0 THEN deadline-90 ELSE step_at END,
       next=CASE WHEN next='fresh' THEN 'wait' ELSE next END;

-- Carry each outstanding close, including one that belongs to an unfinished handoff.
INSERT INTO session_ends(agent,id,rev,step,step_at,deadline,why,asked_by,next,session_id,terminal,pid,pid_start,start,resume_session,began)
SELECT a.agent, lower(hex(randomblob(16))), 1, 'ending',
       COALESCE((SELECT row_id FROM cursors WHERE name=c.name || ':since'), c.updated),
       CASE WHEN COALESCE((SELECT row_id FROM cursors WHERE name=c.name || ':told'),0) != 0 THEN 0
            ELSE COALESCE((SELECT row_id FROM cursors WHERE name=c.name || ':since'), c.updated) + 21600 END,
       CASE WHEN COALESCE((SELECT value FROM meta WHERE name=c.name || ':restart'),'') != '' THEN 'restart' ELSE 'idle' END,
       CASE WHEN json_valid((SELECT value FROM meta WHERE name=c.name || ':restart'))
            THEN COALESCE(NULLIF(json_extract((SELECT value FROM meta WHERE name=c.name || ':restart'),'$.by'),''),'daemon') ELSE 'daemon' END,
       CASE WHEN COALESCE(json_valid((SELECT value FROM meta WHERE name=c.name || ':restart')),0)=0 THEN 'nothing' -- a parked row keeps its own wake time
            WHEN json_extract((SELECT value FROM meta WHERE name=c.name || ':restart'),'$.fresh') THEN 'fresh' ELSE 'resume' END,
       COALESCE((SELECT value FROM meta WHERE name=c.name || ':resume'),''),
       COALESCE(a.terminal,''), c.row_id,
       COALESCE((SELECT row_id FROM cursors WHERE name=c.name || ':start'),0),
       COALESCE((SELECT value FROM meta WHERE name=c.name || ':restart'),''),
       COALESCE((SELECT value FROM meta WHERE name=c.name || ':resume'),''),
       COALESCE((SELECT row_id FROM cursors WHERE name=c.name || ':since'), c.updated)
FROM agent_state a JOIN cursors c ON c.name='close_pending:' || a.agent
WHERE c.row_id > 0
ON CONFLICT(agent) DO UPDATE SET step='ending', step_at=excluded.step_at, deadline=excluded.deadline,
       pid=excluded.pid, pid_start=excluded.pid_start, start=excluded.start, resume_session=excluded.resume_session,
       next=CASE WHEN excluded.start != '' THEN excluded.next ELSE session_ends.next END,
       why=CASE WHEN excluded.start != '' THEN excluded.why ELSE session_ends.why END,
       asked_by=CASE WHEN excluded.start != '' THEN excluded.asked_by ELSE session_ends.asked_by END,
       record_gap=COALESCE(session_ends.record_gap,'outcome not known after an update'),
       session_id=CASE WHEN excluded.session_id != '' THEN excluded.session_id ELSE session_ends.session_id END,
       terminal=CASE WHEN excluded.terminal != '' THEN excluded.terminal ELSE session_ends.terminal END,
       rev=session_ends.rev+1;

-- Restart and move debts count only while no later wake or close has settled them.
INSERT INTO session_ends(agent,id,rev,step,step_at,began,why,asked_by,next,start,next_account)
SELECT e.agent, lower(hex(randomblob(16))), 1, 'starting', e.ts, e.ts,
       CASE e.kind WHEN 'move_owed' THEN 'move' ELSE 'restart' END,
       COALESCE(NULLIF(json_extract(e.payload,'$.by'),''),'daemon'),
       CASE WHEN e.kind='move_owed' OR COALESCE(json_extract(e.payload,'$.fresh'),0) THEN 'fresh' ELSE 'resume' END,
       COALESCE((SELECT r.payload FROM events r WHERE r.agent=e.agent AND r.kind='restart_owed' AND json_valid(r.payload)
                 AND NOT EXISTS (SELECT 1 FROM events s WHERE s.agent=r.agent AND s.id>r.id AND s.kind IN ('wake','close'))
                 ORDER BY r.id DESC LIMIT 1),''),
       COALESCE((SELECT json_extract(m.payload,'$.to') FROM events m WHERE m.agent=e.agent AND m.kind='move_owed' AND json_valid(m.payload)
                 AND m.ts>=a.closed_at AND NOT EXISTS (SELECT 1 FROM events s WHERE s.agent=m.agent AND s.id>m.id AND s.kind='wake')
                 ORDER BY m.id DESC LIMIT 1),'')
FROM events e JOIN agent_state a ON a.agent=e.agent
WHERE e.kind IN ('restart_owed','move_owed') AND json_valid(e.payload)
  AND a.closed_at IS NOT NULL AND a.closed_at != 0
  AND e.id=(SELECT MAX(last.id) FROM events last WHERE last.agent=e.agent
            AND (last.kind='restart_owed' OR last.kind='move_owed' AND last.ts>=a.closed_at)) -- a move from before the close expired
  AND NOT EXISTS (SELECT 1 FROM events settled WHERE settled.agent=e.agent AND settled.id>e.id AND settled.kind IN ('wake','close'))
ON CONFLICT(agent) DO UPDATE SET
       start=CASE WHEN session_ends.start='' THEN excluded.start ELSE session_ends.start END,
       next_account=CASE WHEN session_ends.next_account='' THEN excluded.next_account ELSE session_ends.next_account END,
       next=CASE WHEN session_ends.pid != 0 THEN excluded.next ELSE session_ends.next END,
       rev=session_ends.rev+1;

DELETE FROM cursors WHERE name LIKE 'close_pending:%';
DELETE FROM meta WHERE name LIKE 'close_pending:%';
