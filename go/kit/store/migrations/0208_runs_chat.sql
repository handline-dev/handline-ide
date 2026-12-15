-- additive
-- agent_state.runs_chat: whether the agent's last launched session is a Chat one, kept by each launch (go/data/db/runschat.go). A session
-- that runs already is taken to run as its setting says, unless Open terminal gave it its terminal.
ALTER TABLE agent_state ADD COLUMN runs_chat INTEGER NOT NULL DEFAULT 0;
UPDATE agent_state SET runs_chat = 1 WHERE terminal_hold != 2 AND agent IN (
  SELECT 'a' || a.id FROM agents a LEFT JOIN workspaces w ON w.id = a.workspace
  WHERE COALESCE(NULLIF(a.session_mode, ''), w.session_mode, 'chat') = 'chat');
