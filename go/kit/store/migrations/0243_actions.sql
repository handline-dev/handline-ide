-- A long action's outcome, kept as one record: what it is (kind), what it is about (subject: a workspace, machine, agent or login key),
-- the stage it has reached and, when it ends, what happened as the person reads it. A move is the first kind. request_id makes a
-- resend of the same write return its row instead of running twice; a kind runs once at a time for a subject. facts is the kind's own
-- JSON (a move: from, to, made_on_target, old_copy, old_keep). dismissed_at hides a finished row from the screen that shows it.
CREATE TABLE actions (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  kind         TEXT NOT NULL,
  subject      TEXT NOT NULL,
  request_id   TEXT NOT NULL DEFAULT '',
  state        TEXT NOT NULL CHECK (state IN ('running', 'done', 'failed', 'cancelled')),
  stage        TEXT NOT NULL DEFAULT '',
  said         TEXT NOT NULL DEFAULT '',
  facts        TEXT NOT NULL DEFAULT '{}',
  started_at   INTEGER NOT NULL,
  ended_at     INTEGER,
  dismissed_at INTEGER
);
CREATE UNIQUE INDEX actions_request ON actions(kind, request_id) WHERE request_id != '';
CREATE UNIQUE INDEX actions_running ON actions(kind, subject) WHERE state = 'running';
CREATE INDEX actions_subject ON actions(kind, subject, id);
INSERT OR IGNORE INTO table_changes(name) VALUES('actions');
CREATE TRIGGER tc_actions_i AFTER INSERT ON actions
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'actions'; END;
CREATE TRIGGER tc_actions_u AFTER UPDATE ON actions
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'actions'; END;
CREATE TRIGGER tc_actions_d AFTER DELETE ON actions
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'actions'; END;

-- The old copies of moves still to remove (the meta rows workspace_moved:<workspace>:<old machine>) become moves that are done.
INSERT INTO actions(kind, subject, state, stage, said, facts, started_at, ended_at)
SELECT 'move',
       'w' || substr(m.name, 17, instr(substr(m.name, 17), ':') - 1),
       'done', 'done', '',
       json_object('from', substr(m.name, 17 + instr(substr(m.name, 17), ':')),
                   'to', COALESCE((SELECT w.machine FROM workspaces w WHERE w.id = CAST(substr(m.name, 17, instr(substr(m.name, 17), ':') - 1) AS INTEGER)), ''),
                   'made_on_target', json('[]'),
                   'old_copy', COALESCE(json_extract(m.value, '$.paths'), json('[]')),
                   'old_keep', COALESCE(json_extract(m.value, '$.keep'), json('[]'))),
       COALESCE(json_extract(m.value, '$.at'), m.updated), COALESCE(json_extract(m.value, '$.at'), m.updated)
FROM meta m WHERE m.name LIKE 'workspace_moved:%' AND json_valid(m.value);
DELETE FROM meta WHERE name LIKE 'workspace_moved:%';
