-- additive
-- heavy_commands: the commands each workspace learned are heavy (scheduler/heavycost): a key (session.CommandKey) whose last run here
-- cost more than a fixed CPU; cheap counts its cheap runs since, and three forget it. Read by the guard, shown nowhere.
CREATE TABLE heavy_commands (
  workspace INTEGER NOT NULL,
  command TEXT NOT NULL,
  cheap INTEGER NOT NULL DEFAULT 0,
  at INTEGER NOT NULL,
  PRIMARY KEY (workspace, command)
);
