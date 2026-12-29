-- A shared device keeps a copy of the team's data and no other does, so there is no switch of its own for it.
ALTER TABLE nodes DROP COLUMN keep_copy;
