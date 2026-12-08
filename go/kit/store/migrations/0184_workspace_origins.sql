-- additive
-- workspaces.origins: the URL each of a workspace's folders (its folder and its added ones) is cloned from, as the machine holding
-- them last said, by folder; a folder with no remote another machine can reach is not in it. A move off a machine that is offline
-- clones from these.
ALTER TABLE workspaces ADD COLUMN origins TEXT NOT NULL DEFAULT '{}';
