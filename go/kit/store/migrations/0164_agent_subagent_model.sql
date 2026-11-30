-- agents.subagent_model: the model the agent's subagents run on, over the global setting; NULL follows the global one.
ALTER TABLE agents ADD COLUMN subagent_model TEXT;
