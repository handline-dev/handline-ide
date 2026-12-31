-- A commit's owner is set by the finish that claims it, not by a report: nothing reads which task start a report was captured after.
ALTER TABLE agent_state DROP COLUMN start_token;
ALTER TABLE agent_state DROP COLUMN start_session;
ALTER TABLE task_refs DROP COLUMN start_token;
ALTER TABLE task_refs DROP COLUMN start_sha;
