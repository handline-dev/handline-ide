-- agents.restart_reclaimed started a reclaimed agent again elsewhere; an agent's sessions start only on its workspace's machine.
ALTER TABLE agents DROP COLUMN restart_reclaimed;
