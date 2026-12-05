-- A machine of the cluster is On or Off (nodes.working 1 or 0), set by its person, the master's own row included: On takes new work, Off
-- starts nothing new there. Run was On; Pause and Off are Off. A machine joins On.
ALTER TABLE nodes ADD COLUMN working INTEGER NOT NULL DEFAULT 1 CHECK (working IN (0, 1));
UPDATE nodes SET working = (lending = 'run');
ALTER TABLE nodes DROP COLUMN lending;
