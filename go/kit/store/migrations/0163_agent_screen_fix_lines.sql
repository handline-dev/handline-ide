-- additive
-- agents.screen_fix_lines: how many lines this agent's screen change may change and still be a fix, over the global setting.
ALTER TABLE agents ADD COLUMN screen_fix_lines INTEGER;
