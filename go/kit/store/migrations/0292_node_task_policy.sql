ALTER TABLE nodes ADD COLUMN task_policy TEXT CHECK (task_policy IS NULL OR task_policy IN ('standby', 'together', 'solo'));
UPDATE nodes SET task_policy = 'standby' WHERE own_tasks = 'picked';
ALTER TABLE nodes DROP COLUMN own_tasks;
ALTER TABLE nodes RENAME COLUMN task_policy TO own_tasks;
CREATE UNIQUE INDEX nodes_one_solo_per_person ON nodes(person) WHERE own_tasks = 'solo';
