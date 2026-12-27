-- The named groups of a workspace's agents stop being called teams (a team is the people and machines): tables teams and team_changes
-- become agent_groups and agent_group_changes, agents.team becomes agents.agent_group, the JSON a kept change holds says groups, and a person's folded sections name a group as group:<id>.
DROP TRIGGER tc_teams_i;
DROP TRIGGER tc_teams_u;
DROP TRIGGER tc_teams_d;
DROP TRIGGER tc_team_changes_i;
DROP TRIGGER tc_team_changes_u;
DROP TRIGGER tc_team_changes_d;
DROP INDEX teams_name;
DROP INDEX team_changes_workspace;
ALTER TABLE teams RENAME TO agent_groups;
ALTER TABLE team_changes RENAME TO agent_group_changes;
ALTER TABLE agents RENAME COLUMN team TO agent_group;
CREATE UNIQUE INDEX agent_groups_name ON agent_groups(workspace, name COLLATE NOCASE);
CREATE INDEX agent_group_changes_workspace ON agent_group_changes(workspace, id);
UPDATE table_changes SET name = 'agent_groups' WHERE name = 'teams';
UPDATE table_changes SET name = 'agent_group_changes' WHERE name = 'team_changes';
CREATE TRIGGER tc_agent_groups_i AFTER INSERT ON agent_groups
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'agent_groups'; END;
CREATE TRIGGER tc_agent_groups_u AFTER UPDATE ON agent_groups
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'agent_groups'; END;
CREATE TRIGGER tc_agent_groups_d AFTER DELETE ON agent_groups
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'agent_groups'; END;
CREATE TRIGGER tc_agent_group_changes_i AFTER INSERT ON agent_group_changes
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'agent_group_changes'; END;
CREATE TRIGGER tc_agent_group_changes_u AFTER UPDATE ON agent_group_changes
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'agent_group_changes'; END;
CREATE TRIGGER tc_agent_group_changes_d AFTER DELETE ON agent_group_changes
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'agent_group_changes'; END;
UPDATE agent_group_changes SET touched = replace(touched, '"teams":', '"groups":');
UPDATE prefs SET nav = replace(nav, '"team:', '"group:');
