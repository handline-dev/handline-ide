-- additive
-- workspaces.unpushed: how many local branches of each of a workspace's folders have no counterpart on origin or commits origin lacks,
-- as the machine holding them last said, by folder; a folder not in it has none, or was not read. The Data page names them as
-- the branches only on that machine.
ALTER TABLE workspaces ADD COLUMN unpushed TEXT NOT NULL DEFAULT '{}';
