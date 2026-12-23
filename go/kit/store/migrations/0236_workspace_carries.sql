-- additive
-- What a new workspace's lead carries on from: the ids of the person's own Claude Code chats and whether the lead is to propose a team
-- from them. done_at is set when the lead's first turn ends. Only ids are kept here, never what a chat says. Counted, so the workspaces
-- topic names the change that ends the loading.
CREATE TABLE workspace_carries (
    workspace INTEGER PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    agent TEXT NOT NULL,
    team INTEGER NOT NULL,
    chats TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    done_at INTEGER
);
CREATE INDEX workspace_carries_agent ON workspace_carries(agent);
INSERT INTO table_changes(name) VALUES('workspace_carries');
CREATE TRIGGER tc_workspace_carries_i AFTER INSERT ON workspace_carries
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'workspace_carries'; END;
CREATE TRIGGER tc_workspace_carries_u AFTER UPDATE ON workspace_carries
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'workspace_carries'; END;
CREATE TRIGGER tc_workspace_carries_d AFTER DELETE ON workspace_carries
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'workspace_carries'; END;
