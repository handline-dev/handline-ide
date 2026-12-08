-- additive
-- agents.screen_fix_known_folders: whether this agent's screen fix takes an automatic OK only in folders its approved work touched, over
-- the global setting.
ALTER TABLE agents ADD COLUMN screen_fix_known_folders INTEGER;
