-- additive
-- agents.lean_prompt: this agent's own switch for the lean fixed prompt, over the global one.
ALTER TABLE agents ADD COLUMN lean_prompt INTEGER;
