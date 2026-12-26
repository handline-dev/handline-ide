-- A fresh-eyes run is kept as the session's own hooks saw it, never as a file an agent wrote: one row per ui-fresh-eyes subagent run,
-- written when the Agent call starts (the pictures it was given, by content hash) and given its answer when the call ends. A finish takes
-- an automatic OK for a screen fix only on a run of its own agent, made after the task was delivered, over the pictures it attaches.
CREATE TABLE fresh_eyes_runs (
  id INTEGER PRIMARY KEY,
  agent TEXT NOT NULL,
  session TEXT NOT NULL,
  tool_use_id TEXT NOT NULL,
  pictures TEXT NOT NULL,
  answer TEXT NOT NULL DEFAULT '',
  ts INTEGER NOT NULL,
  UNIQUE (agent, tool_use_id)
);
