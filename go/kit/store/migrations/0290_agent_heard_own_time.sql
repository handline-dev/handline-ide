-- additive
-- Keep the last tool call by the agent's own turn, apart from its background agents.
ALTER TABLE agent_heard ADD COLUMN own_us INTEGER NOT NULL DEFAULT 0;
UPDATE agent_heard SET own_us = at * 1000000 + 999999;
