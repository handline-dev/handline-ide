-- additive
-- workspaces.machine: the node id of the machine a workspace runs on, where its agents' sessions start. Every workspace so far is on the
-- master's own machine: the row of the highest master number (a promote raises it), the first to join among equals.
ALTER TABLE workspaces ADD COLUMN machine TEXT;
UPDATE workspaces SET machine = (SELECT id FROM nodes ORDER BY master_number DESC, joined_at, id LIMIT 1);
