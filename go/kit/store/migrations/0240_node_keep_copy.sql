-- Whether a machine keeps a copy of the board (nodes.keep_copy, set by its owner with data.keep_copy). Every machine does until it is turned off:
-- an owner's runner pulls the board's copy while it is 1, and drops its copy and pulls nothing while it is 0.
ALTER TABLE nodes ADD COLUMN keep_copy INTEGER NOT NULL DEFAULT 1 CHECK (keep_copy IN (0, 1));
