-- agents.device pinned an agent to a device; an agent's sessions now start on its workspace's machine (workspaces.machine).
ALTER TABLE agents DROP COLUMN device;
