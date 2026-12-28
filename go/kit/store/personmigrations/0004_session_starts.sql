-- The starts of an agent's sessions, in the store of the person whose account runs the agent's session (data/db/handoff.go). The id is
-- given by the writer, one count across the stores a device holds, so a row's id names it in the board's view of them: a transcript
-- row's item names its session start by it. The store counts its own changes (table_changes) as the board does, and the watchers read
-- the board's count and every attached store's together.
CREATE TABLE session_starts (
  id INTEGER PRIMARY KEY,
  agent TEXT NOT NULL,
  ts INTEGER NOT NULL,
  session_id TEXT,
  cause TEXT NOT NULL,
  resumed INTEGER NOT NULL,
  text TEXT NOT NULL,
  prompt TEXT NOT NULL,
  actor TEXT NOT NULL DEFAULT '',
  changed TEXT NOT NULL DEFAULT '',
  changed_lines TEXT NOT NULL DEFAULT ''
);
CREATE INDEX session_starts_agent ON session_starts(agent, id);
CREATE TABLE table_changes (
  name TEXT PRIMARY KEY,
  n INTEGER NOT NULL DEFAULT 0
);
INSERT INTO table_changes(name) VALUES('session_starts');
CREATE TRIGGER tc_session_starts_i AFTER INSERT ON session_starts
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'session_starts'; END;
CREATE TRIGGER tc_session_starts_u AFTER UPDATE ON session_starts
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'session_starts'; END;
CREATE TRIGGER tc_session_starts_d AFTER DELETE ON session_starts
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'session_starts'; END;
