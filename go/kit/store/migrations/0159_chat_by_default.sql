-- Agents run in Chat: every workspace's sessions run headless, and an agent's own choice of terminal is dropped so it follows its
-- workspace. A session running now is not restarted for it: the session-mode pass reads the mode as already applied, so the agent
-- moves at its next session start; one Open terminal marked keeps its own mark.
UPDATE workspaces SET session_mode = 'chat';
UPDATE agents SET session_mode = NULL WHERE session_mode = 'terminal';
INSERT OR IGNORE INTO meta(name, value, updated)
  SELECT 'session_mode_applied:' || agent, 'chat', CAST(strftime('%s', 'now') AS INTEGER) FROM agent_state
  WHERE COALESCE(closed_at, 0) = 0 AND COALESCE(terminal, '') != '';
