-- additive
-- tasks.cost_reason: its holder's one line on why the task costs far above its usual. agents.cost_ask_times: this agent's own times-usual
-- line past which its holder is asked that, over the global setting.
ALTER TABLE tasks ADD COLUMN cost_reason TEXT;
ALTER TABLE agents ADD COLUMN cost_ask_times INTEGER;
-- A task's usual cost reads the tasks finished in the last week on every task list.
CREATE INDEX tasks_done_at ON tasks(done_at) WHERE done_at IS NOT NULL;
