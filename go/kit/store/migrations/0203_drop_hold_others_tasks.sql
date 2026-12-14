-- additive
-- The kept rule hold_others_tasks goes: work one person gives another person's agent runs in the asking person's own seat, on their
-- own account, so it no longer waits for the agent's owner.
DELETE FROM workspace_settings WHERE key = 'hold_others_tasks';
DELETE FROM setting_changes WHERE key = 'hold_others_tasks';
