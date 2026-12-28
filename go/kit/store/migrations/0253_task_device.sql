-- tasks.device: the machine (node id) a task's session starts on, kept once. A task opened on This device names it at once; any other
-- is placed on a shared machine its assigner may use when its session is first started (go/internal/placement). NULL until then.
ALTER TABLE tasks ADD COLUMN device TEXT;
