-- additive
-- setting_changes: who changed a setting last at one scope and target (an agent's key, a workspace's id, a device's node id, '' for the
-- cluster) and when. value is the JSON value for a device setting, the one scope kept here; NULL is back to the default.
CREATE TABLE setting_changes (
  scope TEXT NOT NULL,
  target TEXT NOT NULL,
  key TEXT NOT NULL,
  value TEXT,
  changed_by TEXT NOT NULL,
  changed_at INTEGER NOT NULL,
  PRIMARY KEY (scope, target, key)
);
