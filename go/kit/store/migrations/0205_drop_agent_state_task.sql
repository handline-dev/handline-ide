-- agent_state.task goes: it named a terminal's card in another terminal host, and nothing fills or reads it. What an agent holds is
-- current_task.
ALTER TABLE agent_state DROP COLUMN task;
