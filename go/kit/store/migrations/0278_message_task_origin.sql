UPDATE tasks SET from_request = NULL WHERE from_request IS NOT NULL AND EXISTS (
  SELECT 1 FROM tasks earlier WHERE earlier.from_request = tasks.from_request AND earlier.id < tasks.id
);
UPDATE tasks SET from_request = turn_origin WHERE from_request IS NULL AND turn_origin IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM tasks existing WHERE existing.from_request = tasks.turn_origin)
  AND NOT EXISTS (SELECT 1 FROM tasks earlier WHERE earlier.turn_origin = tasks.turn_origin AND earlier.from_request IS NULL AND earlier.id < tasks.id);
DROP INDEX tasks_turn_origin;
ALTER TABLE tasks DROP COLUMN turn_origin;
DROP INDEX tasks_from_request;
CREATE UNIQUE INDEX tasks_from_request ON tasks(from_request) WHERE from_request IS NOT NULL;
