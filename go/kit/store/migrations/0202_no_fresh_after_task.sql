-- agents.fresh_after_task goes: whether a session starts fresh before its next task follows from who talked with it, not a switch.
ALTER TABLE agents DROP COLUMN fresh_after_task;
