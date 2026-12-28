-- workspace_copies: a workspace's own copy on a machine that is not its own (workspaces.machine), cloned from the remotes of its folders
-- there. folders is a JSON object from each folder of the workspace (its folder and its added ones, as its machine names them) to the
-- folder cloned for it on node. A machine holds a workspace when it has a row or is the workspace's own machine.
CREATE TABLE workspace_copies (
  workspace INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  node TEXT NOT NULL,
  folders TEXT NOT NULL,
  copied_at INTEGER NOT NULL,
  PRIMARY KEY (workspace, node)
);
