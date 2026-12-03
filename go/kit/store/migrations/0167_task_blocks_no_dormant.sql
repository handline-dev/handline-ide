-- A wait counts whoever holds both ends: an agent whose current task waits moves on to its next task, the blocker among them.
ALTER TABLE task_blocks DROP COLUMN dormant;
