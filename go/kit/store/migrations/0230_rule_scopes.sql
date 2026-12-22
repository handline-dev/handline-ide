-- additive
ALTER TABLE lessons ADD COLUMN rule_scope TEXT NOT NULL DEFAULT '';
ALTER TABLE lessons ADD COLUMN said TEXT NOT NULL DEFAULT '';

-- The agent keys, names and roles used for the last successful scope pass.
CREATE TABLE rule_scope_rosters (
  person TEXT PRIMARY KEY,
  agents TEXT NOT NULL
);
