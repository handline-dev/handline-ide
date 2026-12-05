-- additive
-- env_values: an environment variable a person set for agents' sessions, at the cluster (target ''), a workspace (its id) or an agent
-- (its key). The narrowest one is given to each session at launch; setting_changes keeps who changed it and when.
CREATE TABLE env_values (
  scope TEXT NOT NULL,
  target TEXT NOT NULL,
  name TEXT NOT NULL,
  value TEXT NOT NULL,
  PRIMARY KEY (scope, target, name)
);
