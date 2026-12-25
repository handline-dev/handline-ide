-- An action keeps when its stage began, so a screen reads a stage's age from the row and not from a process's memory.
ALTER TABLE actions ADD COLUMN stage_at INTEGER NOT NULL DEFAULT 0;
UPDATE actions SET stage_at = started_at;

-- A workspace's machine is always a node id. Those that named none (a workspace made before it was set, which its readers took to be on the
-- main computer) name the main computer's node.
UPDATE workspaces SET machine = (SELECT id FROM nodes ORDER BY master_number DESC, joined_at, id LIMIT 1)
 WHERE (machine IS NULL OR machine = '') AND EXISTS (SELECT 1 FROM nodes);
