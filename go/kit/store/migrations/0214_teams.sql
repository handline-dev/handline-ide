-- additive
-- teams: the teams of a workspace (a workspaces id), each a named group of its agents; place is its order among them. agents.team is
-- the team an agent is in, NULL for none, and always NULL on a seat, which goes with its agent. A team is never kept empty.
CREATE TABLE teams (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  workspace INTEGER NOT NULL,
  name TEXT NOT NULL,
  place INTEGER NOT NULL
);
CREATE UNIQUE INDEX teams_name ON teams(workspace, name COLLATE NOCASE);
ALTER TABLE agents ADD COLUMN team INTEGER;
-- team_changes: each change to a workspace's teams: what it did in words, and touched, each team and agent it changed as it was and
-- became (JSON), which an undo puts back. undoes is the change it took back; undone_by the change that took it back.
CREATE TABLE team_changes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  workspace INTEGER NOT NULL,
  by TEXT NOT NULL,
  at INTEGER NOT NULL,
  op TEXT NOT NULL,
  what TEXT NOT NULL,
  touched TEXT NOT NULL,
  said TEXT NOT NULL DEFAULT '',
  undoes INTEGER,
  undone_by INTEGER
);
CREATE INDEX team_changes_workspace ON team_changes(workspace, id);
INSERT INTO table_changes(name) VALUES('teams');
CREATE TRIGGER tc_teams_i AFTER INSERT ON teams
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'teams'; END;
CREATE TRIGGER tc_teams_u AFTER UPDATE ON teams
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'teams'; END;
CREATE TRIGGER tc_teams_d AFTER DELETE ON teams
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'teams'; END;
INSERT INTO table_changes(name) VALUES('team_changes');
CREATE TRIGGER tc_team_changes_i AFTER INSERT ON team_changes
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'team_changes'; END;
CREATE TRIGGER tc_team_changes_u AFTER UPDATE ON team_changes
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'team_changes'; END;
CREATE TRIGGER tc_team_changes_d AFTER DELETE ON team_changes
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'team_changes'; END;
