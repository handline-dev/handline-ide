-- tasks.cost_reason and agents.cost_ask_times go: a task costing far above its assignee's usual is neither asked about nor shown.
ALTER TABLE tasks DROP COLUMN cost_reason;
ALTER TABLE agents DROP COLUMN cost_ask_times;
