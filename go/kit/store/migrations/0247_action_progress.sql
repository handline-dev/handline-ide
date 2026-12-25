-- A running action says how far it has come (progress_done of progress_of, both NULL when it cannot count) and whether a cancel now
-- would undo it (cancellable): both are written with the stage by the one writer of actions, so no screen works them out.
ALTER TABLE actions ADD COLUMN progress_done INTEGER;
ALTER TABLE actions ADD COLUMN progress_of INTEGER;
ALTER TABLE actions ADD COLUMN cancellable INTEGER NOT NULL DEFAULT 0;
