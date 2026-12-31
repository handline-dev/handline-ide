-- Where a device that is not shared comes for its own person's tasks (nodes.own_tasks, set by that person): before the shared devices
-- ('first'), after them ('when_full', also none), or only when they pick it ('picked').
ALTER TABLE nodes ADD COLUMN own_tasks TEXT CHECK (own_tasks IS NULL OR own_tasks IN ('first', 'when_full', 'picked'));
