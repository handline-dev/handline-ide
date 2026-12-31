-- Each explicit start of a task through a runner gets a new random token, which that runner's session stamps on the work reports it
-- captures after it learned it: a report made before the start, or by another session, cannot pass for one of this start.
-- start_token ends when the agent's current task changes. task_refs keeps the last commit reported under a claim's start.
ALTER TABLE agent_state ADD COLUMN start_token TEXT;
ALTER TABLE agent_state ADD COLUMN start_session TEXT;
ALTER TABLE task_refs ADD COLUMN start_token TEXT NOT NULL DEFAULT '';
ALTER TABLE task_refs ADD COLUMN start_sha TEXT NOT NULL DEFAULT '';
